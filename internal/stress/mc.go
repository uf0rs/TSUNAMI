package stress

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"stressforge/internal/i18n"
)

// ---------- базовые кодировки протокола Minecraft ----------

func appendVarint(dst []byte, v int32) []byte {
	// беззнаковый цикл: корректно для отрицательных (например, -1 в status-ping)
	u := uint32(v)
	for u&^0x7F != 0 {
		dst = append(dst, byte(u)|0x80)
		u >>= 7
	}
	return append(dst, byte(u))
}

func readVarint(r io.Reader) (int32, error) {
	var v int32
	var shift uint
	var buf [1]byte
	for i := 0; i < 5; i++ {
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return 0, err
		}
		v |= int32(buf[0]&0x7F) << shift
		if buf[0]&0x80 == 0 {
			return v, nil
		}
		shift += 7
	}
	return 0, fmt.Errorf("слишком длинный varint")
}

func parseVarintFrom(b []byte) (int32, int, error) {
	var v int32
	var shift uint
	for i := 0; i < len(b) && i < 5; i++ {
		v |= int32(b[i]&0x7F) << shift
		if b[i]&0x80 == 0 {
			return v, i + 1, nil
		}
		shift += 7
	}
	return 0, 0, fmt.Errorf("битый varint")
}

func mcString(s string) []byte {
	b := appendVarint(nil, int32(len(s)))
	return append(b, s...)
}

// ---------- соединение ----------

type mcConn struct {
	conn        net.Conn
	r           *bufio.Reader
	compression int32 // -1 = выключено
	proto       int32
}

// writePacket шлёт пакет (с учётом сжатия).
func (mc *mcConn) writePacket(id int32, parts ...[]byte) error {
	body := appendVarint(nil, id)
	for _, p := range parts {
		body = append(body, p...)
	}
	var out []byte
	if mc.compression >= 0 {
		var inner []byte
		if int32(len(body)) >= mc.compression {
			inner = appendVarint(nil, int32(len(body)))
			var zbuf bytes.Buffer
			zw := zlib.NewWriter(&zbuf)
			zw.Write(body)
			zw.Close()
			inner = append(inner, zbuf.Bytes()...)
		} else {
			inner = appendVarint(nil, 0)
			inner = append(inner, body...)
		}
		out = appendVarint(nil, int32(len(inner)))
		out = append(out, inner...)
	} else {
		out = appendVarint(nil, int32(len(body)))
		out = append(out, body...)
	}
	mc.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	_, err := mc.conn.Write(out)
	return err
}

// readPacket читает один пакет, возвращает id и данные.
func (mc *mcConn) readPacket() (int32, []byte, error) {
	length, err := readVarint(mc.r)
	if err != nil {
		return 0, nil, err
	}
	if length <= 0 || length > 16<<20 {
		return 0, nil, fmt.Errorf("некорректный размер пакета: %d", length)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(mc.r, payload); err != nil {
		return 0, nil, err
	}
	if mc.compression < 0 {
		id, n, err := parseVarintFrom(payload)
		if err != nil {
			return 0, nil, err
		}
		return id, payload[n:], nil
	}
	// формат сжатия: varint dataLength + данные
	dataLen, n, err := parseVarintFrom(payload)
	if err != nil {
		return 0, nil, err
	}
	body := payload[n:]
	if dataLen == 0 {
		id, m, err := parseVarintFrom(body)
		if err != nil {
			return 0, nil, err
		}
		return id, body[m:], nil
	}
	zr, err := zlib.NewReader(bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(zr, 16<<20))
	zr.Close()
	if err != nil {
		return 0, nil, err
	}
	id, m, err := parseVarintFrom(raw)
	if err != nil {
		return 0, nil, err
	}
	return id, raw[m:], nil
}

// ---------- версии / пакеты по версиям ----------

// keepaliveIDs возвращает clientbound/serverbound id keepalive для версии.
func keepaliveIDs(proto int32) (cb, sb int32, ok bool) {
	switch {
	case proto >= 771: // 26.x/777: play keepalive cb=0x2D, sb=0x1C (документация 26.3)
		return 0x2D, 0x1C, true
	case proto <= 758: // 1.8 – 1.18
		return 0x00, 0x00, true
	case proto <= 760: // 1.19 – 1.19.2
		return 0x1F, 0x0F, true
	case proto <= 766: // 1.19.3 – 1.20.6
		return 0x24, 0x18, true
	default: // 1.21+
		return 0x26, 0x18, true
	}
}

func configFinishIDs(proto int32) (cb, sb int32) {
	switch {
	case proto >= 771: // 26.3/777: индексы0x03/0x03 (документация + перехват)
		return 0x03, 0x03
	case proto >= 767: // 1.21+
		return 0x02, 0x02
	default: // 1.20.2 – 1.20.6
		return 0x02, 0x03
	}
}

func configKeepaliveIDs(proto int32) (cb, sb int32) {
	switch {
	case proto >= 771: // новые версии (проверено на proto777)
		return 0x04, 0x04
	case proto >= 767: // 1.21+
		return 0x03, 0x03
	default: // 1.20.2 – 1.20.6
		return 0x03, 0x04
	}
}

// loginStartPayload — «Login Start» с форматом под версию.
func loginStartPayload(nick string, proto int32) []byte {
	b := mcString(nick)
	switch {
	case proto >= 764: // 1.20.2+: имя + UUID
		u := make([]byte, 16)
		rand.Read(u)
		b = append(b, u...)
	case proto >= 761: // 1.19.3 – 1.20.1: имя + bool «есть UUID»
		b = append(b, 0)
	case proto >= 759: // 1.19 – 1.19.2: имя + bool подпись + bool UUID
		b = append(b, 0, 0)
	}
	return b
}

// clientInfoPayload — «Client Information» (состояние configuration).
// В новых версиях (proto > 770) добавилось ещё одно поле — без него
// сервер закрывает соединение (проверено на proto777).
func clientInfoPayload(proto int32) []byte {
	var b []byte
	b = append(b, mcString("en_us")...) // язык
	b = append(b, 8)                    // view distance
	b = appendVarint(b, 0)              // chat mode
	b = append(b, 1)                    // chat colors
	b = append(b, 0x7F)                 // отображаемые части скина
	b = appendVarint(b, 1)              // основная рука
	b = append(b, 0)                    // фильтрация текста
	b = append(b, 1)                    // показывать в списке серверов
	if proto > 770 {
		b = appendVarint(b, 0) // поле новых версий (вариант0)
	}
	return b
}

// ---------- ники «аккаунтов» ----------

var mcWords = []string{
	"Steve", "Alex", "Herobrine", "Notch", "Killer", "Ninja", "Ghost", "Wolf",
	"Creeper", "Dragon", "Shadow", "Frost", "Blaze", "Ender", "Zombie", "Skeleton",
	"Pigman", "Wither", "Slime", "Sparker", "Warrior", "Hunter", "Sniper", "Pro",
	"Noob", "Elite", "Dark", "Light", "Fire", "Ice", "Storm", "Thunder", "Viper",
	"Hawk", "Bear", "Tiger", "Lion", "Fox", "Raven", "Eagle", "Sniper", "Ranger",
	"Miner", "Builder", "Redstone", "Crafter", "Lumber", "Farmer", "Digger",
}

// PickNick — случайный ник («аккаунт») для входа на сервер.
func PickNick() string {
	w := mcWords[rand.Intn(len(mcWords))]
	n := w + "_" + strconv.Itoa(100+rand.Intn(9900))
	if len(n) > 16 {
		n = n[:16]
	}
	for len(n) < 3 {
		n = "sf" + n
	}
	return n
}

// ---------- Ping (получение информации о сервере) ----------

// MCStatus — ответ серверного списка.
type MCStatus struct {
	VersionName   string `json:"-"`
	VersionProto  int    `json:"-"`
	PlayersMax    int    `json:"-"`
	PlayersOnline int    `json:"-"`
	Motd          string `json:"-"`
	RawJSON       string `json:"-"`
}

type mcStatusWire struct {
	Version struct {
		Name     string `json:"name"`
		Protocol int    `json:"protocol"`
	} `json:"version"`
	Players struct {
		Max    int `json:"max"`
		Online int `json:"online"`
	} `json:"players"`
	Description json.RawMessage `json:"description"`
}

// McPing — обычный запрос списка серверов (самый слабый метод).
func McPing(host string, port int, timeout time.Duration) (*MCStatus, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	mc := &mcConn{conn: conn, r: bufio.NewReader(conn), compression: -1, proto: -1}

	// Handshake → состояние 1 (status)
	var hs []byte
	hs = appendVarint(hs, 0x00)
	hs = appendVarint(hs, -1)
	hs = append(hs, mcString(host)...)
	hs = binary.BigEndian.AppendUint16(hs, uint16(port))
	hs = appendVarint(hs, 1)
	out := append(appendVarint(nil, int32(len(hs))), hs...)
	if _, err := conn.Write(out); err != nil {
		return nil, err
	}
	// Status Request
	if _, err := conn.Write(append(appendVarint(nil, 1), 0x00)); err != nil {
		return nil, err
	}
	id, data, err := mc.readPacket()
	if err != nil {
		return nil, err
	}
	if id != 0x00 {
		return nil, fmt.Errorf("неожиданный пакет %d вместо status", id)
	}
	jsonLen, n, err := parseVarintFrom(data)
	if err != nil {
		return nil, err
	}
	// битый/враждебный ответ: длина JSON из пакета больше тела — не паникуем
	if jsonLen < 0 || int(jsonLen) > len(data)-n {
		return nil, fmt.Errorf("битый status JSON: длина %d > %d", jsonLen, len(data)-n)
	}
	js := string(data[n : n+int(jsonLen)])
	var wire mcStatusWire
	if err := json.Unmarshal([]byte(js), &wire); err != nil {
		return nil, fmt.Errorf("битый JSON статуса: %w", err)
	}
	st := &MCStatus{
		VersionName:   wire.Version.Name,
		VersionProto:  wire.Version.Protocol,
		PlayersMax:    wire.Players.Max,
		PlayersOnline: wire.Players.Online,
		RawJSON:       js,
	}
	st.Motd = extractText(wire.Description)
	return st, nil
}

func extractText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj struct {
		Text  string `json:"text"`
		Extra []struct {
			Text string `json:"text"`
		} `json:"extra"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		out := obj.Text
		for _, e := range obj.Extra {
			out += e.Text
		}
		return out
	}
	return strings.TrimSpace(string(raw))
}

// extractDisconnectReason достаёт текст отказа из пакета disconnect:
// payload — строка (JSON-компонент или голый текст).
func extractDisconnectReason(data []byte) string {
	n, m, err := parseVarintFrom(data)
	if err != nil || n <= 0 || int(n) > len(data)-m {
		return "?"
	}
	raw := string(data[m : m+int(n)])
	// {"text": "..."} / {"extra":[{"text":"..."}]} / просто "строка"
	var comp struct {
		Text  string `json:"text"`
		Extra []struct {
			Text string `json:"text"`
		} `json:"extra"`
	}
	if json.Unmarshal([]byte(raw), &comp) == nil {
		out := comp.Text
		for _, e := range comp.Extra {
			out += e.Text
		}
		if strings.TrimSpace(out) != "" {
			return trimNote(out)
		}
	}
	var s string
	if json.Unmarshal([]byte(raw), &s) == nil && s != "" {
		return trimNote(s)
	}
	return trimNote(raw)
}

// trimNote укорачивает причину для строки подсказки.
func trimNote(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 90 {
		return string(r[:89]) + "…"
	}
	return s
}

// ProbeLogin — пробный вход на сервер: handshake → Login Start со случайным
// ником и чтение ПЕРВОГО ответа. Возвращает:
//
//	"ok"                     — вход принят (offline-mode, можно тестировать)
//	"online"                 — сервер требует настоящий аккаунт (online-mode)
//	"rejected:<причина>"     — сервер отклонил (например, не та версия)
//	"closed"                 — сервер закрыл соединение без ответа
//	"err:<текст>"            — сетевая ошибка
func ProbeLogin(host string, port int, proto int32, timeout time.Duration) string {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	if proto <= 0 { // не знали протокол — сначала пинг
		st, err := McPing(host, port, timeout)
		if err != nil {
			return "err:" + err.Error()
		}
		proto = int32(st.VersionProto)
		if proto <= 0 {
			proto = 765
		}
	}
	mc, err := mcDial(Target{Host: host, Port: port}, proto)
	if err != nil {
		return "err:" + err.Error()
	}
	defer mc.conn.Close()
	mc.conn.SetDeadline(time.Now().Add(timeout))
	if err := mc.writePacket(0x00, loginStartPayload(PickNick(), proto)); err != nil {
		return "err:" + err.Error()
	}
	for {
		id, data, err := mc.readPacket()
		if err != nil {
			return "closed"
		}
		switch id {
		case 0x00: // disconnect с причиной
			return "rejected:" + extractDisconnectReason(data)
		case 0x01: // encryption request = online-mode
			return "online"
		case 0x02: // login success
			return "ok"
		case 0x03: // set compression — учитываем для следующих пакетов
			th, _, err := parseVarintFrom(data)
			if err == nil && th >= 0 {
				mc.compression = th
			}
		case 0x04: // plugin request — отвечаем и продолжаем
			if msgID, n, err := parseVarintFrom(data); err == nil {
				mc.writePacket(0x02, appendVarint(nil, msgID), []byte{0})
				_ = n
			}
		default:
			// прочие пакеты login-состояния пропускаем (cookie request и т.п.)
		}
	}
}

// ---------- методы ----------

// McStatusSpam — частые запросы списка серверов.
func McStatusSpam(ctx context.Context, t Target, p Params, s *Stats) {
	threads := p.Threads
	if threads <= 0 {
		threads = 10
	}
	lim := newLimiter(ctx, p.RPS)
	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fails := 0
			for ctx.Err() == nil {
				if !lim.wait() {
					return
				}
				s.Requests.Add(1)
				st, err := McPing(t.Host, t.Port, 8*time.Second)
				if err != nil {
					s.RecordErr(err)
					if !backoffSleep(ctx, &fails) {
						return
					}
				} else {
					resetBackoff(&fails)
					s.SetNote(fmt.Sprintf(i18n.T("онлайн %d/%d, %s", "online %d/%d, %s"),
						st.PlayersOnline, st.PlayersMax, st.VersionName))
				}
			}
		}()
	}
	wg.Wait()
}

// mcDetectProto — определяем протокол сервера через ping.
func mcDetectProto(t Target) int32 {
	st, err := McPing(t.Host, t.Port, 6*time.Second)
	if err != nil || st.VersionProto <= 0 {
		return 765 // запасной вариант: 1.20.4
	}
	return int32(st.VersionProto)
}

// mcDial открывает соединение и делает handshake состояния login (2).
func mcDial(t Target, proto int32) (*mcConn, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(t.Host, strconv.Itoa(t.Port)), 10*time.Second)
	if err != nil {
		return nil, err
	}
	mc := &mcConn{conn: conn, r: bufio.NewReader(conn), compression: -1, proto: proto}
	var hs []byte
	hs = appendVarint(hs, 0x00)
	hs = appendVarint(hs, proto)
	hs = append(hs, mcString(t.Host)...)
	hs = binary.BigEndian.AppendUint16(hs, uint16(t.Port))
	hs = appendVarint(hs, 2) // login
	out := append(appendVarint(nil, int32(len(hs))), hs...)
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(out); err != nil {
		conn.Close()
		return nil, err
	}
	return mc, nil
}

// McLogin — массовая авторизация: handshake + Login Start и сразу отключение.
func McLogin(ctx context.Context, t Target, p Params, s *Stats) {
	threads := p.Threads
	if threads <= 0 {
		threads = 100
	}
	var proto int32
	if v := p.ExtraInt("proto", 0); v > 0 {
		proto = int32(v)
	} else {
		proto = mcDetectProto(t)
	}
	lim := newLimiter(ctx, p.RPS)

	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fails := 0
			for ctx.Err() == nil {
				if !lim.wait() {
					return
				}
				mc, err := mcDial(t, proto)
				if err != nil {
					s.RecordErr(err)
					if !backoffSleep(ctx, &fails) {
						return
					}
					continue
				}
				resetBackoff(&fails)
				s.Requests.Add(1)
				s.Active.Add(1)
				if err := mc.writePacket(0x00, loginStartPayload(PickNick(), proto)); err != nil {
					s.RecordErr(err)
				} else {
					// читаем первый ответ (disconnect / encryption / success)
					mc.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
					if id, data, err := mc.readPacket(); err == nil {
						switch id {
						case 0x00:
							s.SetNote(i18n.T("сервер отклонил: ", "server rejected: ") + extractDisconnectReason(data))
						case 0x01:
							s.SetNote(i18n.T("online-mode (нужна авторизация)", "online-mode (real auth required)"))
						}
					}
				}
				mc.conn.Close()
				s.Active.Add(-1)
			}
		}()
	}
	wg.Wait()
}

// McJoin — «аккаунты» входят на сервер и держат сессию до hold секунд,
// затем переподключаются новым ником. Основной метод теста Minecraft-серверов.
func McJoin(ctx context.Context, t Target, p Params, s *Stats) {
	threads := p.Threads
	if threads <= 0 {
		threads = 50
	}
	hold := time.Duration(p.ExtraInt("hold_s", 60)) * time.Second
	if hold <= 0 {
		hold = 60 * time.Second
	}
	var proto int32
	if v := p.ExtraInt("proto", 0); v > 0 {
		proto = int32(v)
	} else {
		proto = mcDetectProto(t)
	}
	s.SetNote(i18n.T("протокол сервера: ", "server protocol: ") + strconv.Itoa(int(proto)))

	// фоновый пинг: сколько игроков видит САМ сервер — живое доказательство входов
	if st, err := McPing(t.Host, t.Port, 6*time.Second); err == nil {
		base := st.PlayersOnline
		// что делают боты в игре (для подсказки рядом со счётчиком)
		liveHint := ""
		if proto >= 771 {
			var parts []string
			if p.ExtraStr("move", "1") != "0" {
				parts = append(parts, i18n.T("бегают/прыгают", "run/jump"))
			}
			if p.ExtraStr("chat", "1") != "0" {
				parts = append(parts, i18n.T("пишут в чат", "chat"))
			}
			if len(parts) > 0 {
				liveHint = " · " + strings.Join(parts, ", ")
			}
		}
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-time.After(5 * time.Second):
				}
				cur, err := McPing(t.Host, t.Port, 6*time.Second)
				if err != nil {
					continue
				}
				s.SetNote(fmt.Sprintf("%s %d/%d (%s %d)%s",
					i18n.T("сервер видит:", "server sees:"), cur.PlayersOnline, cur.PlayersMax,
					i18n.T("было", "was"), base, liveHint))
			}
		}()
	}

	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				if err := joinOnce(ctx, t, proto, hold, s, p); err != nil && ctx.Err() == nil {
					// не считаем разрывы сессии ошибкой — это штатный цикл
				}
				if ctx.Err() != nil {
					return
				}
				// перед следующим входом — короткая пауза
				if !sleepOrDone(ctx, time.Duration(200+rand.Intn(500))*time.Millisecond) {
					return
				}
			}
		}()
	}
	wg.Wait()
}

func joinOnce(ctx context.Context, t Target, proto int32, hold time.Duration, s *Stats, p Params) error {
	mc, err := mcDial(t, proto)
	if err != nil {
		s.RecordErr(err)
		return err
	}
	defer mc.conn.Close()
	s.Requests.Add(1)
	s.Active.Add(1)
	defer s.Active.Add(-1)

	// живое поведение бота: бегает, прыгает, пишет в чат.
	// ID пакетов подтверждены документацией протокола 26.x/777;
	// для старых протоколов — graceful skip (просто не включается).
	live := proto >= 771
	doMove := live && p.ExtraStr("move", "1") != "0"
	doChat := live && p.ExtraStr("chat", "1") != "0"
	aliveNote := ""
	if live && (doMove || doChat) {
		var parts []string
		if doMove {
			parts = append(parts, i18n.T("бегает/прыгает", "runs/jumps"))
		}
		if doChat {
			parts = append(parts, i18n.T("пишет в чат", "chats"))
		}
		aliveNote = i18n.T("бот живой: ", "bot is alive: ") + strings.Join(parts, ", ")
	}

	// отмена теста рвёт соединение сразу
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-cctx.Done()
		mc.conn.Close()
	}()

	nick := PickNick()
	if err := mc.writePacket(0x00, loginStartPayload(nick, proto)); err != nil {
		s.RecordErr(err)
		return err
	}

	state := "login" // login → config → play
	started := time.Now()
	deadline := started.Add(hold)
	sentInfo := false
	sentPacks := false

	// состояние живого поведения (26.x): позиция, ходьба, прыжки, чат
	var px, py, pz float64
	havePos := false
	jumpT := -1 // -1 = не прыгаем, иначе индекс кадра параболы
	dirX, dirZ := 0.18, 0.0
	dirChange := time.Now()
	lastTick := time.Now()
	tickN := 0
	lastChat := time.Now()
	chatEvery := time.Duration(5+rand.Intn(6)) * time.Second

	for ctx.Err() == nil && time.Now().Before(deadline) {
		// тик поведения: движение и прыжки ~10 раз/сек, чат по таймеру
		if state == "play" && live && time.Since(lastTick) >= 100*time.Millisecond {
			lastTick = time.Now()
			tickN++
			if doMove && havePos {
				if time.Since(dirChange) > 3*time.Second { // меняем направление ходьбы
					ang := rand.Float64() * 2 * math.Pi
					dirX, dirZ = 0.18*math.Cos(ang), 0.18*math.Sin(ang)
					dirChange = time.Now()
				}
				px += dirX
				pz += dirZ
				// прыжок каждые ~2 сек: парабола вверх-вниз за 7 кадров
				if jumpT < 0 && tickN%20 == 0 {
					jumpT = 0
				}
				offs := [...]float64{0.25, 0.45, 0.60, 0.65, 0.55, 0.35, 0.12}
				jumpOff := 0.0
				onGround := byte(1)
				if jumpT >= 0 {
					jumpOff = offs[jumpT]
					onGround = 0
					jumpT++
					if jumpT >= len(offs) {
						jumpT = -1
						jumpOff = 0
						onGround = 1
					}
				}
				var mv []byte
				mv = mcF64(mv, px)
				mv = mcF64(mv, py+jumpOff)
				mv = mcF64(mv, pz)
				mv = append(mv, onGround)
				mc.writePacket(0x1E, mv)
			}
			if doChat && time.Since(lastChat) >= chatEvery {
				lastChat = time.Now()
				chatEvery = time.Duration(5+rand.Intn(6)) * time.Second
				mc.writePacket(0x09, chatPayload(randomChatPhrase()))
			}
		}

		// дедлайн чтения не позже конца сессии; в живом play — короткий,
		// чтобы тики поведения шли регулярно даже в тишине
		rd := time.Now().Add(30 * time.Second)
		if state == "play" && live {
			rd = time.Now().Add(100 * time.Millisecond)
		}
		if rd.After(deadline) {
			rd = deadline
		}
		mc.conn.SetReadDeadline(rd)
		id, data, err := mc.readPacket()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() && time.Now().Before(deadline) {
				continue // тишина — просто ждём дальше
			}
			// сервер сам закрыл соединение — показываем причину в подсказках
			if ctx.Err() == nil {
				s.SetNote(i18n.T("сервер закрыл соединение: ", "server closed the connection: ") + err.Error())
			}
			return err
		}

		switch state {
		case "login":
			switch id {
			case 0x00: // disconnect — показываем причину сервера
				reason := extractDisconnectReason(data)
				s.SetNote(i18n.T("сервер отклонил: ", "server rejected: ") + reason)
				return fmt.Errorf("отклонён: %s", reason)
			case 0x01: // encryption request → online-mode, дальше не пойдём
				s.SetNote(i18n.T("сервер в online-mode — нужен настоящий аккаунт Minecraft",
					"server is online-mode — a real Minecraft account is required"))
				return fmt.Errorf("online-mode")
			case 0x02: // login success
				if proto >= 764 {
					if err := mc.writePacket(0x03); err != nil { // login acknowledged
						return err
					}
					state = "config"
					if proto >= 764 && !sentInfo {
						if err := mc.writePacket(0x00, clientInfoPayload(proto)); err != nil {
							return err
						}
						sentInfo = true
					}
				} else {
					state = "play"
					note := i18n.T("аккаунт ", "account ") + nick + i18n.T(" в игре", " is in game")
					if aliveNote != "" {
						note += " — " + aliveNote
					}
					s.SetNote(note)
				}
			case 0x03: // set compression
				th, _, err := parseVarintFrom(data)
				if err == nil && th >= 0 {
					mc.compression = th
				}
			case 0x04: // plugin request → отвечаем «не поддерживаем»
				msgID, n, err := parseVarintFrom(data)
				if err == nil {
					mc.writePacket(0x02, appendVarint(nil, msgID), []byte{0})
					_ = n
				}
			}
		case "config":
			cbFin, sbFin := configFinishIDs(proto)
			cbKA, sbKA := configKeepaliveIDs(proto)
			switch {
			case id == cbFin:
				if err := mc.writePacket(sbFin); err != nil {
					return err
				}
				state = "play"
				note := i18n.T("аккаунт ", "account ") + nick + i18n.T(" в игре", " is in game")
				if aliveNote != "" {
					note += " — " + aliveNote
				}
				s.SetNote(note)
			case id == cbKA && (len(data) == 4 || len(data) == 8):
				mc.writePacket(sbKA, data)
			case proto >= 771 && !sentPacks && id == 0x0F:
				// SelectKnownPacks (индекс0x0F в26.3) → serverbound0x07
				mc.writePacket(0x07, appendVarint(nil, 0))
				sentPacks = true
			case proto >= 766 && proto <= 770 && !sentPacks && id == 0x0A:
				// Known Packs: отвечаем пустым списком (1.20.5+)
				sb := int32(0x07)
				if proto >= 767 {
					sb = 0x06
				}
				mc.writePacket(sb, appendVarint(nil, 0))
				sentPacks = true
			}
		case "play":
			cb, sb, ok := keepaliveIDs(proto)
			if ok && id == cb && (len(data) == 4 || len(data) == 8) {
				mc.writePacket(sb, data)
			}
			// телепорт сервера (0x49 в 26.x): подтверждаем и запоминаем позицию
			if live && id == 0x49 {
				if tid, n, err := parseVarintFrom(data); err == nil && len(data) >= n+32 {
					b := data[n:]
					px = math.Float64frombits(binary.BigEndian.Uint64(b[0:8]))
					py = math.Float64frombits(binary.BigEndian.Uint64(b[8:16]))
					pz = math.Float64frombits(binary.BigEndian.Uint64(b[16:24]))
					havePos = true
					// AcceptTeleportation: id + позиция + поворот
					ack := appendVarint(nil, tid)
					ack = mcF64(ack, px)
					ack = mcF64(ack, py)
					ack = mcF64(ack, pz)
					ack = mcF32(ack, math.Float32frombits(binary.BigEndian.Uint32(b[24:28])))
					ack = mcF32(ack, math.Float32frombits(binary.BigEndian.Uint32(b[28:32])))
					mc.writePacket(0x00, ack)
				}
			}
		}
	}
	return nil
}

// подавляем предупреждение о неиспользуемой переменной в отладке
var _ = fmt.Sprintf

// ---------- живое поведение бота (26.x / протокол 777) ----------

// mcF64 / mcF32 — big-endian кодирование чисел плавающей точки (как в Java).
func mcF64(dst []byte, v float64) []byte {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], math.Float64bits(v))
	return append(dst, b[:]...)
}

func mcF32(dst []byte, v float32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
	return append(dst, b[:]...)
}

// chatPayload — ServerboundChatPacket (0x09, 26.3):
// message(string) + timeStamp(INstant=long ms) + salt(long=0)
// + signature(Optional<bool>=0) + lastSeen.Update(offset=0,
// fixedBitSet(20)=3 нуля, checksum=0 «игнорирую»).
func chatPayload(msg string) []byte {
	b := mcString(msg)
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(time.Now().UnixMilli()))
	b = append(b, ts[:]...)           // timeStamp = Instant (long ms)
	b = append(b, make([]byte, 8)...) // salt = 0
	b = append(b, 0)                  // подписи нет
	b = appendVarint(b, 0)            // lastSeen offset
	b = append(b, 0, 0, 0)            // fixedBitSet(20)
	b = append(b, 0)                  // checksum = IGNORE_CHECKSUM
	return b
}

// randomChatPhrase — пул фраз для спама в чат (смешанный RU/EN).
func randomChatPhrase() string {
	phrases := []string{
		"привет, я новенький!",
		"кто тут?",
		"лол",
		"gg",
		"как выжить в этом мире?",
		"хочу кота",
		"вжух",
		"лучший сервер!!",
		"ааааааа",
		"спам спам спам",
		"превед медвед",
		"123",
		"я ем пиццу",
		"кто в лобби?",
		"nice server ngl",
		"hello from the void",
		"anyone got diamonds?",
		"brb",
		"лоли-поли",
		"ыыыыыы",
	}
	return phrases[rand.Intn(len(phrases))]
}

// tui — мини-фреймворк интерфейса: мышь (наведение + клики) и клавиатура.
//
// Как это работает:
//   - включаем VT-ввод консоли и mouse-tracking (1003/1006) — Windows Terminal
//     начинает присылать события мыши как escape-последовательности;
//   - экран описывается замыканием screenFn: оно рисует строки (wprintln)
//     и помечает интерактивные (whot) — им назначается id;
//   - клик по строке возвращает её id как будто пользователь ввёл её с клавиатуры
//     (главное меню → "3", «Да» → "да") — вся логика ввода не меняется;
//   - при наведении курсора экран перерисовывается с подсветкой (reverse video).
package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

// ---------- включение/выключение ----------

var (
	tuiMouse       atomic.Bool
	inputIsConsole bool        // ввод — настоящая консоль (тогда работают мышь и ESC[6n)
	monitoring     atomic.Bool // идёт ли мониторинг (Ctrl+C там = выход из мониторинга)
	pendingEv      []tuiEvent  // события, накопленные во время запроса позиции курсора
)

// tuiInit включает сырой VT-ввод и mouse-tracking (hover + клики).
func tuiInit() {
	if enableTUIInput() {
		inputIsConsole = true
		tuiMouse.Store(true)
		fmt.Print("\x1b[?1003h\x1b[?1006h") // движение + SGR-кодировка
	}
	// Ctrl+C вне мониторинга — восстановить консоль и выйти
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		for range ch {
			if monitoring.Load() {
				continue // мониторинг обработает сам
			}
			tuiClose()
			os.Exit(1)
		}
	}()
}

// tuiClose выключает mouse-tracking и возвращает режим консоли.
// Атомарно: вызывается и из сигнальной горутины, и из главной (defer/EOF).
func tuiClose() {
	if tuiMouse.Swap(false) {
		fmt.Print("\x1b[?1003l\x1b[?1006l")
	}
	disableTUIInput()
}

// ---------- события ----------

type tuiEvent struct {
	kind  string // char | bs | enter | click | hover | wheel | pos | ignore
	r     rune
	x, y  int
	pos   int
	wheel int // -1 вверх, +1 вниз
}

var (
	inData    []byte // буфер входа
	lastWasCR bool   // для CRLF: \r завершает строку, следующий \n игнорируем
)

func fillInput() error {
	buf := make([]byte, 1024)
	n, err := os.Stdin.Read(buf)
	if n > 0 {
		inData = append(inData, buf[:n]...)
	}
	return err
}

// feedInput кладёт байты во входной буфер (используется в тестах).
func feedInput(b []byte) { inData = append(inData, b...) }

// readEvent читает одно событие ввода (блокирующе).
// Сначала отдаёт события, накопленные во время запроса позиции курсора.
func readEvent() (tuiEvent, error) {
	if len(pendingEv) > 0 {
		ev := pendingEv[0]
		pendingEv = pendingEv[1:]
		return ev, nil
	}
	for {
		if len(inData) == 0 {
			if err := fillInput(); err != nil {
				return tuiEvent{}, err
			}
		}
		b := inData[0]

		// --- escape-последовательности (мышь, стрелки, позиция курсора) ---
		if b == 0x1b {
			ev, used, complete := parseEsc(inData)
			if !complete {
				if err := fillInput(); err != nil {
					return tuiEvent{}, err
				}
				continue
			}
			inData = inData[used:]
			if ev.kind != "ignore" {
				return ev, nil
			}
			continue
		}

		if b == '\r' {
			inData = inData[1:]
			lastWasCR = true
			return tuiEvent{kind: "enter"}, nil
		}
		if b == '\n' {
			inData = inData[1:]
			if lastWasCR {
				lastWasCR = false // вторая половина CRLF
				continue
			}
			return tuiEvent{kind: "enter"}, nil
		}
		lastWasCR = false
		switch {
		case b == 0x08 || b == 0x7f:
			inData = inData[1:]
			return tuiEvent{kind: "bs"}, nil
		case b == 0x03: // Ctrl+C — обрабатывается обработчиком сигнала
			inData = inData[1:]
			continue
		case b < 0x20:
			inData = inData[1:]
			continue
		}

		// --- печатные символы (в т.ч. многобайтовый UTF-8) ---
		need := 1
		switch {
		case b >= 0xF0:
			need = 4
		case b >= 0xE0:
			need = 3
		case b >= 0xC0:
			need = 2
		}
		if len(inData) < need {
			if err := fillInput(); err != nil {
				return tuiEvent{}, err
			}
			continue
		}
		r, sz := utf8.DecodeRune(inData[:need])
		if r == utf8.RuneError && sz <= 1 {
			inData = inData[1:]
			continue
		}
		inData = inData[sz:]
		return tuiEvent{kind: "char", r: r}, nil
	}
}

// parseEsc разбирает escape-последовательку; complete=false — ждём байты.
func parseEsc(data []byte) (tuiEvent, int, bool) {
	if len(data) < 2 {
		return tuiEvent{}, 0, false
	}
	switch data[1] {
	case '[': // CSI
		if len(data) < 3 {
			return tuiEvent{}, 0, false
		}
		if data[2] == '<' { // SGR-мышь: \x1b[<b;x;yM|m
			for i := 3; i < len(data); i++ {
				if data[i] == 'M' || data[i] == 'm' {
					ev := parseSGR(string(data[3:i]), data[i] == 'M')
					return ev, i + 1, true
				}
				if i > 32 { // мусор — съесть
					return tuiEvent{kind: "ignore"}, i + 1, true
				}
			}
			return tuiEvent{}, 0, false // неполная
		}
		// прочий CSI: ждём финальный байт 0x40..0x7E
		for i := 2; i < len(data); i++ {
			if data[i] >= 0x40 && data[i] <= 0x7E {
				ev := tuiEvent{kind: "ignore"}
				switch data[i] {
				case 'R': // ответ ESC[6n: строки;колонки
					ev = parsePos(string(data[2:i]))
				case 'A': // стрелка вверх
					ev = tuiEvent{kind: "up"}
				case 'B': // стрелка вниз
					ev = tuiEvent{kind: "down"}
				}
				return ev, i + 1, true
			}
			if i > 32 {
				return tuiEvent{kind: "ignore"}, i + 1, true
			}
		}
		return tuiEvent{}, 0, false
	case 'O': // SS3 (F-клавиши)
		if len(data) < 3 {
			return tuiEvent{}, 0, false
		}
		return tuiEvent{kind: "ignore"}, 3, true
	default: // ESC + символ (Alt-клавиша)
		return tuiEvent{kind: "ignore"}, 2, true
	}
}

// parseSGR разбирает «b;x;y» события мыши.
func parseSGR(body string, press bool) tuiEvent {
	parts := strings.Split(body, ";")
	if len(parts) != 3 {
		return tuiEvent{kind: "ignore"}
	}
	var b, x, y int
	fmt.Sscanf(parts[0], "%d", &b)
	fmt.Sscanf(parts[1], "%d", &x)
	fmt.Sscanf(parts[2], "%d", &y)
	if !press {
		return tuiEvent{kind: "ignore"} // отпускание кнопки не используем
	}
	switch {
	case b&64 != 0: // колесо
		if b&1 == 0 {
			return tuiEvent{kind: "wheel", wheel: -1, x: x, y: y}
		}
		return tuiEvent{kind: "wheel", wheel: 1, x: x, y: y}
	case b&32 != 0: // движение
		if b&3 == 3 {
			return tuiEvent{kind: "hover", x: x, y: y}
		}
		return tuiEvent{kind: "ignore"} // перетаскивание
	default: // нажатие кнопки
		if b&3 == 0 { // только левая
			return tuiEvent{kind: "click", x: x, y: y}
		}
		return tuiEvent{kind: "ignore"}
	}
}

func parsePos(body string) tuiEvent {
	var r, col int
	if n, _ := fmt.Sscanf(body, "%d;%d", &r, &col); n >= 1 {
		return tuiEvent{kind: "pos", pos: r, x: col}
	}
	return tuiEvent{kind: "ignore"}
}

// ---------- экран ----------

type hotSpot struct {
	row, x1, x2 int
	id          string
}

var (
	screenFn     func()                        // отрисовка текущего экрана (регистрирует hotspots)
	screenPrompt string                        // текущая строка-приглашение
	typedBuf     strings.Builder               // что успели напечатать
	row          int                           // текущая строка при отрисовке
	hots         []hotSpot                     // интерактивные строки экрана
	screenPaint  map[int]func(h string) string // перерисовка строки по подсветке
	hoverID      string                        // что подсвечено
	promptDraw   func()                        // рисует блок подсказки (кнопки) после screenFn
)

// showScreen устанавливает экран и рисует его.
func showScreen(fn func()) {
	screenFn = fn
	redrawScreen()
}

// redrawScreen перерисовывает экран сверху вниз (полная очистка).
func redrawScreen() {
	hots = nil
	row = 0
	screenPaint = map[int]func(string) string{}
	fmt.Print("\x1b[H\x1b[J")
	if screenFn != nil {
		screenFn()
	}
	if promptDraw != nil {
		promptDraw()
	} else {
		fmt.Print(screenPrompt + typedBuf.String())
	}
}

// wprintln печатает строку экрана.
func wprintln(s string) {
	fmt.Println(s)
	row++
}

// wlineHot печатает строку, собранную функцией build(hoverID), и регистрирует
// хотспоты. build пересобирает строку для любой подсветки — нужен для
// строк с несколькими кликабельными частями (сетка методов, [a]/[d]).
func wlineHot(build func(h string) string, spots ...hotSpot) {
	line := build(hoverID)
	fmt.Println(line)
	row++
	screenPaint[row] = build
	for i := range spots {
		spots[i].row = row
		hots = append(hots, spots[i])
	}
}

// whot печатает интерактивную строку: клик вернёт id, наведение подсветит.
func whot(id, s string) {
	whotAt(id, s, 1, 500)
}

// whotAt — то же с явным диапазоном колонок (для кнопок в одну строку).
func whotAt(id, s string, x1, x2 int) {
	paint := func(h string) string {
		if h == id {
			return hoverStyle(s)
		}
		return s
	}
	fmt.Println(paint(hoverID))
	row++
	screenPaint[row] = paint
	hots = append(hots, hotSpot{row: row, x1: x1, x2: x2, id: id})
}

// hoverRedraw точечно перерисовывает ТОЛЬКО строки, чья подсветка изменилась:
// без полной очистки экрана — движение мышью не мерцает.
func hoverRedraw(oldID, newID string) {
	oldRow := hotspotRow(oldID)
	newRow := hotspotRow(newID)
	if oldRow == 0 && newRow == 0 {
		return
	}
	fmt.Print("\x1b7") // сохраняем позицию курсора (строка ввода)
	if oldRow != 0 && oldRow != newRow {
		paintLine(oldRow)
	}
	if newRow != 0 {
		paintLine(newRow)
	}
	fmt.Print("\x1b8") // возвращаем курсор на место
}

func hotspotRow(id string) int {
	if id == "" {
		return 0
	}
	for i := range hots {
		if hots[i].id == id {
			return hots[i].row
		}
	}
	return 0
}

func paintLine(r int) {
	paint := screenPaint[r]
	if paint == nil {
		return
	}
	fmt.Printf("\x1b[%d;1H\x1b[0K", r) // переход на строку + очистка
	fmt.Print(paint(hoverID) + "\r\n")
}

func hoverStyle(s string) string {
	if useColor {
		return "\x1b[7m" + s + "\x1b[0m"
	}
	return "▶ " + s
}

func hit(x, y int) *hotSpot {
	for i := range hots {
		h := &hots[i]
		if h.row == y && x >= h.x1 && x <= h.x2 {
			return h
		}
	}
	return nil
}

// moveHover переключает подсветку стрелками вверх/вниз по списку пунктов.
func moveHover(down bool) {
	if len(hots) == 0 {
		return
	}
	// уникальные id в порядке отрисовки (сетка методов — по порядку)
	var order []string
	seen := map[string]bool{}
	for _, h := range hots {
		if !seen[h.id] {
			seen[h.id] = true
			order = append(order, h.id)
		}
	}
	idx := -1
	for i, id := range order {
		if id == hoverID {
			idx = i
			break
		}
	}
	var next string
	switch {
	case idx < 0:
		if down {
			next = order[0]
		} else {
			next = order[len(order)-1]
		}
	default:
		if down {
			idx++
			if idx >= len(order) {
				idx = 0
			}
		} else {
			idx--
			if idx < 0 {
				idx = len(order) - 1
			}
		}
		next = order[idx]
	}
	if next != hoverID {
		old := hoverID
		hoverID = next
		hoverRedraw(old, next)
	}
}

// ---------- ввод ----------

// waitInput — универсальный ввод: строки с клавиатуры + клики по экрану.
// Клик по hotspot возвращает его id (эквивалент ввода с клавиатуры).
func waitInput(prompt string) string {
	screenPrompt = prompt
	typedBuf.Reset()
	fmt.Print(prompt)
	for {
		ev, err := readEvent()
		if err != nil {
			stdinEOF = true
			// незаконченная строка без Enter — считаем её введённой
			if typedBuf.Len() > 0 {
				line := typedBuf.String()
				screenPrompt = ""
				typedBuf.Reset()
				hoverID = ""
				promptDraw = nil
				return line
			}
			return ""
		}
		switch ev.kind {
		case "enter":
			// Enter по подсвеченному пункту = его выбор (эквивалент клика)
			if typedBuf.Len() == 0 && hoverID != "" {
				line := hoverID
				screenPrompt = ""
				typedBuf.Reset()
				hoverID = ""
				promptDraw = nil
				return line
			}
			line := typedBuf.String()
			screenPrompt = ""
			typedBuf.Reset()
			hoverID = ""
			promptDraw = nil
			return line
		case "up":
			moveHover(false)
		case "down":
			moveHover(true)
		case "char":
			typedBuf.WriteRune(ev.r)
			fmt.Print(string(ev.r))
		case "bs":
			if typedBuf.Len() > 0 {
				s := typedBuf.String()
				_, sz := utf8.DecodeLastRuneInString(s)
				typedBuf.Reset()
				typedBuf.WriteString(s[:len(s)-sz])
				fmt.Print("\b \b")
			}
		case "click":
			if hs := hit(ev.x, ev.y); hs != nil {
				line := hs.id
				screenPrompt = ""
				typedBuf.Reset()
				hoverID = ""
				promptDraw = nil
				return line
			}
		case "hover":
			nid := ""
			if hs := hit(ev.x, ev.y); hs != nil {
				nid = hs.id
			}
			if nid != hoverID {
				old := hoverID
				hoverID = nid
				if screenFn != nil {
					// точечная перерисовка — без мерцания всего экрана
					hoverRedraw(old, nid)
				}
			}
		}
	}
}

// cursorRow возвращает номер строки курсора через ESC[6n
// или -1, если ввод не консоль (пайп/файл — терминал не ответит).
// События, пришедшие во время ожидания ответа, не выбрасываются —
// они уходят в pendingEv и будут прочитаны следующим readEvent.
func cursorRow() int {
	if !inputIsConsole {
		return -1
	}
	// если поддерживается дедлайн stdin — не виснем на молчащем терминале
	_ = os.Stdin.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	defer os.Stdin.SetReadDeadline(time.Time{})
	fmt.Print("\x1b[6n")
	for {
		ev, err := readEvent()
		if err != nil {
			return -1
		}
		if ev.kind == "pos" {
			return ev.pos
		}
		pendingEv = append(pendingEv, ev) // не теряем ввод, набранный во время запроса
	}
}

// dropConfirmHots убирает из списка хотспоты «да/нет»: draw() в confirmBtn
// вызывается на каждое переключение подсветки и иначе дублирует их,
// а после выхода из confirm старые кнопки кликались бы по координатам.
func dropConfirmHots() {
	out := hots[:0]
	for _, hs := range hots {
		if hs.id != "yes" && hs.id != "no" {
			out = append(out, hs)
		}
	}
	hots = out
}

// confirm — «да/нет» с кликабельными кнопками (совместимо со старым API:
// ответ по умолчанию — «нет»; Enter, пустая строка — «нет»).
func confirm(prompt string) bool {
	return confirmBtn(prompt, false)
}

// confirmBtn рисует приглашение и кнопки [ Да ] [ Нет ] отдельным блоком
// (не трогает содержимое экрана), с подсветкой при наведении.
func confirmBtn(prompt string, def bool) bool {
	defer dropConfirmHots() // после выхода кнопки не должны остаться кликабельными
	fmt.Println(prompt)
	btnRow := cursorRow() // -1 в пайпе/файле — терминал не отвечает на ESC[6n
	if btnRow > 0 {
		btnRow++ // кнопки — строкой ниже приглашения
	}

	draw := func() {
		if btnRow > 0 {
			fmt.Printf("\x1b[%d;1H\x1b[0K", btnRow)
		}
		prefix := "  "
		yes := "[ Да ]"
		no := "[ Нет ]"
		if hoverID == "yes" {
			yes = hoverStyle(yes)
		}
		if hoverID == "no" {
			no = hoverStyle(no)
		}
		line := prefix + yes + "  " + no
		fmt.Println(line)
		if btnRow > 0 {
			// хотспоты: кликабельны только в консоли (там есть мышь)
			dropConfirmHots() // без дублей на каждой перерисовке подсветки
			yesX1, yesX2 := len(prefix)+1, len(prefix)+utf8.RuneCountInString("[ Да ]")
			noX1 := yesX2 + 3
			noX2 := noX1 + utf8.RuneCountInString("[ Нет ]") - 1
			hots = append(hots,
				hotSpot{row: btnRow, x1: yesX1, x2: yesX2, id: "yes"},
				hotSpot{row: btnRow, x1: noX1, x2: noX2, id: "no"})
		}
	}
	draw()

	var buf strings.Builder
	for {
		ev, err := readEvent()
		if err != nil {
			stdinEOF = true
			return def
		}
		switch ev.kind {
		case "up", "down":
			// стрелками переключаем Да/Нет
			nid := "no"
			if ev.kind == "up" {
				nid = "yes"
			}
			if nid != hoverID {
				hoverID = nid
				if btnRow > 0 {
					draw()
				}
			}
		case "enter":
			// Enter по подсвеченной кнопке
			if buf.Len() == 0 && (hoverID == "yes" || hoverID == "no") {
				return hoverID == "yes"
			}
			s := strings.ToLower(strings.TrimSpace(buf.String()))
			switch s {
			case "да", "д", "y", "yes":
				return true
			case "нет", "н", "n", "no":
				return false
			default:
				return def
			}
		case "char":
			buf.WriteRune(ev.r)
			fmt.Print(string(ev.r))
		case "bs":
			if buf.Len() > 0 {
				s := buf.String()
				_, sz := utf8.DecodeLastRuneInString(s)
				buf.Reset()
				buf.WriteString(s[:len(s)-sz])
				fmt.Print("\b \b")
			}
		case "click":
			if hs := hit(ev.x, ev.y); hs != nil {
				switch hs.id {
				case "yes":
					return true
				case "no":
					return false
				}
			}
		case "hover":
			nid := ""
			if hs := hit(ev.x, ev.y); hs != nil {
				nid = hs.id
			}
			if nid != hoverID && (nid == "yes" || nid == "no" || hoverID == "yes" || hoverID == "no") {
				hoverID = nid
				draw()
			}
		}
	}
}

package stress

import (
	"fmt"
	"time"
)

// JoinDebug — полный диагностированный вход на сервер: handshake → login →
// configuration → play. Возвращает журнал событий: где зашли и почему нет.
// opts — варианты ответов в configuration для перебора на незнакомых протоколах:
//
//	"ci"          — отправить Client Information при входе в config
//	"kp=NN:MM"    — на пакет NN ответить Known Packs с serverbound id MM
//	"ka=NN:MM"    — на пакет NN (4/8 байт) ответить KeepAlive с id MM
func JoinDebug(host string, port int, proto int32, hold time.Duration, opts ...string) []string {
	var log []string
	add := func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) }

	optCI := false
	optCIExtra := 0 // доп. varint-поля в конце Client Information (новые версии)
	optNoFin := false
	optKPEcho := false // эхо списка Known Packs вместо пустого ответа
	optPK := [2]int{}  // свой play-keepalive: cb, sb
	optKP := map[int]int{}
	optKA := map[int]int{}
	optFin := 0
	for _, o := range opts {
		switch {
		case o == "ci":
			optCI = true
		case o == "ci1":
			optCI, optCIExtra = true, 1
		case o == "ci2":
			optCI, optCIExtra = true, 2
		case o == "ci3":
			optCI, optCIExtra = true, 3
		case o == "nofin":
			optNoFin = true
		case o == "kpecho":
			optKPEcho = true
		case hasPrefix(o, "pk="):
			if cb, sb, ok := parsePair(trimPrefix(o, "pk=")); ok {
				optPK = [2]int{cb, sb}
			}
		case hasPrefix(o, "kp="):
			if cb, sb, ok := parsePair(trimPrefix(o, "kp=")); ok {
				optKP[cb] = sb
			}
		case hasPrefix(o, "ka="):
			if cb, sb, ok := parsePair(trimPrefix(o, "ka=")); ok {
				optKA[cb] = sb
			}
		case hasPrefix(o, "fin="):
			if v, ok := parseID(trimPrefix(o, "fin=")); ok {
				optFin = v
			}
		}
		add("option: %s", o)
	}

	if proto <= 0 {
		st, err := McPing(host, port, 8*time.Second)
		if err != nil {
			return append(log, "ping error: "+err.Error())
		}
		proto = int32(st.VersionProto)
		add("detected proto %d (%s), online %d/%d", proto, st.VersionName, st.PlayersOnline, st.PlayersMax)
	}
	if hold <= 0 {
		hold = 30 * time.Second
	}

	mc, err := mcDial(Target{Host: host, Port: port}, proto)
	if err != nil {
		return append(log, "dial/handshake: "+err.Error())
	}
	defer mc.conn.Close()
	add("tcp+handshake ok (proto %d)", proto)

	nick := PickNick()
	if err := mc.writePacket(0x00, loginStartPayload(nick, proto)); err != nil {
		return append(log, "login start write: "+err.Error())
	}
	add("login start sent as %q", nick)

	state := "login"
	deadline := time.Now().Add(hold)
	playOther := 0
	keepalives := 0
	playIDs := map[int32]int{}

	for time.Now().Before(deadline) {
		rd := time.Now().Add(20 * time.Second)
		if rd.After(deadline) {
			rd = deadline
		}
		mc.conn.SetReadDeadline(rd)
		id, data, err := mc.readPacket()
		if err != nil {
			add("read error in %s: %v", state, err)
			return log
		}
		switch state {
		case "login":
			switch id {
			case 0x00:
				add("DISCONNECT: %s", extractDisconnectReason(data))
				return log
			case 0x01:
				add("ENCRYPTION REQUEST → online-mode, further login impossible")
				return log
			case 0x02:
				add("login success ✓")
				if proto >= 764 {
					if err := mc.writePacket(0x03); err != nil {
						add("login ack write: %v", err)
						return log
					}
					add("login acknowledged → configuration state")
					state = "config"
					if optCI || proto >= 764 {
						info := clientInfoPayload(proto) // для proto>770 уже содержит +1 поле
						extra := optCIExtra
						if proto > 770 && extra > 0 {
							extra-- // одно поле уже есть в базе
						}
						for i := 0; i < extra; i++ {
							info = appendVarint(info, 0)
						}
						mc.writePacket(0x00, info)
						add("client info sent (%d extra fields)", optCIExtra)
					}
				} else {
					state = "play"
					add("→ PLAY (protocol < 1.20.2)")
				}
			case 0x03:
				th, _, err := parseVarintFrom(data)
				if err == nil && th >= 0 {
					mc.compression = th
				}
				add("set compression = %d", mc.compression)
			case 0x04:
				if msgID, n, err := parseVarintFrom(data); err == nil {
					mc.writePacket(0x02, appendVarint(nil, msgID), []byte{0})
					_ = n
				}
				add("plugin request answered")
			default:
				add("login packet id=0x%02x (%d bytes) — ignored", id, len(data))
			}

		case "config":
			cbFin, sbFin := configFinishIDs(proto)
			add("config packet id=0x%02x (%d bytes)", id, len(data))
			switch {
			case optKP[int(id)] != 0:
				sb := int32(optKP[int(id)])
				resp := appendVarint(nil, 0)
				if optKPEcho && len(data) > 0 {
					resp = data // эхо: сервер узнаёт свои же пакеты
				}
				mc.writePacket(sb, resp)
				add("KNOWN PACKS response sent (sb=0x%02x, echo=%v, %d bytes)", sb, optKPEcho, len(resp))
			case optKA[int(id)] != 0 && (len(data) == 4 || len(data) == 8):
				sb := int32(optKA[int(id)])
				mc.writePacket(sb, data)
				add("KEEPALIVE response sent (sb=0x%02x) to packet 0x%02x", sb, id)
			case id == cbFin && !optNoFin:
				sb := int32(sbFin)
				if optFin > 0 {
					sb = int32(optFin)
				}
				if err := mc.writePacket(sb); err != nil {
					add("finish-config ack write: %v", err)
					return log
				}
				add("finish config ack (0x%02x) → PLAY", sb)
				state = "play"
			case id == cbFin && optNoFin:
				add("FINISH CANDIDATE id=0x%02x (%d bytes) — nofin, observing", id, len(data))
			case id == 0x0A:
				mc.writePacket(knownPacksSB(proto), appendVarint(nil, 0))
				add("known packs answered (0x%02x)", knownPacksSB(proto))
			default:
				// пробуем прочитать payload как текст (возможная причина отказа)
				if len(data) > 0 {
					if r := extractDisconnectReason(data); r != "?" && len(r) > 1 {
						add("config 0x%02x payload TEXT: %s", id, r)
					}
				}
			}

		case "play":
			cb, sb, ok := keepaliveIDs(proto)
			if optPK[0] > 0 {
				cb, sb = int32(optPK[0]), int32(optPK[1])
				ok = true
			}
			if ok && id == cb && (len(data) == 4 || len(data) == 8) {
				if err := mc.writePacket(sb, data); err != nil {
					add("keepalive write: %v", err)
					return log
				}
				keepalives++
				if keepalives <= 5 || keepalives%10 == 0 {
					add("keepalive answered (cb=0x%02x, sb=0x%02x) #%d", cb, sb, keepalives)
				}
			} else {
				playIDs[id]++
				playOther++
			}
		}
	}
	// гистограмма: какие id вообще приходили в play (для поиска keepalive)
	if len(playIDs) > 0 {
		add("play id histogram:")
		for pid, cnt := range playIDs {
			add("  play id=0x%02x ×%d", pid, cnt)
		}
	}
	add("SUCCESS: held in state %q for %s (keepalives answered: %d)", state, hold, keepalives)
	return log
}

// knownPacksSB — serverbound id ответа SelectKnownPacks.
func knownPacksSB(proto int32) int32 {
	switch {
	case proto >= 771: //26.3/777
		return 0x07
	case proto >= 767: //1.21+
		return 0x06
	default:
		return 0x07
	}
}

// --- разбор опций ---

func hasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }
func trimPrefix(s, p string) string {
	if hasPrefix(s, p) {
		return s[len(p):]
	}
	return s
}

// parsePair разбирает "NN:MM" или "NN" (hex с0x).
func parsePair(s string) (int, int, bool) {
	parts := split2(s, ":")
	a, ok := parseID(parts[0])
	if !ok {
		return 0, 0, false
	}
	if len(parts) == 1 {
		return a, 0, true
	}
	b, ok := parseID(parts[1])
	if !ok {
		return 0, 0, false
	}
	return a, b, true
}

func split2(s, sep string) []string {
	for i := 0; i+len(sep) <= len(s); i++ {
		if s[i:i+len(sep)] == sep {
			return []string{s[:i], s[i+len(sep):]}
		}
	}
	return []string{s}
}

func parseID(s string) (int, bool) {
	if len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		s = s[2:]
	}
	v := 0
	if s == "" {
		return 0, false
	}
	for _, c := range s {
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		default:
			return 0, false
		}
		v = v*16 + d
	}
	return v, true
}

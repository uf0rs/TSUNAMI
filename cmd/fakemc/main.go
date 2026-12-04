// fakemc — тестовый оффлайн Minecraft-сервер для проверки StressForge.
// Свой, независимый код протокола (перекрёстная проверка клиента).
//
// Порты:
//
//	25566 — протокол 757 (1.16.5, без config-состояния)
//	25567 — протокол 765 (1.20.4, с config-состоянием)
//	25568 — UDP-приёмник (для UDP Flood)
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"
)

var (
	pings      atomic.Int64
	logins     atomic.Int64
	rawConns   atomic.Int64
	udpPackets atomic.Int64
	keepalives atomic.Int64
	active     atomic.Int64
	peak       atomic.Int64
)

// ---------- независимый кодек протокола ----------

func readVarint(r io.Reader) (int32, error) {
	var v int32
	var shift uint
	var b [1]byte
	for i := 0; i < 5; i++ {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		v |= int32(b[0]&0x7F) << shift
		if b[0]&0x80 == 0 {
			return v, nil
		}
		shift += 7
	}
	return 0, fmt.Errorf("varint too long")
}

func putVarint(v int32) []byte {
	var out []byte
	u := uint32(v)
	for u&^0x7F != 0 {
		out = append(out, byte(u)|0x80)
		u >>= 7
	}
	return append(out, byte(u))
}

func parseVarint(b []byte) (int32, int, error) {
	var v int32
	var shift uint
	for i := 0; i < len(b) && i < 5; i++ {
		v |= int32(b[i]&0x7F) << shift
		if b[i]&0x80 == 0 {
			return v, i + 1, nil
		}
		shift += 7
	}
	return 0, 0, fmt.Errorf("bad varint")
}

func parseString(b []byte) (string, int, error) {
	n, m, err := parseVarint(b)
	if err != nil {
		return "", 0, err
	}
	// n < 0 — 5-байтовый varint с мусором: срез m:m+n упал бы
	if n < 0 || int(n) > len(b)-m {
		return "", 0, fmt.Errorf("bad string length")
	}
	return string(b[m : m+int(n)]), m + int(n), nil
}

type packet struct {
	id   int32
	data []byte
}

func readPacket(r *bufio.Reader) (packet, error) {
	n, err := readVarint(r)
	if err != nil {
		return packet{}, err
	}
	if n <= 0 || n > 4<<20 {
		return packet{}, fmt.Errorf("bad packet length %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return packet{}, err
	}
	id, m, err := parseVarint(buf)
	if err != nil {
		return packet{}, err
	}
	return packet{id: id, data: buf[m:]}, nil
}

func frame(id int32, parts ...[]byte) []byte {
	body := putVarint(id)
	for _, p := range parts {
		body = append(body, p...)
	}
	return append(putVarint(int32(len(body))), body...)
}

func mcString(s string) []byte {
	b := putVarint(int32(len(s)))
	return append(b, s...)
}

// keepalive ids для версии (та же таблица, что ожидает клиент).
func kaIDs(proto int32) (cb, sb int32, payload int) {
	switch {
	case proto <= 758:
		return 0x00, 0x00, 4
	case proto <= 760:
		return 0x1F, 0x0F, 8
	case proto <= 766:
		return 0x24, 0x18, 8
	default:
		return 0x26, 0x18, 8
	}
}

func verName(proto int32) string {
	if proto >= 765 {
		return "1.20.4"
	}
	return "1.16.5"
}

// ---------- обработка соединения ----------

func handle(c net.Conn, proto int32) {
	defer c.Close()
	r := bufio.NewReader(c)

	// первый пакет — handshake (или пустое соединение от TCP Connect)
	c.SetReadDeadline(time.Now().Add(4 * time.Second))
	hp, err := readPacket(r)
	if err != nil {
		rawConns.Add(1)
		return
	}
	c.SetReadDeadline(time.Time{})
	if hp.id != 0x00 || len(hp.data) < 3 {
		rawConns.Add(1)
		return
	}
	// разбираем handshake независимо
	_, n, err := parseVarint(hp.data) // protocol version
	if err != nil {
		return
	}
	_, n2, err := parseString(hp.data[n:]) // host (n2 — относительно среза [n:])
	if err != nil {
		return
	}
	abs := n + n2 // абсолютный конец host
	if abs+3 > len(hp.data) {
		return
	}
	_ = binary.BigEndian.Uint16(hp.data[abs : abs+2]) // port (2 байта)
	state, _, err := parseVarint(hp.data[abs+2:])     // state
	if err != nil {
		return
	}

	switch state {
	case 1: // status
		if _, err := readPacket(r); err != nil {
			return
		}
		js := fmt.Sprintf(`{"version":{"name":%q,"protocol":%d},"players":{"max":100,"online":%d},"description":{"text":"StressForge Fake MC"}}`,
			verName(proto), proto, active.Load())
		c.Write(frame(0x00, mcString(js)))
		pings.Add(1)

	case 2: // login
		lp, err := readPacket(r) // Login Start
		if err != nil || lp.id != 0x00 {
			return
		}
		logins.Add(1)
		nv := active.Add(1)
		defer active.Add(-1)
		for {
			old := peak.Load()
			if nv <= old || peak.CompareAndSwap(old, nv) {
				break
			}
		}

		// Login Success (клиент разбирает только id)
		if _, err := c.Write(frame(0x02)); err != nil {
			return
		}
		if proto >= 764 {
			// Login Acknowledged (0x03); следом клиент шлёт Client Information (0x00)
			c.SetReadDeadline(time.Now().Add(5 * time.Second))
			if p, err := readPacket(r); err != nil {
				return
			} else if p.id != 0x03 {
				return
			}
			c.SetReadDeadline(time.Time{})
			// Finish Configuration
			if _, err := c.Write(frame(0x02)); err != nil {
				return
			}
		}

		// состояние play: keepalive каждые 2 с, считаем ответы
		cb, sb, pl := kaIDs(proto)
		payload := make([]byte, pl)
		for i := range payload {
			payload[i] = byte(i + 1)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				p, err := readPacket(r)
				if err != nil {
					return
				}
				if p.id == sb {
					keepalives.Add(1)
				}
				// прочие пакеты (Client Information, Finish Ack и т.п.) игнорируем
			}
		}()
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if _, err := c.Write(frame(cb, payload)); err != nil {
					return
				}
			}
		}
	}
}

// ---------- UDP-приёмник ----------

func udpSink(addr string) {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		fmt.Println("udp error:", err)
		return
	}
	buf := make([]byte, 65535)
	for {
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if n > 0 {
			udpPackets.Add(1)
		}
	}
}

// ---------- main ----------

func main() {
	go udpSink(":25568")
	for _, spec := range []struct {
		addr  string
		proto int32
	}{{":25566", 757}, {":25567", 765}} {
		spec := spec
		go func() {
			ln, err := net.Listen("tcp", spec.addr)
			if err != nil {
				fmt.Println("listen error:", err)
				return
			}
			fmt.Printf("fake MC %s proto=%d\n", spec.addr, spec.proto)
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go handle(c, spec.proto)
			}
		}()
	}
	fmt.Println("fake MC server running (25566/25567 tcp, 25568 udp)")
	for range time.Tick(5 * time.Second) {
		fmt.Printf("STATS pings=%d logins=%d active=%d peak=%d keepalives=%d raw=%d udp=%d\n",
			pings.Load(), logins.Load(), active.Load(), peak.Load(),
			keepalives.Load(), rawConns.Load(), udpPackets.Load())
	}
}

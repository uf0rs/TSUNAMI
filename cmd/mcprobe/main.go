// mcprobe — диагностика Minecraft-сервера: ping + пробный вход.
// Запуск: mcprobe host:port
package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"stressforge/internal/stress"
)

func main() {
	// режимы: mcprobe host:port | mcprobe -join host:port [proto] [holdSec]
	joinMode := false
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "-join" {
		joinMode = true
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Println("usage: mcprobe host:port | mcprobe -join host:port [proto] [holdSec]")
		os.Exit(2)
	}
	addr := args[0]
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Println("нужен адрес host:port:", err)
		os.Exit(2)
	}
	port, _ := strconv.Atoi(portStr)

	if joinMode {
		var proto int32
		hold := 30 * time.Second
		if len(args) > 1 {
			if p, err := strconv.Atoi(args[1]); err == nil {
				proto = int32(p)
			}
		}
		if len(args) > 2 {
			if h, err := strconv.Atoi(args[2]); err == nil && h > 0 {
				hold = time.Duration(h) * time.Second
			}
		}
		opts := args[3:]
		fmt.Printf("=== FULL JOIN %s (proto=%d hold=%s opts=%v) ===\n", addr, proto, hold, opts)
		for _, line := range stress.JoinDebug(host, port, proto, hold, opts...) {
			fmt.Println(" ", line)
		}
		return
	}

	fmt.Printf("=== PING %s:%d ===\n", host, port)
	st, err := stress.McPing(host, port, 10*time.Second)
	if err != nil {
		fmt.Println("ping error:", err)
	} else {
		fmt.Printf("version: %s (proto %d)\nonline:  %d/%d\nmotd:    %s\n",
			st.VersionName, st.VersionProto, st.PlayersOnline, st.PlayersMax, st.Motd)
	}

	proto := int32(0)
	if st != nil {
		proto = int32(st.VersionProto)
	}
	fmt.Println("=== PROBE LOGIN (пробный вход) ===")
	res := stress.ProbeLogin(host, port, proto, 10*time.Second)
	fmt.Println("result:", res)

	switch {
	case res == "ok":
		fmt.Println("=> ВХОД ВОЗМОЖЕН: сервер offline-mode, Join/Login заработает")
	case res == "online":
		fmt.Println("=> ONLINE-MODE: нужен настоящий аккаунт Microsoft — пиратские ники не заходят")
	case strings.HasPrefix(res, "rejected:"):
		fmt.Println("=> ОТКАЗ СЕРВЕРА:", strings.TrimPrefix(res, "rejected:"))
	case res == "closed":
		fmt.Println("=> СЕРВЕР ЗАКРЫЛ соединение без ответа (версия/протокол?)")
	default:
		fmt.Println("=> ОШИБКА:", res)
	}
}

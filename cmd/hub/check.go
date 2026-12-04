package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"stressforge/internal/stress"
)

// checkTarget быстрая проверка цели перед тестом: отвечает ли она и чем.
// Возвращает строку результата или ошибку недоступности.
func checkTarget(m *stress.Method, raw string) (string, error) {
	t, err := stress.TargetForMethod(m, raw)
	if err != nil {
		return "", err
	}
	switch m.Cat {
	case "WEB":
		start := time.Now()
		tr := &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10},
		}
		client := &http.Client{Transport: tr, Timeout: 8 * time.Second}
		resp, err := client.Get(t.URL())
		if err != nil {
			return "", err
		}
		n, _ := io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		_ = n
		resp.Body.Close()
		tr.CloseIdleConnections()
		return fmt.Sprintf(T("HTTP %d, %d мс", "HTTP %d, %d ms"), resp.StatusCode, time.Since(start).Milliseconds()), nil

	case "MC":
		start := time.Now()
		st, err := stress.McPing(t.Host, t.Port, 8*time.Second)
		if err != nil {
			return "", err
		}
		motd := st.Motd
		if r := []rune(motd); len(r) > 40 {
			motd = string(r[:39]) + "…"
		}
		base := fmt.Sprintf(T("%s (proto %d), онлайн %d/%d, %d мс — %s",
			"%s (proto %d), online %d/%d, %d ms — %s"),
			st.VersionName, st.VersionProto, st.PlayersOnline, st.PlayersMax,
			time.Since(start).Milliseconds(), motd)

		// Для входящих методов — пробный ЛОГИН: софт заранее знает, взойдёт ли «игрок»
		if m.ID == "mc-join" || m.ID == "mc-login" {
			switch res := stress.ProbeLogin(t.Host, t.Port, int32(st.VersionProto), 8*time.Second); {
			case res == "ok":
				return base + T(" — вход возможен (offline-mode)", " — login OK (offline-mode)"), nil
			case res == "online":
				return "", errors.New(T("сервер в online-mode: вход только с настоящим аккаунтом Microsoft — Join/Login не сработают",
					"server is online-mode: only a real Microsoft account can join — Join/Login will not work"))
			case strings.HasPrefix(res, "rejected:"):
				return "", fmt.Errorf(T("сервер отклонил вход: %s",
					"server rejected the login: %s"), strings.TrimPrefix(res, "rejected:"))
			case res == "closed":
				return "", errors.New(T("сервер закрыл соединение на входе (версия/настройки?)",
					"server closed the connection during login (version/settings?)"))
			default:
				return "", fmt.Errorf(T("вход не удался: %s", "login failed: %s"), strings.TrimPrefix(res, "err:"))
			}
		}
		return base, nil

	default: // NET
		if m.ID == "udp-flood" {
			conn, err := net.DialTimeout("udp", t.HostPort(), 5*time.Second)
			if err != nil {
				return "", err
			}
			conn.Close()
			return T("UDP-адрес принимается", "UDP address accepts"), nil
		}
		start := time.Now()
		conn, err := net.DialTimeout("tcp", t.HostPort(), 5*time.Second)
		if err != nil {
			return "", err
		}
		conn.Close()
		return fmt.Sprintf(T("TCP-порт открыт, %d мс", "TCP port open, %d ms"), time.Since(start).Milliseconds()), nil
	}
}

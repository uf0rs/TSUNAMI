// Package stress — методы нагрузочного тестирования: web, TCP/UDP, Minecraft.
// Порядок в реестре Methods — от самых слабых к самым сильным.
package stress

import (
	"context"
	"fmt"
	"math/rand"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"stressforge/internal/i18n"
)

// Kind — тип цели.
type Kind int

const (
	KindWeb Kind = iota // http:// или https://
	KindSrv             // host:port (TCP/UDP/Minecraft)
)

// Target — тестовая цель.
type Target struct {
	Raw    string
	Kind   Kind
	Scheme string // http / https / tcp / udp / mc
	Host   string
	Port   int
	Path   string // для веба (путь + query)
}

// HostPort адрес цели.
func (t Target) HostPort() string {
	return net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
}

// URL полный URL для веб-цели.
func (t Target) URL() string {
	return t.Scheme + "://" + t.HostPort() + t.Path
}

// ParseWeb разбирает веб-цель: «site.com», «site.com/path», «https://site.com».
func ParseWeb(raw string) (Target, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Target{}, errf("пустая цель")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Target{}, errf("не удалось разобрать цель: %v", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Target{}, errf("нужен http:// или https://, получено %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return Target{}, errf("в цели нет хоста")
	}
	port := 80
	if u.Scheme == "https" {
		port = 443
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" { // иначе query терялся: /search?q=x → /searchq=x → 404
		path += "?" + u.RawQuery
	}
	return Target{Raw: raw, Kind: KindWeb, Scheme: u.Scheme, Host: host, Port: port, Path: path}, nil
}

// ParseSrv разбирает серверную цель: «host», «host:port». defaultPort — если порт не указан.
func ParseSrv(raw string, defaultPort int, scheme string) (Target, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Target{}, errf("пустая цель")
	}
	raw = strings.TrimPrefix(raw, "mc://")
	host, portStr, err := net.SplitHostPort(raw)
	if err != nil {
		host, portStr = raw, ""
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return Target{}, errf("в цели нет хоста")
	}
	port := defaultPort
	if portStr != "" {
		if n, err := strconv.Atoi(portStr); err == nil && n > 0 && n < 65536 {
			port = n
		} else {
			return Target{}, errf("некорректный порт %q", portStr)
		}
	}
	return Target{Raw: raw, Kind: KindSrv, Scheme: scheme, Host: host, Port: port}, nil
}

type targetError string

func (e targetError) Error() string { return string(e) }
func errf(format string, a ...any) error {
	return targetError(fmt.Sprintf(format, a...))
}

// Params — параметры запуска.
type Params struct {
	Threads int               // 0 = авто
	RPS     int               // -1 = авто, 0 = без лимита
	Seconds int               // 0 = авто
	Extra   map[string]string // тонкие настройки метода
}

// ExtraInt читает числовую настройку.
func (p Params) ExtraInt(key string, def int) int {
	if p.Extra == nil {
		return def
	}
	if v, ok := p.Extra[key]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

// ExtraStr читает строковую настройку.
func (p Params) ExtraStr(key, def string) string {
	if p.Extra == nil {
		return def
	}
	if v, ok := p.Extra[key]; ok && v != "" {
		return v
	}
	return def
}

// Stats — атомарная статистика задания.
type Stats struct {
	Requests atomic.Int64
	Errors   atomic.Int64
	Active   atomic.Int64 // открытые соединения
	Bytes    atomic.Int64
	Started  time.Time
	noteMu   sync.Mutex
	note     string
	errMu    sync.Mutex
	lastErr  string // классифицированная причина последней ошибки
}

// NewStats создаёт статистику.
func NewStats() *Stats {
	return &Stats{Started: time.Now()}
}

// SetNote — короткая подсказка (например, «142 мс»).
func (s *Stats) SetNote(v string) {
	s.noteMu.Lock()
	s.note = v
	s.noteMu.Unlock()
}

// Note забирает подсказку.
func (s *Stats) Note() string {
	s.noteMu.Lock()
	defer s.noteMu.Unlock()
	return s.note
}

// Elapsed секунд с начала.
func (s *Stats) Elapsed() float64 {
	if s.Started.IsZero() {
		return 0
	}
	return time.Since(s.Started).Seconds()
}

// Snapshot — снимок счётчиков.
func (s *Stats) Snapshot() (req, errs, active, bytes int64, elapsed float64, note string) {
	return s.Requests.Load(), s.Errors.Load(), s.Active.Load(), s.Bytes.Load(), s.Elapsed(), s.Note()
}

// RecordErr считает ошибку и запоминает классифицированную причину —
// так в подсказках видно, ПОЧЕМУ идут ошибки (оффлайн? бан? нет портов?).
func (s *Stats) RecordErr(err error) {
	s.Errors.Add(1)
	if err == nil {
		return
	}
	msg := err.Error()
	var kind string
	switch {
	case strings.Contains(msg, "refused"):
		kind = i18n.T("соединение отклонено — сервер оффлайн или забанил IP",
			"connection refused — server offline or IP banned")
	case strings.Contains(msg, "forcibly closed") || strings.Contains(msg, "reset"):
		kind = i18n.T("сброс — срабатывает защита сервера/прокси",
			"connection reset — server/proxy protection kicked in")
	case strings.Contains(msg, "timed out") || strings.Contains(msg, "timeout"):
		kind = i18n.T("таймаут — порт фильтруется или сеть",
			"timeout — port filtered or network issue")
	case strings.Contains(msg, "already in use") || strings.Contains(msg, "no buffer") ||
		strings.Contains(msg, "too many") || strings.Contains(msg, "No free"):
		kind = i18n.T("нет свободных портов этого ПК — подождите 1-3 минуты",
			"no free ports on this PC — wait 1-3 minutes")
	case strings.Contains(msg, "EOF") || strings.Contains(msg, "closed"):
		kind = i18n.T("сервер закрыл соединение", "server closed the connection")
	default:
		if r := []rune(msg); len(r) > 90 {
			msg = string(r[:89]) + "…"
		}
		kind = msg
	}
	s.errMu.Lock()
	s.lastErr = kind
	s.errMu.Unlock()
}

// LastErr — последняя классифицированная причина ошибок.
func (s *Stats) LastErr() string {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.lastErr
}

// limiter — ограничитель RPS; nil-канал = без лимита.
type limiter struct {
	ch   chan struct{}
	done <-chan struct{}
}

func newLimiter(ctx context.Context, rps int) *limiter {
	if rps <= 0 {
		return &limiter{}
	}
	ch := make(chan struct{}, rps)
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				for i := 0; i < rps; i++ {
					select {
					case ch <- struct{}{}:
					default:
						i = rps // канал полон
					}
				}
			}
		}
	}()
	return &limiter{ch: ch, done: ctx.Done()}
}

// wait возвращает false, если контекст завершён.
func (l *limiter) wait() bool {
	if l.ch == nil {
		return true
	}
	select {
	case <-l.done:
		return false
	case <-l.ch:
		return true
	}
}

// sleepOrDone спит или возвращает false при отмене.
func sleepOrDone(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// backoffSleep — экспоненциальная пауза при ошибках подряд (с джиттером):
// 10мс → 20 → 40 … до ~1с. Сбрасывается при успехе (resetBackoff).
// Защищает от «шторма» ошибок на мёртвой цели и от синхронных ретраев.
func backoffSleep(ctx context.Context, fails *int) bool {
	if *fails < 1 {
		*fails = 1
	}
	if *fails > 7 {
		*fails = 7
	}
	d := time.Duration(10*(1<<(*fails-1))) * time.Millisecond // 10…640 мс
	d += time.Duration(rand.Intn(150)) * time.Millisecond     // джиттер
	*fails++
	return sleepOrDone(ctx, d)
}

// resetBackoff сбрасывает счётчик после успеха.
func resetBackoff(fails *int) { *fails = 0 }

// jitterMS случайная пауза в диапазоне [min, max) миллисекунд.
func jitterMS(ctx context.Context, min, max int) bool {
	if max <= min {
		return sleepOrDone(ctx, time.Duration(min)*time.Millisecond)
	}
	d := min + rand.Intn(max-min)
	return sleepOrDone(ctx, time.Duration(d)*time.Millisecond)
}

// randStr случайная строка.
func randStr(n int) string {
	const alnum = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = alnum[rand.Intn(len(alnum))]
	}
	return string(b)
}

// randIP случайный IP (для заголовков).
func randIP() string {
	return strconv.Itoa(1+rand.Intn(223)) + "." + strconv.Itoa(rand.Intn(256)) + "." +
		strconv.Itoa(rand.Intn(256)) + "." + strconv.Itoa(1+rand.Intn(254))
}

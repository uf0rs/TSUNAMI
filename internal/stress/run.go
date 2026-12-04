package stress

import (
	"context"
	"time"
)

// TargetForMethod парсит строку цели под категорию метода.
func TargetForMethod(m *Method, raw string) (Target, error) {
	switch m.Cat {
	case "WEB":
		return ParseWeb(raw)
	case "MC":
		return ParseSrv(raw, 25565, "mc")
	default:
		return ParseSrv(raw, 80, "tcp")
	}
}

// RunFor — универсальный запуск: подставляет дефолты метода и ограничивает время.
// Блокируется до завершения теста (по таймауту или отмене ctx).
func RunFor(ctx context.Context, m *Method, t Target, p Params, s *Stats) {
	if p.Threads <= 0 {
		p.Threads = m.Threads
	}
	if p.RPS < 0 {
		p.RPS = m.RPS
	}
	if p.Seconds <= 0 {
		p.Seconds = m.Seconds
	}
	if p.Extra == nil {
		p.Extra = map[string]string{}
	}
	cctx, cancel := context.WithTimeout(ctx, time.Duration(p.Seconds)*time.Second)
	defer cancel()
	m.Run(cctx, t, p, s)
}

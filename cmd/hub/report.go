package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ensureReport сохраняет отчёт о тесте ровно один раз (потокобезопасно).
// Возвращает путь к файлу (или "" при ошибке).
func (run *TestRun) ensureReport(h *Hub, snap testSnapshot, status string) string {
	run.repMu.Lock()
	defer run.repMu.Unlock()
	if run.reportPath != "" {
		return run.reportPath
	}
	dir := filepath.Join(exeDir(), "reports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		h.logf.Printf("не удалось создать папку отчётов: %v", err)
		return ""
	}
	name := fmt.Sprintf("%s__%s.txt", run.Started.Format("2006-01-02_15-04-05"), safeName(run.Method.ID))
	path := filepath.Join(dir, name)

	who := make([]string, 0, 2)
	if len(run.AgentIDs) > 0 {
		who = append(who, fmt.Sprintf(T("%d ПК(ов)", "%d PC(s)"), len(run.AgentIDs)))
	}
	if run.Local {
		who = append(who, T("локально", "locally"))
	}
	whoStr := strings.Join(who, " + ")
	if whoStr == "" {
		whoStr = "—"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", T("TSUNAMI — отчёт о стресс-тесте", "TSUNAMI — stress test report"))
	fmt.Fprintf(&b, "%s\n", T("Создатель: @uf0rs | Telegram: @HSIIHprime | https://uf0rs.studio/ | github.com/uf0rs",
		"Author: @uf0rs | Telegram: @HSIIHprime | https://uf0rs.studio/ | github.com/uf0rs"))
	fmt.Fprintf(&b, "%s\n", strings.Repeat("=", 62))
	fmt.Fprintf(&b, "%s %s\n", T("Дата:     ", "Date:     "), run.Started.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "%s %s (%s) %s\n", T("Метод:    ", "Method:   "), run.Method.NameL(), run.Method.ID, stars(run.Method.Power))
	fmt.Fprintf(&b, "%s %s\n", T("Цель:     ", "Target:   "), run.TargetRaw)
	fmt.Fprintf(&b, "%s %d %s | %s %d | RPS %d\n", T("Режим:    ", "Mode:     "),
		run.Params.Seconds, T("сек", "sec"), T("потоков", "workers"), run.Params.Threads, run.Params.RPS)
	fmt.Fprintf(&b, "%s %s\n", T("ПК:       ", "PCs:      "), whoStr)
	fmt.Fprintf(&b, "%s %s %s\n", T("Статус:   ", "Status:   "), status, fmtDur(snap.Elapsed))
	fmt.Fprintf(&b, "%s\n", strings.Repeat("-", 62))
	fmt.Fprintf(&b, "%-18s %10s %10s %10s\n", T("ПК", "PC"), T("ЗАПРОСЫ", "REQ"), T("ОШИБКИ", "ERR"), T("СОЕД.", "CONNS"))
	for _, r := range snap.Rows {
		label := r.Name
		if r.Host != "" && r.Name != "ЛОКАЛ" {
			label = r.Name + " " + trunc(r.Host, 12)
		}
		if r.NoLink {
			label += " " + T("(нет связи)", "(offline)")
		}
		fmt.Fprintf(&b, "%-18s %10d %10d %10d\n", label, r.Job.Requests, r.Job.Errors, r.Job.Active)
	}
	fmt.Fprintf(&b, "%s\n", strings.Repeat("-", 62))
	fmt.Fprintf(&b, T("ИТОГО: %d запросов, %d ошибок, %d открытых соединений",
		"TOTAL: %d requests, %d errors, %d open connections")+"\n",
		snap.TotalReq, snap.TotalErr, snap.TotalConn)
	fmt.Fprintf(&b, "%s\n", strings.Repeat("=", 62))

	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		h.logf.Printf("не удалось записать отчёт: %v", err)
		return ""
	}
	run.reportPath = path
	h.logf.Printf("Отчёт сохранён: %s", path)
	return path
}

// safeName делает строку пригодной для имени файла.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if out == "" {
		out = "test"
	}
	return out
}

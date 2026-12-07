package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"stressforge/internal/i18n"
	"stressforge/internal/stress"
)

// ---------- шапка и главное меню ----------

// printHeader — единственная шапка: компактный баннер + строка состояния.
func (h *Hub) printHeader() {
	online := h.onlineAgents()
	total := len(h.numberedAgents())
	h.mu.Lock()
	tgts := len(h.targets)
	test := h.test
	fwHint := h.needFirewall
	msg := h.lastMsg
	h.mu.Unlock()

	const w = 58
	wprintln(c(CBlue, " ╔"+strings.Repeat("═", w+2)+"╗"))
	for _, line := range []string{
		"TSUNAMI V" + version + " BETA — " + T("стресс-тест систем", "stress testing platform"),
		T("сайты · интернет · Minecraft · TCP/UDP · 20 методов", "web · internet · Minecraft · TCP/UDP · 20 methods"),
		"@uf0rs · @HSIIHprime · uf0rs.studio · github.com/uf0rs",
	} {
		wprintln(c(CBlue, " ║") + " " + c(CBold, pad(line, w)) + " " + c(CBlue, "║"))
	}
	wprintln(c(CBlue, " ╚"+strings.Repeat("═", w+2)+"╝"))
	if isFree() {
		wprintln(c(CYellow, "  "+freeBanner()))
	}

	wprintln(fmt.Sprintf("  :%d · %s: %s · %s: %s/%d · %s: %d",
		h.port,
		T("IP для агентов", "agents IP"), c(CGreen, h.lanIP()),
		T("ПК", "PCs"), c(CGreen, fmt.Sprintf(T("%d онлайн", "%d online"), len(online))), total,
		T("Цели", "Targets"), tgts))

	switch {
	case test == nil:
		wprintln("  " + T("Тест", "Test") + ": " + c(CGray, T("нет — запуск в [3]", "none — start with [3]")))
	default:
		snap := h.snapshot()
		if snap.Done {
			wprintln("  " + T("Тест", "Test") + ": " + c(CGreen, "✓ "+trunc(test.Method.NameL(), 40)+" — "+T("завершён", "finished")))
		} else {
			wprintln("  " + T("Тест", "Test") + ": " + c(CYellow, fmt.Sprintf("%s — %s / %d %s",
				trunc(test.Method.NameL(), 36), fmtDur(snap.Elapsed), test.Params.Seconds, T("с", "s"))))
		}
	}
	if fwHint {
		wprintln("  " + c(CYellow, T("⚠ брандмауэр: агенты не подключатся — настройте в [8]",
			"⚠ firewall: agents cannot connect — configure in [8]")))
	}
	if msg != "" {
		wprintln("  " + msg)
	}
	wprintln("")
}
func (h *Hub) printMenu() {
	items := []struct{ key, name, hint string }{
		{"1", T("ПК (агенты)", "PCs (agents)"), T("1ПК, 2ПК, 3ПК… список и удаление", "1PC, 2PC, 3PC… list & remove")},
		{"2", T("Цели", "Targets"), T("сайты и серверы для теста", "sites and servers to test")},
		{"3", T("Запустить стресс-тест", "Run stress test"), T("цель → метод → проверка → ПК", "target → method → check → PCs")},
		{"4", T("Остановить тест", "Stop test"), ""},
		{"5", T("Мониторинг", "Monitor"), T("живая статистика всех ПК", "live stats of all PCs")},
		{"6", T("Создать agent.exe", "Create agent.exe"), T("подключить другой ПК", "connect another PC")},
		{"7", T("Методы", "Methods"), T("что делает каждый из 20 методов", "what each of the 20 methods does")},
		{"8", T("Настройки", "Settings"), T("брандмауэр · uf0rs.stres · отчёты · язык", "firewall · uf0rs.stres · reports · language")},
		{"9", T("Об авторе", "About"), ""},
		{"0", T("Выход", "Exit"), ""},
	}
	for _, it := range items {
		head := fmt.Sprintf("  [%s] %s", it.key, it.name)
		line := pad(head, 32)
		if it.hint != "" {
			line += c(CGray, it.hint)
		}
		whot(it.key, line)
	}
	wprintln("")
}

// ---------- [1] ПК ----------

func (h *Hub) menuAgents() {
	msg := ""
	for {
		agents := h.numberedAgents()
		showScreen(func() {
			wprintln("")
			wprintln(c(CBold, " ══ "+T("ПК (агенты) — клик по ПК = удаление", "PCs (agents) — click a PC to remove")+" ══"))
			if isFree() {
				wprintln(c(CGray, "  "+freeUpsell()))
			}
			if msg != "" {
				wprintln("  " + msg)
			}
			if len(agents) == 0 {
				wprintln(c(CYellow, "  "+T("ПК не подключены.", "No PCs connected.")))
				wprintln(c(CGray, "  "+T("Создайте agent.exe (пункт [6]) и запустите его на другом ПК —",
					"Create agent.exe (item [6]) and run it on another PC —")))
				wprintln(c(CGray, "  "+T("ПК появится здесь и останется привязанным, пока вы не нажмёте «удалить».",
					"The PC will appear here and stay bound until you press “remove”.")))
			}
			for _, na := range agents {
				status := c(CGreen, T("● онлайн", "● online"))
				if !na.Online {
					status = c(CRed, fmt.Sprintf("● "+T("оффлайн", "offline")+" %s", roundDur(na.StaleFor)))
				}
				whot(strconv.Itoa(na.N), fmt.Sprintf("  %s %s %s %s",
					c(CBold, fmt.Sprintf(T("%dПК", "%dPC"), na.N)),
					c(CCyan, trunc(na.A.Hello.Hostname, 20)),
					c(CGray, "["+na.A.RemoteAddr+"]"),
					status))
				wprintln(fmt.Sprintf("      %s | %s %s | v%s | %s %s",
					na.A.Hello.OS+"/"+na.A.Hello.Arch,
					strconv.Itoa(na.A.Hello.Cores),
					T("ядер", "cores"),
					na.A.Hello.Version,
					T("подключён", "connected"),
					na.A.ConnectedAt.Format("15:04:05")))

				na.A.mu.Lock()
				jobList := na.A.jobs
				na.A.mu.Unlock()
				if len(jobList) == 0 {
					wprintln(c(CGray, "  "+T("заданий нет", "no jobs")))
				}
				for _, j := range jobList {
					st := c(CYellow, T("идёт", "running"))
					if j.Done {
						st = c(CGreen, T("завершено", "done"))
					}
					wprintln(fmt.Sprintf("      %s → %s | %s | %s %s, %s %s, %s %d",
						j.Method, trunc(j.Target, 44), st,
						T("запросов", "req"), fmtN(j.Requests),
						T("ошибок", "err"), fmtN(j.Errors),
						T("соединений", "conns"), j.Active))
					if j.Note != "" {
						wprintln(c(CGray, "      "+j.Note))
					}
					if j.Errors > 0 && j.LastErr != "" {
						wprintln(c(CRed, "      "+T("причина ошибок: ", "error cause: ")+j.LastErr))
					}
				}
			}
			wprintln("")
			whot("back", c(CGray, "  ← "+T("Назад", "Back")))
		})
		ans := readLine("  " + T("Номер ПК для удаления / «назад» (Enter — назад): ",
			"PC number to remove / “back” (Enter = back): "))
		msg = ""
		if ans == "" || ans == "back" || ans == "назад" {
			return
		}
		n, err := strconv.Atoi(ans)
		if err != nil || n < 1 || n > len(agents) {
			msg = c(CRed, "✗ "+T("Нет такого номера.", "No such number."))
			continue
		}
		na := agents[n-1]
		if !confirm(fmt.Sprintf(T("  Удалить %dПК %s? ПК отключится и завершит работу.",
			"  Remove %dPC %s? The PC will disconnect and shut down."), na.N, na.A.Hello.Hostname)) {
			msg = c(CGray, T("Удаление отменено.", "Removal cancelled."))
			continue
		}
		if h.deleteAgent(na.ID) {
			msg = c(CGreen, fmt.Sprintf(T("✓ %dПК удалён.", "✓ %dPC removed."), na.N))
		}
	}
}

// ---------- [2] Цели ----------

func (h *Hub) menuTargets() {
	msg := ""
	for {
		h.mu.Lock()
		targets := append([]TargetEntry(nil), h.targets...)
		h.mu.Unlock()

		showScreen(func() {
			wprintln("")
			wprintln(c(CBold, " ══ "+T("Цели — клик по цели = выбор", "Targets — click a target to select")+" ══"))
			if msg != "" {
				wprintln("  " + msg)
			}
			if len(targets) == 0 {
				wprintln(c(CGray, "  "+T("Целей пока нет.", "No targets yet.")))
			}
			for i, t := range targets {
				tag := c(CBlue, "[WEB]")
				if t.Kind == "SRV" {
					tag = c(CPurple, "[SRV]")
				}
				whot(strconv.Itoa(i+1), fmt.Sprintf("  %s) %s %s", c(CBold, strconv.Itoa(i+1)), tag, t.Raw))
			}
			wprintln("")
			build := func(h string) string {
				a := pad("["+T("a", "a")+"] "+T("добавить", "add"), 14)
				d := pad("["+T("d", "d")+"] "+T("удалить", "remove"), 14)
				if h == "a" {
					a = hoverStyle(a)
				}
				if h == "d" {
					d = hoverStyle(d)
				}
				return "  " + a + d
			}
			wlineHot(build,
				hotSpot{x1: 3, x2: 16, id: "a"},
				hotSpot{x1: 17, x2: 31, id: "d"})
			whot("back", c(CGray, "  ← "+T("Назад", "Back")))
		})
		ans := strings.ToLower(readLine("  " + T("Выбор: ", "Choice: ")))
		msg = ""
		switch ans {
		case "", "back", "назад":
			return
		case "a", "а":
			kind := readLine("  " + T("Тип: [1] веб-сайт (http/https) | [2] сервер TCP/UDP/MC (host:port): ",
				"Type: [1] website (http/https) | [2] TCP/UDP/MC server (host:port): "))
			raw := readLine("  " + T("Цель: ", "Target: "))
			if raw == "" {
				msg = c(CRed, "✗ "+T("Пустая цель.", "Empty target."))
				continue
			}
			var te TargetEntry
			if kind == "2" {
				if _, err := stress.ParseSrv(raw, 25565, "tcp"); err != nil {
					msg = c(CRed, "✗ "+err.Error())
					continue
				}
				te = TargetEntry{Raw: raw, Kind: "SRV"}
			} else {
				if _, err := stress.ParseWeb(raw); err != nil {
					msg = c(CRed, "✗ "+err.Error())
					continue
				}
				te = TargetEntry{Raw: raw, Kind: "WEB"}
			}
			h.mu.Lock()
			h.targets = append(h.targets, te)
			h.mu.Unlock()
			msg = c(CGreen, "✓ "+T("цель добавлена.", "target added."))
		case "d", "д":
			num := readLine("  " + T("Номер цели для удаления: ", "Target number to remove: "))
			i, err := strconv.Atoi(num)
			if err != nil || i < 1 || i > len(targets) {
				msg = c(CRed, "✗ "+T("Нет такого номера.", "No such number."))
				continue
			}
			h.mu.Lock()
			h.targets = append(h.targets[:i-1], h.targets[i:]...)
			h.mu.Unlock()
			msg = c(CGreen, "✓ "+T("цель удалена.", "target removed."))
		default:
			msg = c(CRed, "✗ "+T("Неизвестная команда.", "Unknown command."))
		}
	}
}

// ---------- [3] запуск теста ----------

// wiz — состояние мастера запуска. Каждый шаг рисуется на экране,
// варианты выбора подсвечиваются и открываются кликом мыши
// (эквивалент ввода номера с клавиатуры).
type wiz struct {
	h        *Hub
	step     int //1 цель · 2 метод · 3 версия+параметры · 4 куда · 5 подтверждение
	targets  []TargetEntry
	err      string
	target   string
	manual   bool
	m        *stress.Method
	checkOK  string
	checkErr string
	// версия Minecraft (для join/login)
	proto         int //0 = авто
	versionChosen bool
	versionLabel  string
	// параметры
	seconds, threads, rps int
	hold                  int
	extra                 map[string]string
	paramsDone            bool
	// куда
	agents    []numberedAgent
	where     string
	selecting bool
	agentIDs  []string
	local     bool
}

// needsVersion — методу нужен выбор версии протокола (реальные игроки).
func (w *wiz) needsVersion() bool {
	return w.m != nil && (w.m.ID == "mc-join" || w.m.ID == "mc-login")
}

// mcVersions — пресеты версий Minecraft (label → protocol number).
var mcVersions = []struct {
	Label string
	Proto int
}{
	{"1.8.x", 47}, {"1.9.4", 110},
	{"1.10.2", 210}, {"1.11.2", 315},
	{"1.12.2", 335}, {"1.13.2", 393},
	{"1.14.4", 477}, {"1.15.2", 573},
	{"1.16.5", 735}, {"1.17.1", 755},
	{"1.18.2", 758}, {"1.19.4", 762},
	{"1.20.1", 763}, {"1.20.4", 765},
	{"1.20.6", 766}, {"1.21.1", 768},
	{"1.21.4", 769}, {"1.21.5+", 770},
	{"26.3", 777},
}

func versionLabelFor(proto int) string {
	for _, v := range mcVersions {
		if v.Proto == proto {
			return v.Label
		}
	}
	return fmt.Sprintf("proto %d", proto)
}

func (w *wiz) draw() {
	wprintln("")
	wprintln(c(CBold, " ══ "+T("Запуск стресс-теста", "Run stress test")+" ══"))
	if w.err != "" {
		wprintln(c(CRed, "  ✗ "+w.err))
	}

	// --- шаг 1: цель ---
	if w.target == "" {
		wprintln(c(CBold, "  "+T("Шаг 1. Цель:", "Step 1. Target:")))
		if len(w.targets) > 0 && !w.manual {
			for i, t := range w.targets {
				tag := "[WEB]"
				if t.Kind == "SRV" {
					tag = "[SRV]"
				}
				whot(strconv.Itoa(i+1), fmt.Sprintf("    %d) %s %s", i+1, tag, t.Raw))
			}
			whot("0", "    0) "+T("Ввести вручную", "Enter manually"))
		} else {
			w.manual = true
			wprintln(c(CGray, "    site.com · site.com/path · mc.server.net:25565"))
		}
	} else {
		wprintln("  " + T("Шаг 1. Цель:", "Step 1. Target:") + " " + c(CGreen, w.target))
	}

	// --- шаг 2: метод (сетка 2 колонки, кликабельно) ---
	if w.step == 2 && w.m == nil {
		wprintln(c(CBold, "  "+T("Шаг 2. Метод (описание каждого — [7]):", "Step 2. Method (details of each — [7]):")))
		for i := 0; i < len(stress.Methods); i += 2 {
			idL := strconv.Itoa(i + 1)
			left := fmt.Sprintf("%2d) %s", i+1, gridMethodName(stress.Methods[i]))
			idR := strconv.Itoa(i + 2)
			right := ""
			if i+1 < len(stress.Methods) {
				right = fmt.Sprintf("%2d) %s", i+2, gridMethodName(stress.Methods[i+1]))
			}
			padN := 38 - utf8.RuneCountInString(left)
			if padN < 0 {
				padN = 0
			}
			build := func(h string) string {
				l := left
				if h == idL {
					l = hoverStyle(left)
				}
				out := "   " + l + strings.Repeat(" ", padN)
				if right != "" {
					r := right
					if h == idR {
						r = hoverStyle(right)
					}
					out += r
				}
				return out
			}
			spots := []hotSpot{{x1: 4, x2: 42, id: idL}}
			if right != "" {
				spots = append(spots, hotSpot{x1: 44, x2: 92, id: idR})
			}
			wlineHot(build, spots...)
		}
		whot("back", c(CGray, "  ← "+T("Назад (к цели)", "Back (to target)")))
	}

	// --- проверка цели ---
	if w.m != nil && w.step < 5 {
		if w.checkOK != "" {
			wprintln(c(CGreen, "  ✓ "+T("Цель отвечает: ", "Target responds: ")+w.checkOK))
		}
		if w.checkErr != "" {
			wprintln(c(CYellow, "  ⚠ "+T("Цель не отвечает: ", "Target does not respond: ")+w.checkErr))
		}
	}

	// --- шаг 3: выбор версии Minecraft (реальные игроки) ---
	if w.step == 3 && !w.versionChosen && w.needsVersion() {
		wprintln(c(CBold, "  "+T("Шаг 3. Версия Minecraft (сервера):", "Step 3. Minecraft (server) version:")))
		wprintln(c(CGray, "    "+T("Вход только на offline-mode сервер (online-mode требует настоящих аккаунтов).",
			"Join works on offline-mode servers only (online-mode requires real accounts).")))
		whot("v:0", "    ["+T("авто", "auto")+"] "+T("определить самому (ping)", "detect automatically (ping)"))
		for i := 0; i < len(mcVersions); i += 2 {
			idL := "v:" + strconv.Itoa(mcVersions[i].Proto)
			left := fmt.Sprintf("%2d) %-10s %d", i+1, mcVersions[i].Label, mcVersions[i].Proto)
			idR := ""
			right := ""
			if i+1 < len(mcVersions) {
				idR = "v:" + strconv.Itoa(mcVersions[i+1].Proto)
				right = fmt.Sprintf("%2d) %-10s %d", i+2, mcVersions[i+1].Label, mcVersions[i+1].Proto)
			}
			padN := 24 - utf8.RuneCountInString(left)
			if padN < 0 {
				padN = 0
			}
			build := func(h string) string {
				l := left
				if h == idL {
					l = hoverStyle(left)
				}
				out := "    " + l + strings.Repeat(" ", padN)
				if right != "" {
					r := right
					if h == idR {
						r = hoverStyle(right)
					}
					out += r
				}
				return out
			}
			spots := []hotSpot{{x1: 5, x2: 32, id: idL}}
			if idR != "" {
				spots = append(spots, hotSpot{x1: 33, x2: 62, id: idR})
			}
			wlineHot(build, spots...)
		}
		whot("v:custom", "    ["+T("свой", "custom")+"] "+T("ввести номер протокола", "enter protocol number"))
		whot("back", c(CGray, "  ← "+T("Назад (к методу)", "Back (to method)")))
		return
	}

	// --- описание метода (после версии/на шаге2) ---
	if w.m != nil && w.step < 5 && !(!w.versionChosen && w.needsVersion() && w.step == 3) {
		if w.step == 2 || w.step == 3 {
			wprintln(c(CCyan, "  "+T("Метод", "Method")+" «"+w.m.NameL()+"» "+stars(w.m.Power)+":"))
			printHow(w.m.HowL())
		}
	}

	// --- сводка по параметрам ---
	if w.seconds > 0 {
		wprintln("")
		if w.needsVersion() && w.versionLabel != "" {
			wprintln(T("  Версия: ", "  Version: ") + c(CGreen, w.versionLabel))
		}
		thrStr := T("авто", "auto")
		if w.threads > 0 {
			thrStr = strconv.Itoa(w.threads)
		}
		rpsStr := "—"
		switch {
		case w.rps > 0:
			rpsStr = strconv.Itoa(w.rps)
		case w.rps == 0:
			rpsStr = T("без лимита", "unlimited")
		}
		wprintln(fmt.Sprintf("  "+T("Параметры: %d с · потоков %s · RPS %s",
			"Params: %ds · workers %s · RPS %s"), w.seconds, thrStr, rpsStr))
	}

	// --- шаг 4: куда ---
	if w.step == 4 && w.where == "" {
		wprintln(c(CBold, "  "+T("Шаг 4. Куда направить тест:", "Step 4. Where to run the test:")))
		whot("1", fmt.Sprintf("    1) "+T("Все подключённые ПК (%d онлайн) + этот ПК",
			"All connected PCs (%d online) + this PC"), len(w.agents)))
		whot("2", "    2) "+T("Только этот ПК", "Only this PC"))
		whot("3", "    3) "+T("Выбрать ПК вручную", "Pick PCs manually"))
		whot("0", "    0) "+T("Отмена", "Cancel"))
		whot("back", c(CGray, "  ← "+T("Назад (к параметрам)", "Back (to params)")))
	}
	if w.step == 4 && w.where == "3" && w.selecting {
		wprintln(c(CBold, "  "+T("Какие ПК участвуют (введите номера):", "Which PCs participate (enter numbers):")))
		for _, na := range w.agents {
			wprintln(fmt.Sprintf("    %d) %d%s %s", na.N, na.N, T("ПК", "PC"), na.A.Hello.Hostname))
		}
		whot("back", c(CGray, "  ← "+T("Назад (другой способ выбора)", "Back (different selection)")))
	}

	// --- шаг 5: подтверждение (кнопки кликабельны) ---
	if w.step == 5 {
		wprintln("")
		wprintln(c(CBold, "  "+T("Шаг 5. Подтверждение:", "Step 5. Confirm:")))
		wprintln(fmt.Sprintf("    %s:  %s %s", T("Метод", "Method"), w.m.NameL(), c(CGray, stars(w.m.Power))))
		wprintln("    " + T("Цель:", "Target:  ") + " " + w.target)
		if w.needsVersion() && w.versionLabel != "" {
			wprintln("    " + T("Версия:", "Version: ") + " " + c(CGreen, w.versionLabel))
		}
		who := make([]string, 0, 2)
		if len(w.agentIDs) > 0 {
			who = append(who, fmt.Sprintf(T("%d ПК(ов)", "%d PC(s)"), len(w.agentIDs)))
		}
		if w.local {
			who = append(who, T("этот ПК", "this PC"))
		}
		wprintln("    " + T("ПК:", "PCs:     ") + " " + strings.Join(who, " + "))
		// для Minecraft — сколько игроков войдёт суммарно
		if w.m.ID == "mc-join" || w.m.ID == "mc-login" {
			label := T("Игроков", "Players")
			if w.m.ID == "mc-login" {
				label = T("Входов", "Logins")
			}
			exec := len(w.agentIDs)
			if w.local {
				exec++
			}
			if exec < 1 {
				exec = 1
			}
			wprintln(fmt.Sprintf("    %s: %d × %d %s = %d %s",
				c(CBold, label), w.threads, exec, T("ПК(ов)", "PC(s)"), w.threads*exec, T("всего", "total")))
		}
		wprintln("")
		whot("да", "    [ ✔ "+T("Начать тест", "Start test")+" ]")
		whot("нет", "    [ "+T("Отмена", "Cancel")+" ]")
		whot("back", c(CGray, "  ← "+T("Назад (изменить ПК)", "Back (change PCs)")))
	}
}

// isBack — ввод «назад» (клавиатура; мышь возвращает id «back»).
func isBack(ans string) bool {
	a := strings.ToLower(strings.TrimSpace(ans))
	return a == "back" || a == "назад" || a == "н" || a == "b"
}

func (h *Hub) menuStart() {
	// ---- повтор прошлого теста ----
	h.mu.Lock()
	last := h.last
	h.mu.Unlock()
	if last != nil {
		if lm := stress.ByID(last.Method); lm != nil {
			if confirm(fmt.Sprintf(T("  Повторить прошлый тест: %s → %s?",
				"  Repeat last test: %s → %s?"), lm.NameL(), trunc(last.Target, 44))) {
				// та же проверка цели, что и в мастере: тихо не бежим второй раз
				// в мёртвую цель (причина «1000/1000 ошибок» чаще всего здесь)
				if res, err := checkTarget(lm, last.Target); err != nil {
					fmt.Println(c(CYellow, "  "+T("⚠ Цель не отвечает: ", "⚠ Target does not respond: ")+err.Error()))
					if !confirm("  " + T("Всё равно продолжить?", "Continue anyway?")) {
						h.setMsg(c(CGray, T("Запуск отменён.", "Test cancelled.")))
						return
					}
				} else {
					fmt.Println(c(CGray, "  ✓ "+res))
				}
				agents := h.onlineAgents()
				ids := make([]string, 0, len(agents))
				for _, na := range agents {
					ids = append(ids, na.ID)
				}
				// повторяем ровно тот же набор ПК, что и прошлый раз
				// (если локально не участвовал — не навязываем этот ПК)
				if !last.Local && len(ids) == 0 {
					h.setMsg(c(CYellow, T("Прошлый тест был только на других ПК, а сейчас они оффлайн.",
						"Last test ran on other PCs only, and they are offline now.")))
					return
				}
				h.launch(lm, last.Target, last.Params, ids, last.Local)
				return
			}
		}
	}

	w := &wiz{h: h, step: 1}
	h.mu.Lock()
	w.targets = append([]TargetEntry(nil), h.targets...)
	h.mu.Unlock()
	if len(w.targets) == 0 {
		w.manual = true
	}

	for {
		switch w.step {

		// ===== шаг 1: цель =====
		case 1:
			for w.target == "" {
				showScreen(w.draw)
				if w.manual {
					ans := readLine("  " + T("Цель (site.com / mc.server.net:25565): ",
						"Target (site.com / mc.server.net:25565): "))
					if isBack(ans) || ans == "0" {
						h.setMsg(c(CGray, T("Запуск отменён.", "Test cancelled.")))
						return
					}
					if strings.TrimSpace(ans) == "" {
						w.err = T("Пустая цель.", "Empty target.")
						continue
					}
					w.target = strings.TrimSpace(ans)
					w.err = ""
					continue
				}
				ans := readLine("  " + T("Выбор: ", "Choice: "))
				if ans == "0" {
					w.manual = true
					w.err = ""
					continue
				}
				i, err := strconv.Atoi(ans)
				if err != nil || i < 1 || i > len(w.targets) {
					w.err = T("Нет такого номера.", "No such number.")
					continue
				}
				w.target = w.targets[i-1].Raw
				w.err = ""
			}
			w.step = 2

		// ===== шаг 2: метод (+ «назад» к цели) =====
		case 2:
			w.checkOK, w.checkErr = "", ""
			back := false
			for w.m == nil {
				showScreen(w.draw)
				ans := readLine("  " + T("Номер метода (1-20) · «назад» — к цели: ",
					"Method number (1-20) · “back” — to target: "))
				if isBack(ans) {
					w.target = ""
					w.err = ""
					w.step = 1
					back = true
					break
				}
				i, err := strconv.Atoi(ans)
				if err != nil || i < 1 || i > len(stress.Methods) {
					w.err = T("Нет такого метода (1-20).", "No such method (1-20).")
					continue
				}
				m := stress.Methods[i-1]
				if methodLocked(m) {
					w.err = freeUpsell()
					continue
				}
				if _, err := stress.TargetForMethod(m, w.target); err != nil {
					w.err = T("Цель не подходит для этого метода: ", "Target does not fit this method: ") + err.Error()
					continue
				}
				w.m = m
				w.err = ""
			}
			if back {
				continue
			}
			// проверка цели: отвечает ли она вообще
			if res, err := checkTarget(w.m, w.target); err != nil {
				w.checkErr = err.Error()
				showScreen(w.draw)
				if !confirm("  " + T("Всё равно продолжить?", "Continue anyway?")) {
					h.setMsg(c(CGray, T("Запуск отменён.", "Test cancelled.")))
					return
				}
			} else {
				w.checkOK = res
			}
			// перерисовать: показать проверку и описание метода ДО параметров
			showScreen(w.draw)
			w.step = 3

		// ===== шаг 3: версия Minecraft + параметры =====
		case 3:
			// выбор версии протокола — под реальную версию сервера заходят «настоящие» игроки
			if w.needsVersion() {
				// accept принимает выбор; при несовпадении с пингом — отказ и повторный выбор
				accept := func(proto int, label string) {
					if proto > 0 {
						t, err := stress.TargetForMethod(w.m, w.target)
						if err == nil {
							if st, perr := stress.McPing(t.Host, t.Port, 8*time.Second); perr == nil &&
								st.VersionProto > 0 && st.VersionProto != proto {
								w.err = fmt.Sprintf(T("⚠ Сервер отвечает протоколом %d (%s), а выбран %d. Выберите «авто» или версию сервера.",
									"⚠ Server reports protocol %d (%s), but %d is selected. Choose “auto” or the server's version."),
									st.VersionProto, st.VersionName, proto)
								return
							}
						}
					}
					w.proto = proto
					w.versionLabel = label
					w.versionChosen = true
					w.err = ""
				}
				for !w.versionChosen {
					showScreen(w.draw)
					ans := strings.TrimSpace(readLine(T("  Версия (номер/авто/свой/«назад»): ",
						"  Version (number/auto/custom/“back”): ")))
					switch {
					case isBack(ans):
						w.step = 2
						w.m = nil
						w.checkOK, w.checkErr = "", ""
						w.err = ""
					case ans == "v:0" || ans == "" || strings.EqualFold(ans, "авто") || strings.EqualFold(ans, "auto"):
						accept(0, T("авто (ping)", "auto (ping)"))
					case strings.HasPrefix(ans, "v:custom") || strings.EqualFold(ans, "свой") ||
						strings.EqualFold(ans, "custom") || strings.EqualFold(ans, "в"):
						for !w.versionChosen {
							num := strings.TrimSpace(readLine(T("  Номер протокола (например, 765): ",
								"  Protocol number (e.g. 765): ")))
							n, err := strconv.Atoi(num)
							if err != nil || n < 1 || n > 9999 {
								w.err = T("Нужен номер протокола 1-9999.", "Protocol number must be 1-9999.")
								showScreen(w.draw)
								continue
							}
							accept(n, versionLabelFor(n))
						}
					case strings.HasPrefix(ans, "v:"):
						n, _ := strconv.Atoi(strings.TrimPrefix(ans, "v:"))
						accept(n, versionLabelFor(n))
					default:
						n, err := strconv.Atoi(ans)
						if err != nil || n < 1 || n > 9999 {
							w.err = T("Такой версии нет — введите номер протокола (1-9999).",
								"No such preset — enter a protocol number (1-9999).")
							continue
						}
						if n <= len(mcVersions) { // номер пункта списка
							accept(mcVersions[n-1].Proto, mcVersions[n-1].Label)
						} else { // сразу протокол
							accept(n, versionLabelFor(n))
						}
					}
				}
				if w.step != 3 {
					continue // вернулись к выбору метода
				}
				showScreen(w.draw) // описание метода после выбора версии
			}

			secDef := w.seconds
			if secDef <= 0 {
				secDef = w.m.Seconds
			}
			secDef = freeCapSilent(secDef, freeSecondsMax)
			w.seconds = askInt(T("  Длительность, сек", "  Duration, sec"), secDef)
			if w.seconds == 0 {
				w.seconds = secDef
			}
			w.seconds = freeCap(w.seconds, freeSecondsMax, T("секунд", "seconds"))
			thrDef := w.threads
			if !w.paramsDone || thrDef < 0 {
				thrDef = w.m.Threads
			}
			thrDef = freeCapSilent(thrDef, freeThreadsMax)
			switch w.m.ID {
			case "mc-join":
				w.threads = askInt(T("  Сколько ИГРОКОВ («аккаунтов») войдёт с этого ПК",
					"  How many PLAYERS (“accounts”) join from THIS PC"), thrDef)
			case "mc-login":
				w.threads = askInt(T("  Сколько попыток входа с этого ПК",
					"  How many login attempts from THIS PC"), thrDef)
			default:
				w.threads = askInt(T("  Потоков соединений на ПК (0 = авто)",
					"  Connections per PC (0 = auto)"), thrDef)
			}
			w.threads = freeCap(w.threads, freeThreadsMax, T("потоков", "threads"))
			switch {
			case w.m.RPS < 0:
				w.rps = -1
				fmt.Println(c(CGray, "  "+T("RPS не применяется для этого метода.",
					"RPS does not apply to this method.")))
			case w.paramsDone && w.rps >= 0:
				w.rps = askInt(T("  RPS на ПК (0 = без лимита)", "  RPS per PC (0 = unlimited)"), freeCapSilent(w.rps, freeRPSMax))
			default:
				w.rps = askInt(T("  RPS на ПК (0 = без лимита)", "  RPS per PC (0 = unlimited)"), freeCapSilent(w.m.RPS, freeRPSMax))
			}
			w.rps = freeCap(w.rps, freeRPSMax, "RPS")
			if isFree() && w.rps == 0 { // «без лимита» в FREE не бывает
				w.rps = freeRPSMax
				fmt.Println(freeNote("RPS без лимита"))
			}
			w.extra = map[string]string{}
			if w.proto > 0 {
				w.extra["proto"] = strconv.Itoa(w.proto) // выбранная версия
			}
			if w.m.ID == "mc-join" {
				holdDef := w.hold
				if holdDef <= 0 {
					holdDef = 60
				}
				w.hold = askInt(T("  Удержание сессии каждого «аккаунта», сек",
					"  Session hold per “account”, sec"), holdDef)
				w.extra["hold_s"] = strconv.Itoa(w.hold)
			}
			w.paramsDone = true
			w.step = 4

		// ===== шаг 4: куда (+ «назад» к параметрам) =====
		case 4:
			if isFree() {
				// FREE: без ПК-кластера — тест всегда только на этом ПК
				w.where = "2"
				w.local = true
				w.agentIDs = nil
				w.step = 5
				continue
			}
			w.agents = h.onlineAgents()
			w.where = ""
			w.agentIDs = nil
			w.local = false
			w.selecting = false

			choosing := true
			for choosing {
				showScreen(w.draw)
				ans := readLine("  " + T("Выбор: ", "Choice: "))
				if isBack(ans) {
					w.step = 3
					break
				}
				switch ans {
				case "1", "2", "3":
					w.where = ans
					w.err = ""
					choosing = false
				case "0":
					h.setMsg(c(CGray, T("Запуск отменён.", "Test cancelled.")))
					return
				default:
					w.err = T("Введите 1, 2, 3 или 0.", "Enter 1, 2, 3 or 0.")
				}
			}
			if w.step != 4 {
				continue // вернулись к параметрам
			}

			switch w.where {
			case "1":
				for _, na := range w.agents {
					w.agentIDs = append(w.agentIDs, na.ID)
				}
				w.local = true
			case "2":
				w.local = true
			case "3":
				if len(w.agents) == 0 {
					fmt.Println(c(CYellow, "  "+T("Нет подключённых ПК — только этот ПК.",
						"No connected PCs — this PC only.")))
					w.local = true
					break
				}
				w.selecting = true
				selBack := false
				for len(w.agentIDs) == 0 && !selBack {
					showScreen(w.draw)
					sel := readLine("  " + T("Номера через запятую («все» · «назад»): ",
						"Numbers, comma-separated (“all” · “back”): "))
					if isBack(sel) {
						selBack = true
						break
					}
					if strings.ToLower(sel) == "все" || strings.ToLower(sel) == "all" {
						for _, na := range w.agents {
							w.agentIDs = append(w.agentIDs, na.ID)
						}
					} else {
						for _, part := range strings.Split(sel, ",") {
							part = strings.TrimSpace(part)
							n, err := strconv.Atoi(part)
							if err != nil || n < 1 || n > len(w.agents) {
								continue
							}
							w.agentIDs = append(w.agentIDs, w.agents[n-1].ID)
						}
					}
					if len(w.agentIDs) == 0 {
						w.err = T("Не выбрано ни одного ПК.", "No PC selected.")
					}
				}
				if selBack {
					w.selecting = false
					w.where = ""
					w.err = ""
					continue // обратно к списку «куда направить»
				}
				w.err = ""
				w.selecting = false
				w.local = confirm("  " + T("Добавить и этот ПК?", "Add this PC too?"))
			}
			w.step = 5

		// ===== шаг 5: подтверждение (+ «назад» к выбору ПК) =====
		case 5:
			for {
				showScreen(w.draw)
				ans := readLine("  " + T("Начать тест? (да/Н) · «назад» — изменить: ",
					"Start test? (yes/N) · “back” — change: "))
				if ans == "да" || ans == "д" || ans == "y" || ans == "yes" {
					p := stress.Params{Threads: w.threads, RPS: w.rps, Seconds: w.seconds, Extra: w.extra}
					h.launchConfirmed(w.m, w.target, p, w.agentIDs, w.local)
					return
				}
				if isBack(ans) {
					w.step = 4
					break
				}
				h.setMsg(c(CGray, T("Запуск отменён.", "Test cancelled.")))
				return
			}
		}
	}
}

// launch — общая часть запуска: сводка, подтверждение, старт, мониторинг.
func (h *Hub) launch(m *stress.Method, targetRaw string, p stress.Params, agentIDs []string, local bool) {
	who := make([]string, 0, 2)
	if len(agentIDs) > 0 {
		who = append(who, fmt.Sprintf(T("%d ПК(ов)", "%d PC(s)"), len(agentIDs)))
	}
	if local {
		who = append(who, T("этот ПК", "this PC"))
	}
	whoStr := strings.Join(who, " + ")
	if whoStr == "" {
		whoStr = "—"
	}
	thrStr := T("авто", "auto")
	if p.Threads > 0 {
		thrStr = strconv.Itoa(p.Threads)
	}
	rpsStr := "—"
	switch {
	case p.RPS > 0:
		rpsStr = strconv.Itoa(p.RPS)
	case p.RPS == 0:
		rpsStr = T("без лимита", "unlimited")
	}
	fmt.Println()
	fmt.Println(c(CBold, "  "+T("Подтверждение:", "Confirm:")))
	fmt.Printf("    %s:  %s %s\n", T("Метод", "Method"), m.NameL(), c(CGray, stars(m.Power)))
	fmt.Printf("    %s:   %s\n", T("Цель", "Target"), targetRaw)
	fmt.Printf("    %s:  %d %s | %s %s | RPS %s\n", T("Режим", "Mode"), p.Seconds,
		T("сек", "sec"), T("потоков", "workers"), thrStr, rpsStr)
	fmt.Printf("    %s:     %s\n", T("ПК", "PCs"), whoStr)
	if !confirm("  " + T("Начать тест?", "Start test?")) {
		fmt.Println(c(CRed, "  "+T("Отмена.", "Cancelled.")))
		return
	}
	h.launchConfirmed(m, targetRaw, p, agentIDs, local)
}

// launchConfirmed — старт без повторного подтверждения (мастер уже спросил).
func (h *Hub) launchConfirmed(m *stress.Method, targetRaw string, p stress.Params, agentIDs []string, local bool) {
	if err := h.startTest(m, targetRaw, p, agentIDs, local); err != nil {
		fmt.Println(c(CRed, "  "+T("Ошибка запуска: ", "Start error: ")+err.Error()))
		return
	}
	fmt.Println(c(CGreen, "  ✓ "+T("Тест запущен.", "Test started.")))
	if confirm("  " + T("Открыть мониторинг?", "Open monitor?")) {
		h.menuMonitor()
	}
}

func paramStr(v int) string {
	if v < 0 {
		return c(CGray, "—")
	}
	return strconv.Itoa(v)
}

// ---------- [4] остановка ----------

func (h *Hub) menuStop() {
	if ok, path := h.stopTest(); ok {
		msg := T("✓ Тест остановлен на всех ПК.", "✓ Test stopped on all PCs.")
		if path != "" {
			msg += " " + T("Отчёт: ", "Report: ") + path
		}
		h.setMsg(c(CGreen, msg))
	} else {
		h.setMsg(c(CGray, T("Активного теста нет.", "No active test.")))
	}
}

// ---------- [5] мониторинг ----------

func (h *Hub) menuMonitor() {
	h.mu.Lock()
	run := h.test
	h.mu.Unlock()
	if run == nil {
		fmt.Println(c(CGray, "  "+T("Активного теста нет.", "No active test.")))
		return
	}

	monitoring.Store(true)
	defer monitoring.Store(false)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)

	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	var hist []int64 // прирост запросов в секунду — для графика
	prevTotal := int64(0)

	for {
		select {
		case <-sig:
			fmt.Println()
			fmt.Println(c(CGray, "  "+T("Выход из мониторинга (тест продолжается).",
				"Left the monitor (the test continues).")))
			return
		case <-tick.C:
			snap := h.snapshot()
			delta := snap.TotalReq - prevTotal
			prevTotal = snap.TotalReq
			hist = append(hist, delta)
			if len(hist) > 48 {
				hist = hist[1:]
			}
			if snap.Done && h.test != nil {
				// тест завершён — показываем финал
				h.renderMonitor(run, snap, true, hist)
				beep() // «тынь» — тест закончился
				if path := run.ensureReport(h, snap, T("завершён", "finished")); path != "" {
					fmt.Println(c(CGray, "  "+T("Отчёт: ", "Report: ")+path))
				}
				fmt.Println(c(CGreen, "  ✓ "+T("Тест завершён. Нажмите Enter...", "Test finished. Press Enter...")))
				readLine("")
				h.mu.Lock()
				if h.test == run {
					h.test = nil
				}
				h.mu.Unlock()
				return
			}
			if h.test == nil {
				fmt.Println(c(CGray, "  "+T("Тест остановлен.", "Test stopped.")))
				return
			}
			h.renderMonitor(run, snap, false, hist)
		}
	}
}

// sparkline — столбиковый график из приростов (▁▂▃▄▅▆▇█).
func sparkline(vals []int64) string {
	bars := []rune("▁▂▃▄▅▆▇█")
	max := int64(1)
	for _, v := range vals {
		if v > max {
			max = v
		}
	}
	var b strings.Builder
	for _, v := range vals {
		idx := int(float64(v) / float64(max) * float64(len(bars)-1))
		if idx < 0 {
			idx = 0
		}
		b.WriteRune(bars[idx])
	}
	return b.String()
}

func monitorRowName(r testRow) string {
	if r.Name == "ЛОКАЛ" {
		return T("ЛОКАЛ", "LOCAL")
	}
	if r.Host != "" {
		return r.Name + " " + trunc(r.Host, 8)
	}
	return r.Name
}

func (h *Hub) renderMonitor(run *TestRun, snap testSnapshot, done bool, hist []int64) {
	clearScreen()
	fmt.Println(c(CBlue, " ══════════════════════════════════════════════════════════"))
	protoInfo := ""
	if run.Method.Cat == "MC" && (run.Method.ID == "mc-join" || run.Method.ID == "mc-login") {
		p := T("авто", "auto")
		if v := run.Params.Extra["proto"]; v != "" {
			p = v
		}
		protoInfo = "  |  " + T("Протокол:", "Protocol:") + " " + p
	}
	fmt.Printf(" %s  |  %s %s%s\n",
		c(CBold, run.Method.NameL()), T("Цель:", "Target:"), run.TargetRaw, protoInfo)
	fmt.Printf(" "+T("Прошло: %s / %d %s  |  Ctrl+C — выйти (тест продолжится)",
		"Elapsed: %s / %d %s  |  Ctrl+C — exit (test continues)")+"\n",
		fmtDur(snap.Elapsed), run.Params.Seconds, T("сек", "sec"))
	fmt.Println(c(CBlue, " ══════════════════════════════════════════════════════════"))
	fmt.Printf(" %s %s %s %s %s %s\n",
		pad(T("ПК", "PC"), 16), pad(T("ЗАПРОСЫ", "REQUESTS"), 12), pad(T("ОШИБКИ", "ERRORS"), 10),
		pad(T("СОЕД.", "CONNS"), 9), pad(T("ВРЕМЯ", "TIME"), 8), T("СОСТОЯНИЕ", "STATE"))
	for _, r := range snap.Rows {
		state := c(CYellow, T("идёт", "running"))
		switch {
		case r.NoLink:
			state = c(CRed, T("нет связи", "offline"))
		case r.Job.Done:
			state = c(CGreen, T("готово", "done"))
		}
		fmt.Printf(" %s %s %s %s %s %s\n",
			pad(monitorRowName(r), 16),
			pad(fmtN(r.Job.Requests), 12),
			pad(fmtN(r.Job.Errors), 10),
			pad(fmtN(r.Job.Active), 9),
			pad(fmtDur(time.Duration(r.Job.Elapsed*float64(time.Second))), 8),
			state)
	}
	// подсказки: причины отказов / статус сессий — видно вживую
	noteShown := false
	hintHeader := func() {
		if !noteShown {
			fmt.Println(c(CGray, " "+T("Подсказки:", "Hints:")))
			noteShown = true
		}
	}
	for _, r := range snap.Rows {
		if r.Job.Note != "" {
			hintHeader()
			fmt.Printf("   %s: %s\n", monitorRowName(r), c(CYellow, r.Job.Note))
		}
	}
	// классифицированные причины ошибок: почему идут 1000/1000?
	for _, r := range snap.Rows {
		if r.Job.Errors > 0 && r.Job.LastErr != "" {
			hintHeader()
			fmt.Printf("   %s: %s %s — %s\n", monitorRowName(r),
				T("ошибки:", "errors:"), fmtN(r.Job.Errors), c(CRed, r.Job.LastErr))
		}
	}
	hr()
	fmt.Printf(" %s %s %s | %s %s | %s %s\n",
		c(CBold, T("ИТОГО:", "TOTAL:")),
		c(CGreen, fmtN(snap.TotalReq)), T("запросов", "req"),
		c(CRed, fmtN(snap.TotalErr)), T("ошибок", "errors"),
		c(CYellow, fmtN(snap.TotalConn)), T("соединений", "conns"))
	if len(hist) > 1 {
		last := hist[len(hist)-1]
		fmt.Printf(" %s %s %s %s\n", c(CBold, T("Скорость:", "Speed:")), c(CCyan, sparkline(hist)),
			c(CBold, fmtN(last)), T("зап/с", "req/s"))
	}
	if snap.Done {
		fmt.Println(c(CGreen, " "+T("Статус: тест завершён", "Status: test finished")))
	} else {
		fmt.Println(c(CGray, " "+T("Статус: нагрузка идёт…", "Status: loading…")))
	}
}

// ---------- [6] создание agent.exe ----------

func (h *Hub) menuGenerate() {
	fmt.Println()
	fmt.Println(c(CBold, " ══ "+T("Создание agent.exe", "Create agent.exe")+" ══"))
	if isFree() {
		fmt.Println(c(CGray, "  "+freeUpsell()))
	}
	defaultAddr := h.lanIP() + ":" + strconv.Itoa(h.port)
	addr := askDefault("  "+T("Адрес хаба для агента", "Hub address for the agent"), defaultAddr)
	if strings.TrimSpace(addr) == "" {
		addr = defaultAddr
	}
	// быстрая проверка формата
	if !strings.Contains(addr, ":") {
		fmt.Println(c(CRed, "  "+T("Нужен формат ip:port. Отмена.", "ip:port format required. Cancelled.")))
		return
	}

	name := askDefault("  "+T("Имя файла", "File name"), "StressForge-Agent.exe")
	if !strings.HasSuffix(strings.ToLower(name), ".exe") {
		name += ".exe"
	}
	dir := desktopDir()
	out := uniquePath(dir, name)

	if err := generateAgent(addr, out); err != nil {
		fmt.Println(c(CRed, "  "+T("Ошибка: ", "Error: ")+err.Error()))
		return
	}
	size := int64(len(agentTemplate))
	if fi, err := os.Stat(out); err == nil {
		size = fi.Size()
	}
	fmt.Println(c(CGreen, fmt.Sprintf("  ✓ "+T("Создан: %s (%s)", "Created: %s (%s)"), out, fmtSize(size))))
	fmt.Println()
	fmt.Println(c(CGray, "  "+T("Как подключить ПК:", "How to connect a PC:")))
	fmt.Println(c(CGray, "   1. "+T("Скопируйте файл на другой ПК (USB, мессенджер, сеть).",
		"Copy the file to another PC (USB, messenger, network).")))
	fmt.Println(c(CGray, "   2. "+T("Запустите его — ПК появится в списке [1] как 1ПК, 2ПК…",
		"Run it — the PC appears in list [1] as 1PC, 2PC…")))
	fmt.Println(c(CGray, "   3. "+T("ПК привязан к этому хабу, пока вы не нажмёте «удалить ПК».",
		"The PC stays bound to this hub until you press “Remove PC”.")))
	fmt.Println(c(CGray, "   4. "+T("Если ПК не подключается — разрешите входящие (пункт [8]).",
		"If the PC cannot connect — allow inbound traffic (item [8]).")))
	pauseEnter("  " + T("Enter — вернуться в меню... ", "Enter — back to menu... "))
}

func desktopDir() string {
	if d, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(d, "Desktop")
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return exeDir()
}

// ---------- [7] методы ----------

// menuMethods — список методов (клик = открыть описание); ввод номера — то же.
func (h *Hub) menuMethods() {
	for {
		showScreen(printMethodList)
		ans := readLine("  " + T("Номер метода / «назад» (Enter — назад): ",
			"Method number / “back” (Enter = back): "))
		if ans == "" || ans == "back" || ans == "назад" {
			return
		}
		n, _ := strconv.Atoi(ans)
		m := stress.ByNum(n)
		if m == nil {
			fmt.Println(c(CRed, "  "+T("Нет такого номера (1-20).", "No such number (1-20).")))
			continue
		}
		showScreen(func() { printMethodDetail(m) })
		readLine("  " + T("Enter / клик «Назад» — вернуться к списку... ",
			"Enter / click “Back” — return to the list... "))
	}
}

func printMethodList() {
	wprintln("")
	wprintln(c(CBold, " ══ "+T("Методы стресс-теста (20, от слабых к сильным)",
		"Stress-test methods (20, weakest to strongest)")+" ══"))
	lastCat := ""
	for i, m := range stress.Methods {
		if m.Cat != lastCat {
			lastCat = m.Cat
			title := map[string]string{
				"WEB": T("WEB — сайты и интернет", "WEB — websites & internet"),
				"NET": T("TCP/UDP — любые серверы", "TCP/UDP — any servers"),
				"MC":  T("Minecraft DoS/DDoS — игровые серверы", "Minecraft DoS/DDoS — game servers"),
			}[m.Cat]
			wprintln("")
			wprintln(c(CBold, "  "+title))
		}
		name := m.NameL()
		if methodLocked(m) {
			name = trunc(name, 32) + " 🔒"
		}
		whot(strconv.Itoa(i+1), fmt.Sprintf("  %s %s %s  %s",
			c(CBold, pad(strconv.Itoa(i+1)+".", 4)), pad(name, 36),
			c(CYellow, stars(m.Power)), c(CGray, trunc(m.DescL(), 40))))
	}
	if hasLockedMethods() {
		wprintln(c(CGray, "  🔒 "+T("Методы силы 4-5★ — только в полной версии: @uf0rs",
			"4-5★ power methods — full version only: @uf0rs")))
	}
	wprintln("")
	wprintln(c(CGray, "  "+T("Клик или номер — как метод устроен и что он проверяет.",
		"Click or number — how the method works and what it checks.")))
	whot("back", c(CGray, "  ← "+T("Назад", "Back")))
}

func printMethodDetail(m *stress.Method) {
	wprintln("")
	wprintln(c(CBlue, " ══════════════════════════════════════════════════════════"))
	wprintln(fmt.Sprintf("  ► [%d] %s %s · %s", m.Num(), c(CBold, m.NameL()), c(CYellow, stars(m.Power)), catTitle(m.Cat)))
	wprintln(c(CBlue, " ══════════════════════════════════════════════════════════"))
	for j, ln := range wrapWords(m.DescL(), 70, "    ") {
		if j == 0 {
			wprintln(c(CGray, "    "+ln))
		} else {
			wprintln(c(CGray, ln))
		}
	}
	wprintln("")
	printHow(m.HowL())
	rpsStr := T("RPS не применяется", "RPS not applied")
	switch {
	case m.RPS > 0:
		rpsStr = fmt.Sprintf("%d RPS", m.RPS)
	case m.RPS == 0:
		rpsStr = T("без лимита RPS", "unlimited RPS")
	}
	wprintln("")
	wprintln(fmt.Sprintf("  %s %d %s · %d %s · %s", c(CBold, T("По умолчанию:", "Default:")),
		m.Threads, T("потоков", "workers"), m.Seconds, T("с", "sec"), rpsStr))
	whot("back", c(CGray, "  ← "+T("Назад к списку", "Back to list")))
}

// catTitle — название класса метода для интерфейса.
func catTitle(cat string) string {
	switch cat {
	case "MC":
		return "Minecraft DoS/DDoS"
	case "NET":
		return "TCP/UDP"
	default:
		return cat
	}
}

// printHow печатает подробное описание метода: абзацы с цветными метками.
func printHow(how string) {
	for _, para := range strings.Split(how, "\n") {
		label := ""
		text := para
		if i := strings.Index(para, ":"); i > 0 && i < 24 {
			label = para[:i+1]
			text = strings.TrimSpace(para[i+1:])
		}
		if label != "" {
			wprintln("    " + c(CCyan, label))
		}
		for j, ln := range wrapWords(text, 70, "      ") {
			if j == 0 {
				wprintln(c(CGray, "    "+ln))
			} else {
				wprintln(c(CGray, ln))
			}
		}
	}
}

// wrapWords переносит текст по ширине w; строки после первой получают префикс cont.
func wrapWords(s string, w int, cont string) []string {
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for _, wd := range words {
		switch {
		case cur == "":
			cur = wd
		case len([]rune(cur))+1+len([]rune(wd)) > w:
			lines = append(lines, cur)
			cur = wd
		default:
			cur += " " + wd
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	for i := 1; i < len(lines); i++ {
		lines[i] = cont + lines[i]
	}
	return lines
}

func wrapDesc(s string, w int) string {
	return strings.Join(wrapWords(s, w, "    "), "\n")
}

// ---------- [9] об авторе ----------

func printAbout() {
	wprintln("")
	wprintln(c(CBlue, " ══════════════════════════════════════════════════════════"))
	wprintln(c(CBold, "  TSUNAMI V"+version+" BETA — "+T("софт для стресс-тестирования систем:",
		"stress testing platform:")))
	wprintln("   " + T("сайтов, интернета, Minecraft-серверов и любых TCP/UDP-серверов.",
		"websites, internet, Minecraft servers and any TCP/UDP servers."))
	wprintln("")
	wprintln("  " + c(CBold, T("Создатель софта: ", "Author:          ")) + c(CGreen, "@uf0rs"))
	wprintln("  " + c(CBold, T("Telegram канал:  ", "Telegram:        ")) + c(CGreen, "@HSIIHprime"))
	wprintln("  " + c(CBold, T("Сайт:            ", "Website:         ")) + c(CCyan, "https://uf0rs.studio/"))
	wprintln("  " + c(CBold, "GitHub:          ") + c(CCyan, "https://github.com/uf0rs"))
	wprintln("  " + c(CBold, T("Язык:            ", "Language:        ")) + c(CGreen, strings.ToUpper(i18n.Cur())+T("  (смена в [8])", "  (change in [8])")))
	if isFree() {
		wprintln("  " + c(CYellow, freeBanner()))
		wprintln("  " + c(CGray, freeUpsell()))
	}
	wprintln("")
	wprintln(c(CGray, "  "+T("Используйте только для тестирования собственных систем",
		"Use only for testing your own systems")))
	wprintln(c(CGray, "  "+T("или с явного разрешения владельца.", "or with the owner's explicit permission.")))
	wprintln(c(CBlue, " ══════════════════════════════════════════════════════════"))
	whot("back", c(CGray, "  ← "+T("Назад", "Back")))
}

// ---------- утилиты ----------

func fmtN(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(ch)
	}
	return b.String()
}

func fmtDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func roundDur(d time.Duration) string {
	d = d.Round(time.Second)
	if d >= time.Minute {
		return fmt.Sprintf(T("%d мин", "%d min"), int(d.Minutes()))
	}
	return fmt.Sprintf(T("%d с", "%d s"), int(d.Seconds()))
}

func fmtSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf(T("%.1f МБ", "%.1f MB"), float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf(T("%.1f КБ", "%.1f KB"), float64(n)/(1<<10))
	default:
		return fmt.Sprintf(T("%d Б", "%d B"), n)
	}
}

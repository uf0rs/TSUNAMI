package main

import (
	"fmt"
	"os/exec"
	"strings"

	"stressforge/internal/i18n"
	"stressforge/internal/stress"
)

// edition задаётся при сборке: -X main.edition=free.
// По умолчанию "pro" — полная версия (dist\hub.exe).
var edition = "pro"

// Лимиты бесплатной версии.
const (
	freeThreadsMax = 100 // максимум потоков на ПК
	freeSecondsMax = 60  // максимум длительности теста, сек
	freeRPSMax     = 500 // максимум RPS на ПК
	freePowerMax   = 3   // доступны методы силы ≤ 3 звёзд
	freeChannel    = "https://t.me/uf0rs"
)

// isFree — собрана ли бесплатная (урезанная) версия.
func isFree() bool { return edition == "free" }

// methodLocked — метод из полной версии (в FREE недоступен).
func methodLocked(m *stress.Method) bool {
	return isFree() && m.Power > freePowerMax
}

// freeUpsell — строка «где взять полную версию».
func freeUpsell() string {
	return i18n.T("🔒 Только в полной версии (20 методов · 1000 потоков · ПК-кластер) — канал @uf0rs",
		"🔒 Full version only (20 methods · 1000 threads · PC cluster) — channel @uf0rs")
}

// freeNote — подсказка о лимите в консоли.
func freeNote(what string) string {
	msg := fmt.Sprintf("  🔒 FREE: %s — ", what) +
		i18n.T("в полной версии (@uf0rs)", "in the full version (@uf0rs)")
	return c(CGray, msg)
}

// freeClamp — жёсткие лимиты FREE: применяются в startTest, в обход мастера не пройдут.
// Возвращает (параметры, что было ограничено).
func freeClamp(m *stress.Method, p stress.Params) (stress.Params, []string) {
	if !isFree() {
		return p, nil
	}
	var capped []string
	if p.Threads <= 0 {
		p.Threads = m.Threads
	}
	if p.Threads > freeThreadsMax {
		p.Threads = freeThreadsMax
		capped = append(capped, fmt.Sprintf("потоки ≤ %d", freeThreadsMax))
	}
	if p.Seconds <= 0 {
		p.Seconds = m.Seconds
	}
	if p.Seconds > freeSecondsMax {
		p.Seconds = freeSecondsMax
		capped = append(capped, fmt.Sprintf("%s ≤ %d", i18n.T("секунды", "seconds"), freeSecondsMax))
	}
	if p.RPS > freeRPSMax {
		p.RPS = freeRPSMax
		capped = append(capped, fmt.Sprintf("RPS ≤ %d", freeRPSMax))
	}
	if p.RPS == 0 { // «без лимита» в FREE не бывает
		p.RPS = freeRPSMax
		capped = append(capped, fmt.Sprintf("RPS ≤ %d (без лимита)", freeRPSMax))
	}
	return p, capped
}

// freeCap — ограничить введённое значение лимитом FREE (с пояснением).
func freeCap(v, max int, what string) int {
	if isFree() && v > max {
		fmt.Println(freeNote(fmt.Sprintf("%s ≤ %d", what, max)))
		return max
	}
	return v
}

// freeCapSilent — то же без вывода (для значений по умолчанию).
func freeCapSilent(v, max int) int {
	if isFree() && v > max {
		return max
	}
	return v
}

// freeBanner — строка FREE в шапке главного меню (только для бесплатной версии).
func freeBanner() string {
	return i18n.T(
		"FREE: методы ≤ 3★ · потоки ≤ 100 · ≤ 60 сек · только этот ПК · полная: @uf0rs",
		"FREE: methods ≤ 3★ · threads ≤ 100 · ≤ 60 sec · this PC only · full: @uf0rs")
}

// openChannel — открыть Telegram-канал автора в браузере.
// В бесплатной версии вызывается при каждом запуске.
func openChannel() {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", freeChannel).Start() //nolint:errcheck
}

// openChannelIfFree — каждый запуск FREE показывает канал автора.
func openChannelIfFree() {
	if isFree() {
		openChannel()
	}
}

// lockedMark — пометка 🔒 для списков методов.
func lockedMark(m *stress.Method) string {
	if methodLocked(m) {
		return " 🔒"
	}
	return ""
}

// gridMethodName — имя метода для сетки мастера (с учётом лимита FREE).
func gridMethodName(m *stress.Method) string {
	name := trunc(m.NameL(), 34)
	if methodLocked(m) {
		name = "🔒 " + trunc(m.NameL(), 31)
	}
	return name
}

// hasLockedMethods — есть ли в списке закрытые методы (для строки апсейла).
func hasLockedMethods() bool {
	if !isFree() {
		return false
	}
	for _, m := range stress.Methods {
		if m.Power > freePowerMax {
			return true
		}
	}
	return false
}

// joinNotes — «и»-список заметок о лимитах.
func joinNotes(notes []string) string {
	return strings.Join(notes, ", ")
}

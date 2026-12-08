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

// Лимиты бесплатной версии: методы все, но мощность урезана.
const (
	freeThreadsMax = 100 // максимум потоков на ПК
	freePlayersMax = 100 // максимум «игроков» Minecraft (mc-join) с этого ПК
	freeSecondsMax = 60  // максимум длительности теста, сек
	freeRPSMax     = 500 // максимум RPS на ПК
	freeChannel    = "https://t.me/uf0rs"
)

// isFree — собрана ли бесплатная (урезанная) версия.
func isFree() bool { return edition == "free" }

// freeUpsell — строка «что даёт полная версия».
func freeUpsell() string {
	return i18n.T("🔒 Полная версия: без лимитов, 1000 потоков и ПК-кластер — канал @uf0rs",
		"🔒 Full version: no limits, 1000 threads and PC cluster — channel @uf0rs")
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
	maxThreads := freeThreadsMax
	if m.ID == "mc-join" { // «игроки» — отдельный потолок, строго ≤100
		maxThreads = freePlayersMax
	}
	if p.Threads > maxThreads {
		p.Threads = maxThreads
		capped = append(capped, fmt.Sprintf("%s ≤ %d",
			i18n.T("потоков/игроков", "threads/players"), maxThreads))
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
		"FREE: все методы · потоки ≤ 100 · ≤ 60 сек · майнкрафт ≤ 100 игроков · только этот ПК · полная: @uf0rs",
		"FREE: all methods · threads ≤ 100 · ≤ 60 sec · Minecraft ≤ 100 players · this PC only · full: @uf0rs")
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

// joinNotes — «и»-список заметок о лимитах.
func joinNotes(notes []string) string {
	return strings.Join(notes, ", ")
}

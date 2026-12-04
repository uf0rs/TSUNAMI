package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"stressforge/internal/i18n"
)

// T — перевод строк: T("русский", "english"). Язык выбирается в i18n.
var T = i18n.T

// ---------- ввод (переходник на TUI-слой: клавиатура + мышь) ----------

var (
	stdinEOF bool
	useColor bool
)

// readLine читает строку: печатается с клавиатуры, но по клику на
// интерактивную строку экрана возвращает её id (как будто ввели с клавиатуры).
// При закрытии входа (пайп/файл кончился) — корректный выход, а не зависание.
func readLine(prompt string) string {
	s := strings.TrimSpace(waitInput(prompt))
	if stdinEOF && s == "" {
		tuiClose()
		fmt.Println("\n " + T("Вход закрыт — выход.", "Input closed — exiting."))
		os.Exit(0)
	}
	return s
}

// pauseEnter — пауза «чтобы прочитать сообщение»: гасит устаревшие
// кликабельные строки предыдущего экрана, чтобы по ним не кликали.
func pauseEnter(prompt string) {
	hots = nil
	readLine(prompt)
}

// askDefault — ввод со значением по умолчанию (Enter = default).
func askDefault(prompt, def string) string {
	s := readLine(fmt.Sprintf("%s [%s]: ", prompt, def))
	if s == "" {
		return def
	}
	return s
}

// askInt — ввод числа со значением по умолчанию.
func askInt(prompt string, def int) int {
	s := readLine(fmt.Sprintf("%s [%d]: ", prompt, def))
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		fmt.Printf("  %s%s%d%s\n", CYellow, T("Некорректное число, беру ", "Invalid number, using "), def, CReset)
		return def
	}
	return n
}

// exitIfEOF завершает программу при закрытии stdin (пайп) — с восстановлением консоли.
func exitIfEOF() {
	if stdinEOF {
		tuiClose()
		fmt.Println("\n " + T("Вход закрыт — выход.", "Input closed — exiting."))
		os.Exit(0)
	}
}

// ---------- цвета ----------

const (
	CReset  = "\x1b[0m"
	CBold   = "\x1b[1m"
	CGreen  = "\x1b[32m"
	CRed    = "\x1b[31m"
	CYellow = "\x1b[33m"
	CCyan   = "\x1b[36m"
	CBlue   = "\x1b[34m"
	CGray   = "\x1b[90m"
	CPurple = "\x1b[35m"
)

func c(color, s string) string {
	if !useColor {
		return s
	}
	return color + s + CReset
}

// ---------- текст ----------

func pad(s string, w int) string {
	r := []rune(s)
	if len(r) >= w {
		return s
	}
	return s + strings.Repeat(" ", w-len(r))
}

func trunc(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w <= 1 {
		return string(r[:w])
	}
	return string(r[:w-1]) + "…"
}

func stars(n int) string {
	if n < 1 {
		n = 1
	}
	if n > 5 {
		n = 5
	}
	return strings.Repeat("★", n) + strings.Repeat("☆", 5-n)
}

func clearScreen() {
	if useColor {
		fmt.Print("\x1b[2J\x1b[H")
	} else {
		fmt.Println(strings.Repeat("─", 64))
	}
}

func hr() {
	fmt.Println(c(CGray, " ─────────────────────────────────────────────────────────────"))
}

//go:build windows

package i18n

import "syscall"

// Detect определяет язык интерфейса Windows (русский — по умолчанию).
// Используется язык ПОЛЬЗОВАТЕЛЯ (предпочтение в настройках), как в .NET.
func Detect() string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("GetUserDefaultUILanguage")
	r, _, _ := proc.Call()
	lang := uint16(r & 0xFFFF)
	//0x0419 = русский, английские варианты0x0409/0x0809/0x0C09…
	if lang == 0x0419 {
		return "ru"
	}
	if lang&0x3FF == 0x09 { // любой английский
		return "en"
	}
	return "ru"
}

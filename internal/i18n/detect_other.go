//go:build !windows

package i18n

import "os"

// Detect — по переменной окружения LANG.
func Detect() string {
	l := os.Getenv("LANG")
	if len(l) >= 2 && (l[:2] == "en" || l[:2] == "EN") {
		return "en"
	}
	return "ru"
}

// i18n — интернационализация StressForge/TSUNAMI.
// Использование: i18n.T("русский", "english") — выбирает строку по языку.
package i18n

import (
	"os"
	"path/filepath"
	"strings"
)

// Cur — текущий язык: "ru" или "en".
var Cur = "ru"

// T возвращает строку на текущем языке.
func T(ru, en string) string {
	if Cur == "en" {
		return en
	}
	return ru
}

// IsEN — текущий язык английский?
func IsEN() bool { return Cur == "en" }

// Set устанавливает язык ("ru"/"en").
func Set(lang string) {
	if lang == "ru" || lang == "en" {
		Cur = lang
	}
}

func langFile() string {
	dir := filepath.Join(os.Getenv("APPDATA"), "StressForge")
	return filepath.Join(dir, "lang")
}

// exeDirLang — каталог запущенного exe (для переносных RU/EN-сборок:
// файл `lang` рядом с программой задаёт язык без настройки).
var exeDirLang string

// SetExeDir запоминает каталог запуска (вызывается из main).
func SetExeDir(dir string) { exeDirLang = dir }

// readLang — выбор языка: %APPDATA% (пользовательский выбор) важнее,
// чем файл рядом с exe (сборка дистрибутива).
func readLang() (string, bool) {
	if b, err := os.ReadFile(langFile()); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s, true
		}
	}
	if exeDirLang != "" {
		if b, err := os.ReadFile(filepath.Join(exeDirLang, "lang")); err == nil {
			if s := strings.TrimSpace(string(b)); s != "" {
				return s, true
			}
		}
	}
	return "", false
}

// Load читает сохранённый язык (если нет — автоопределение).
func Load() {
	if s, ok := readLang(); ok {
		Set(s)
		return
	}
	Set(Detect())
}

// Save сохраняет выбор языка.
func Save(lang string) {
	Set(lang)
	dir := filepath.Join(os.Getenv("APPDATA"), "StressForge")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(langFile(), []byte(lang), 0o644)
}

// Saved — был ли язык уже выбран (существует файл выбора).
func Saved() bool {
	_, ok := readLang()
	return ok
}

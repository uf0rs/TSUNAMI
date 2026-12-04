// i18n — интернационализация StressForge/TSUNAMI.
// Использование: i18n.T("русский", "english") — выбирает строку по языку.
package i18n

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// cur хранит текущий язык; защищён мьютексом — T() вызывается
// из фоновых горутин теста параллельно со сменой языка в настройках.
var (
	curMu sync.RWMutex
	cur   = "ru"
)

// Cur — текущий язык: "ru" или "en".
func Cur() string {
	curMu.RLock()
	defer curMu.RUnlock()
	return cur
}

// T возвращает строку на текущем языке.
func T(ru, en string) string {
	if Cur() == "en" {
		return en
	}
	return ru
}

// IsEN — текущий язык английский?
func IsEN() bool { return Cur() == "en" }

// Set устанавливает язык ("ru"/"en"); прочие значения игнорируются.
func Set(lang string) {
	if lang != "ru" && lang != "en" {
		return
	}
	curMu.Lock()
	cur = lang
	curMu.Unlock()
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

// validLang — корректное значение языка.
func validLang(s string) bool { return s == "ru" || s == "en" }

// readLang — выбор языка: %APPDATA% (пользовательский выбор) важнее,
// чем файл рядом с exe (сборка дистрибутива). Мусор в файле = не выбрано.
func readLang() (string, bool) {
	if b, err := os.ReadFile(langFile()); err == nil {
		if s := strings.TrimSpace(string(b)); validLang(s) {
			return s, true
		}
	}
	if exeDirLang != "" {
		if b, err := os.ReadFile(filepath.Join(exeDirLang, "lang")); err == nil {
			if s := strings.TrimSpace(string(b)); validLang(s) {
				return s, true
			}
		}
	}
	return "", false
}

// Load читает сохранённый язык (если нет или он битый — автоопределение).
func Load() {
	if s, ok := readLang(); ok {
		Set(s)
		return
	}
	Set(Detect())
}

// Save сохраняет выбор языка; некорректные значения не пишутся.
func Save(lang string) {
	if !validLang(lang) {
		return
	}
	Set(lang)
	dir := filepath.Join(os.Getenv("APPDATA"), "StressForge")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(langFile(), []byte(lang), 0o644)
}

// Saved — был ли язык уже выбран (существует корректный файл выбора).
func Saved() bool {
	_, ok := readLang()
	return ok
}

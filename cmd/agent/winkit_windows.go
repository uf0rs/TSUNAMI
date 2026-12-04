//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// ---------- звук и окно согласия (user32) ----------

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")
	procMessageBeep = user32.NewProc("MessageBeep")
)

// beep — короткий звук «тынь» при старте (единственная обратная связь).
func beep() {
	procMessageBeep.Call(0) // MB_OK
}

// confirmInstall — одно окно при ПЕРВОМ запуске с рабочего стола:
// ставить на этот ПК или выйти. Дальше установка никогда не спрашивает.
func confirmInstall() bool {
	txt, _ := syscall.UTF16PtrFromString(
		"StressForge Agent — установка на этот ПК\n\n" +
			"• копия: %APPDATA%\\StressForge\\agent\n" +
			"• автозагрузка при входе в Windows\n" +
			"• без окон: при старте только звук\n\n" +
			"Да — установить и запустить\n" +
			"Нет — выйти без установки")
	cap, _ := syscall.UTF16PtrFromString("StressForge — установка")
	r, _, _ := procMessageBoxW.Call(0,
		uintptr(unsafe.Pointer(txt)),
		uintptr(unsafe.Pointer(cap)),
		0x24) // MB_YESNO | MB_ICONQUESTION
	return r == 6 // IDYES
}

// ---------- установка ----------

func installDir() string {
	return filepath.Join(os.Getenv("APPDATA"), "StressForge", "agent")
}

func installedExe() string {
	return filepath.Join(installDir(), "sf-agent.exe")
}

// isInstalledPath — запущены ли из установленной копии.
func isInstalledPath(exe string) bool {
	e, err := filepath.Abs(exe)
	if err != nil {
		return false
	}
	d, err := filepath.Abs(installDir())
	if err != nil {
		return false
	}
	return filepath.Dir(e) == d
}

// installAndHandoff — копирует себя в %APPDATA%, добавляет в автозагрузку
// (HKCU Run, без администратора), запускает копию и выходит.
// Копия удалит исходный файл (например, с рабочего стола).
func installAndHandoff(orig string) error {
	dir := installDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := installedExe()
	if !samePath(orig, dst) {
		data, err := os.ReadFile(orig)
		if err != nil {
			return fmt.Errorf("читаю оригинал: %w", err)
		}
		if err := os.WriteFile(dst, data, 0o755); err != nil {
			// файл заблокирован запущенной копией — она уже работает, используем её
			// (32 = ERROR_SHARING_VIOLATION: в syscall поимённой константы нет)
			if pe, ok := err.(*os.PathError); ok && pe.Err == syscall.Errno(32) {
				alogS(T("установленная копия уже есть — используем её",
					"installed copy already exists — reusing it"))
				return nil
			}
			// не «занят», а ACL/антивирус: не считаем установку успешной молча —
			// пробуем хотя бы запустить существующую копию, иначе ошибка
			if _, statErr := os.Stat(dst); statErr == nil {
				if cmd := exec.Command(dst, "--installed", orig); cmd.Start() == nil {
					alogS(T("копия не обновилась — запущена существующая",
						"copy was not updated — existing one launched"))
					return nil
				}
			}
			return fmt.Errorf("пишу копию: %w", err)
		}
	}
	if err := setAutostart(dst); err != nil {
		alog("автозагрузка не добавилась: %v", err)
	}
	// запускаем установленную копию и уходим
	cmd := exec.Command(dst, "--installed", orig)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("запуск копии: %w", err)
	}
	alog("установлено: %s | автозагрузка включена | копия запущена", dst)
	return nil
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && strings.EqualFold(aa, bb)
}

// setAutostart — HKCU\...\Run (работает без прав администратора).
func setAutostart(dst string) error {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	out, err := exec.Command("reg", "add", key,
		"/v", "StressForgeAgent", "/t", "REG_SZ",
		"/d", `"`+dst+`"`, "/f").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// removeAutostart убирает запись автозагрузки.
func removeAutostart() {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	exec.Command("reg", "delete", key, "/v", "StressForgeAgent", "/f").Run()
}

// cleanupOriginal удаляет исходный файл (рабочий стол, загрузки и т.п.):
// мы — уже запущенная копия, исходник больше не нужен.
func cleanupOriginal(orig string) {
	if orig == "" || isInstalledPath(orig) {
		return
	}
	if filepath.Base(orig) == "agent-template.exe" {
		return // не трогаем шаблон сборки
	}
	for i := 0; i < 6; i++ {
		if err := os.Remove(orig); err == nil {
			alog("исходный файл удалён с диска: %s", orig)
			return
		}
		time.Sleep(700 * time.Millisecond)
	}
	alog("исходный файл остался (занят?): %s", orig)
}

// selfDelete планирует удаление СВОЕГО файла после выхода процесса.
func selfDelete() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	// cmd переждёт наш выход и удалит файл
	arg := fmt.Sprintf("ping -n 3 127.0.0.1 >nul & del /f /q %q", exe)
	cmd := exec.Command("cmd", "/c", arg)
	if err := cmd.Start(); err != nil {
		alog("самоудаление не запустилось: %v", err)
		return
	}
	alog("запланировано самоудаление: %s", exe)
}

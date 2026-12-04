package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"stressforge/internal/i18n"
)

// ---------- [8] настройки ----------

func (h *Hub) menuSettings() {
	for {
		showScreen(func() {
			wprintln("")
			wprintln(c(CBold, " ══ "+T("Настройки", "Settings")+" ══"))
			whot("1", "  [1] "+T("Настроить брандмауэр (входящие для агентов)",
				"Configure firewall (inbound for agents)"))
			whot("2", "  [2] "+T("Установить команду uf0rs.stres (запуск из любого терминала)",
				"Install uf0rs.stres command (run from any terminal)"))
			whot("3", "  [3] "+T("Открыть папку отчётов", "Open reports folder"))
			whot("4", "  [4] "+T("Показать последний отчёт", "Show last report"))
			whot("5", fmt.Sprintf("  [5] "+T("Язык: %s (переключить)", "Language: %s (switch)"),
				strings.ToUpper(i18n.Cur())))
			whot("0", "  [0] "+T("Назад", "Back"))
			wprintln("")
		})
		ans := readLine(" > ")
		switch ans {
		case "", "0":
			return
		case "1":
			h.menuFirewall()
		case "2":
			h.menuInstallCommand()
		case "3":
			openFolder(filepath.Join(exeDir(), "reports"))
		case "4":
			h.showLastReport()
		case "5":
			if i18n.IsEN() {
				i18n.Save("ru")
			} else {
				i18n.Save("en")
			}
		default:
			fmt.Println(c(CRed, "  "+T("Неизвестный пункт.", "Unknown item.")))
		}
	}
}

// showLastReport выводит самый свежий отчёт на экран.
func (h *Hub) showLastReport() {
	dir := filepath.Join(exeDir(), "reports")
	files, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	if len(files) == 0 {
		pauseEnter("  " + T("Отчётов пока нет (Enter — вернуться)... ",
			"No reports yet (Enter — back)... "))
		return
	}
	sort.Strings(files) // имена начинаются с даты — последний = свежайший
	newest := files[len(files)-1]
	data, err := os.ReadFile(newest)
	if err != nil {
		pauseEnter("  " + T("Не прочиталось: ", "Cannot read: ") + err.Error() + " (Enter — вернуться)... ")
		return
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	showScreen(func() {
		wprintln("")
		wprintln(c(CBold, " ══ "+T("Отчёт: ", "Report: ")+filepath.Base(newest)+" ══"))
		for _, ln := range lines {
			if ln != "" {
				wprintln(ln)
			}
		}
		wprintln("")
		whot("back", c(CGray, "  ← "+T("Назад", "Back")))
	})
	readLine("  " + T("Enter / «назад» — вернуться... ", "Enter / “back” — return... "))
}

// menuFirewall — добавляет правило входящих; при неудаче даёт команду и копирует её.
func (h *Hub) menuFirewall() {
	fmt.Println()
	hint := ensureFirewall()
	if hint == "" {
		h.mu.Lock()
		h.needFirewall = false
		h.mu.Unlock()
		fmt.Println(c(CGreen, "  ✓ "+T("Готово: входящие разрешены (правило есть).",
			"Done: inbound traffic allowed (rule exists).")))
		fmt.Println(c(CGray, "  "+T("Агенты теперь подключатся с других ПК этой сети.",
			"Agents can now connect from other PCs on this network.")))
		pauseEnter("  " + T("Enter — вернуться... ", "Enter — back... "))
		return
	}
	fmt.Println(c(CYellow, "  "+T("Автоматически не вышло — нужен терминал от администратора.",
		"Automatic setup failed — an administrator terminal is required.")))
	fmt.Println("  " + T("Скопируйте команду и выполните в CMD от имени администратора:",
		"Copy the command and run it in an elevated CMD:"))
	fmt.Println()
	fmt.Println("    " + c(CBold, hint))
	fmt.Println()
	if copyToClipboard(hint) {
		fmt.Println(c(CGreen, "  ✓ "+T("Команда скопирована в буфер обмена — вставьте (Ctrl+V).",
			"Command copied to clipboard — paste it (Ctrl+V).")))
	}
	pauseEnter("  " + T("Enter — вернуться... ", "Enter — back... "))
}

// menuInstallCommand — ставит команду uf0rs.stres в пользовательский PATH.
func (h *Hub) menuInstallCommand() {
	fmt.Println()
	if err := installCommand(); err != nil {
		fmt.Println(c(CRed, "  "+T("Ошибка: ", "Error: ")+err.Error()))
		return
	}
	fmt.Println(c(CGreen, "  ✓ "+T("Команда установлена: uf0rs.stres", "Command installed: uf0rs.stres")))
	fmt.Println()
	fmt.Println(c(CGray, "  "+T("Откройте НОВЫЙ терминал (CMD/PowerShell) и введите:",
		"Open a NEW terminal (CMD/PowerShell) and type:")))
	fmt.Println("    " + c(CBold, "uf0rs.stres"))
	fmt.Println(c(CGray, "  "+T("PATH обновляется только для новых окон терминала.",
		"PATH updates only for new terminal windows.")))
	fmt.Println(c(CGray, "  "+T("Переустановка после пересборки — снова пункт [2].",
		"Reinstall after a rebuild — item [2] again.")))
	pauseEnter("  " + T("Enter — вернуться... ", "Enter — back... "))
}

// installCommand копирует хаб в %LOCALAPPDATA%\uf0rs\bin\uf0rs.stres.exe
// и добавляет эту папку в пользовательский PATH.
func installCommand() error {
	bin := filepath.Join(os.Getenv("LOCALAPPDATA"), "uf0rs", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return fmt.Errorf(T("не удалось создать %s: %v", "cannot create %s: %v"), bin, err)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dst := filepath.Join(bin, "uf0rs.stres.exe")

	// если запущены уже из установленной копии — копировать нечего
	same := false
	if ex, err := filepath.EvalSymlinks(exe); err == nil {
		if d, err := filepath.EvalSymlinks(dst); err == nil && strings.EqualFold(ex, d) {
			same = true
		}
	}
	if !same {
		data, err := os.ReadFile(exe)
		if err != nil {
			return fmt.Errorf(T("не удалось прочитать %s: %v", "cannot read %s: %v"), exe, err)
		}
		if err := os.WriteFile(dst, data, 0o755); err != nil {
			return fmt.Errorf(T("не удалось записать %s (файл занят?): %v",
				"cannot write %s (file busy?): %v"), dst, err)
		}
	}

	// пользовательский PATH — без админа, только для текущего пользователя
	// ($p может быть $null на свежем профиле — сначала нормализуем)
	ps := fmt.Sprintf(
		"$p=[Environment]::GetEnvironmentVariable('Path','User'); if($null -eq $p){$p=''}; if($p -notlike '*%s*'){[Environment]::SetEnvironmentVariable('Path',($p.TrimEnd(';')+';%s').TrimStart(';'),'User')}",
		bin, bin)
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command", ps).CombinedOutput()
	if err != nil {
		return fmt.Errorf("PATH: %s (%v)", strings.TrimSpace(string(out)), err)
	}
	os.WriteFile(filepath.Join(bin, "installed.ok"), []byte("ok"), 0o644)
	return nil
}

// copyToClipboard кладёт текст в буфер обмена (PowerShell Set-Clipboard).
func copyToClipboard(s string) bool {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", "Set-Clipboard -Value '"+s+"'")
	return cmd.Run() == nil
}

// openFolder открывает папку в проводнике.
func openFolder(dir string) {
	os.MkdirAll(dir, 0o755)
	if err := exec.Command("explorer.exe", dir).Start(); err != nil {
		fmt.Println(c(CRed, "  "+T("Не открылось: ", "Cannot open: ")+err.Error()))
		pauseEnter("  " + T("Enter — вернуться... ", "Enter — back... "))
		return
	}
	fmt.Println(c(CGreen, "  ✓ "+T("Открыто: ", "Opened: ")+dir))
	pauseEnter("  " + T("Enter — вернуться... ", "Enter — back... "))
}

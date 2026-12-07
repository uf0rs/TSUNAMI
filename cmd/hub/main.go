// StressForge Hub — главный терминальный софт.
// Управляет подключёнными ПК (агентами), целями и стресс-тестами.
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"stressforge/internal/i18n"
)

const version = "0.0.1"

// langFlag — переопределение языка флагом: uf0rs.stres -lang en
var langFlag string

func main() {
	port := flag.Int("port", 7777, "порт хаба для агентов")
	flag.StringVar(&langFlag, "lang", "", "interface language: ru or en")
	flag.Parse()

	useColor = enableVT()
	i18n.SetExeDir(exeDir()) // переносные RU/EN-сборки: файл `lang` рядом с exe
	if langFlag != "" {
		i18n.Save(strings.ToLower(langFlag)) // явный флаг важнее сохранённого выбора
	} else {
		i18n.Load() // язык: сохранённый выбор или автоопределение
	}
	setConsoleTitle("TSUNAMI V0.0.1 BETA — stress testing")
	tuiInit()
	defer tuiClose()

	ensureLangChoice() // первый запуск: выбор языка прямо в терминале

	agreed := ensureAgreement()
	openChannelIfFree() // FREE: Telegram-канал автора при каждом запуске
	if !agreed {
		return
	}

	autoInstallCommand() // чтобы запускалось командой uf0rs.stres у всех

	h := NewHub(*port)
	defer h.CloseLog()
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(*port))
	if err != nil {
		fmt.Println(c(CRed, "  ✗ "+T("Не удалось открыть порт ", "Cannot open port ")+strconv.Itoa(*port)))
		fmt.Println(c(CGray, "    "+err.Error()))
		fmt.Println(c(CGray, "    "+T("Возможно, запущена другая копия. Другой порт:", "Another copy may be running. Different port:")))
		fmt.Println(c(CGray, "      uf0rs.stres -port 7778   (hub.exe -port 7778)"))
		return
	}
	go h.acceptLoop(ln)

	// пытаемся разрешить входящие; если не вышло — покажем одну строку в шапке
	if hint := ensureFirewall(); hint != "" {
		h.mu.Lock()
		h.needFirewall = true
		h.mu.Unlock()
		h.logf.Printf("брандмауэр: требуется правило вручную: %s", hint)
	}

	for {
		showScreen(func() {
			h.printHeader()
			h.printMenu()
		})
		ans := strings.ToLower(readLine(" > "))
		exitIfEOF()
		h.setMsg("")
		switch ans {
		case "1":
			h.menuAgents()
		case "2":
			h.menuTargets()
		case "3":
			h.menuStart()
		case "4":
			h.menuStop()
		case "5":
			h.menuMonitor()
		case "6":
			h.menuGenerate()
		case "7":
			h.menuMethods()
		case "8":
			h.menuSettings()
		case "9":
			showScreen(printAbout)
			readLine("  " + T("Enter / клик «Назад» — вернуться: ", "Enter / click “Back” — return: "))
		case "0", "q", "выход", "exit":
			h.stopTest()
			fmt.Println(" " + T("Выход. Спасибо, что используете TSUNAMI — @uf0rs",
				"Exit. Thanks for using TSUNAMI — @uf0rs"))
			return
		case "":
			continue
		default:
			h.setMsg(c(CRed, T("Неизвестный пункт. Выберите 0-9.", "Unknown item. Choose 0-9.")))
		}
		exitIfEOF()
	}
}

// ---------- выбор языка при первом запуске ----------

// isInteractive — stdin это настоящая консоль (не пайп/файл).
// Тесты и скрипты пишут в пайп — им экран выбора не показывается.
func isInteractive() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// ensureLangChoice — при первом запуске в реальном терминале
// предлагает выбрать язык (сохраняется в %APPDATA%\StressForge\lang).
func ensureLangChoice() {
	if langFlag != "" || i18n.Saved() {
		return // выбор уже сделан (или задан флагом -lang)
	}
	if !isInteractive() {
		i18n.Save(i18n.Detect()) // пайп/скрипт: молча фиксируем автоопределение
		return
	}
	clearScreen()
	fmt.Println(c(CBlue, " ══════════════════════════════════════════════════════════"))
	fmt.Println(c(CBold, "  TSUNAMI — "+T("Выбор языка / Choose your language", "Choose your language / Выбор языка")))
	fmt.Println(c(CBlue, " ══════════════════════════════════════════════════════════"))
	fmt.Println("  [1] Русский")
	fmt.Println("  [2] English")
	fmt.Println(c(CGray, "  "+T("Enter — оставить определённый: ", "Enter — keep detected: ")+
		strings.ToUpper(i18n.Cur())))
	fmt.Println(c(CGray, "  ("+T("переключить потом можно в [8] Настройки",
		"you can switch later in [8] Settings")+")"))
	ans := strings.ToLower(readLine(" > "))
	switch ans {
	case "2", "en", "e", "english", "английский":
		i18n.Save("en")
	case "1", "ru", "r", "рус":
		i18n.Save("ru")
	default: // Enter и всё прочее — принять определённый язык
		i18n.Save(i18n.Cur())
	}
	fmt.Println()
}

// ---------- команда uf0rs.stres ----------

// commandInstalled — установленная копия на месте И её папка в пользовательском PATH.
// Быстрый путь: маркер после успешной установки (powershell не дёргаем каждый запуск).
func commandInstalled() bool {
	bin := filepath.Join(os.Getenv("LOCALAPPDATA"), "uf0rs", "bin")
	if _, err := os.Stat(filepath.Join(bin, "uf0rs.stres.exe")); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(bin, "installed.ok")); err == nil {
		return true
	}
	// путь уже виден текущему процессу?
	if strings.Contains(strings.ToLower(os.Getenv("Path")), strings.ToLower(bin)) {
		return true
	}
	// разовая проверка пользовательского PATH
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command",
		"[Environment]::GetEnvironmentVariable('Path','User')").CombinedOutput()
	if err != nil {
		return false
	}
	if !strings.Contains(strings.ToLower(string(out)), strings.ToLower(bin)) {
		return false
	}
	os.WriteFile(filepath.Join(bin, "installed.ok"), []byte("ok"), 0o644)
	return true
}

// autoInstallCommand — тихо ставит команду uf0rs.stres при первом запуске,
// чтобы софт запускался этой командой у всех без ручных действий.
// Ничего не спрашивает (ввода не читает) — при неудаче просто подсказывает.
func autoInstallCommand() {
	if commandInstalled() {
		return
	}
	if err := installCommand(); err != nil {
		fmt.Println(c(CYellow, "  "+T("Команда uf0rs.stres не установилась автоматически: ",
			"Command uf0rs.stres could not be installed automatically: ")+err.Error()))
		fmt.Println(c(CGray, "  "+T("Установите вручную: [8] Настройки → [2]",
			"Install manually: [8] Settings → [2]")))
		return
	}
	fmt.Println(c(CGreen, "  ✓ "+T("Команда установлена — откройте НОВЫЙ терминал и введите: ",
		"Command installed — open a NEW terminal and type: ")+
		c(CBold, "uf0rs.stres")))
}

// ---------- пользовательское соглашение ----------
// Файл принятия живёт в %APPDATA%\StressForge\agreed.ok — общий для всех
// копий софта (dist\hub.exe и установленная uf0rs.stres.exe).

func agreedPath() string {
	dir := filepath.Join(os.Getenv("APPDATA"), "StressForge")
	os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "agreed.ok")
}

func ensureAgreement() bool {
	primary := agreedPath()
	legacy := filepath.Join(exeDir(), "agreement.ok")
	if _, err := os.Stat(primary); err == nil {
		return true
	}
	if _, err := os.Stat(legacy); err == nil {
		// старая локация — переносим принятие в общий файл
		os.WriteFile(primary, []byte(time.Now().Format(time.RFC3339)), 0o644)
		return true
	}
	fmt.Println(c(CYellow, " ══════════════════════════════════════════════════════════"))
	fmt.Println(c(CBold, "  "+T("ПЕРВЫЙ ЗАПУСК — СОГЛАШЕНИЕ", "FIRST RUN — AGREEMENT")))
	fmt.Println(c(CYellow, " ══════════════════════════════════════════════════════════"))
	for _, ln := range []string{
		T("TSUNAMI — инструмент НАГРУЗОЧНОГО тестирования.", "TSUNAMI — a LOAD TESTING tool."),
		T("• Тестируйте только свои системы и сайты, которыми владеете,", "• Test only your own systems and sites, or those where you"),
		T("  или системы, где у вас есть явное разрешение владельца.", "  have the owner's explicit permission."),
		T("• Несанкционированная нагрузка на чужие серверы — нарушение", "• Unauthorized load against third-party servers violates the law"),
		T("  закона и правил хостинг-провайдеров.", "  and hosting provider rules."),
		T("• Автор не несёт ответственности за использование софта", "• The author is not responsible for use of the software"),
		T("  в обход этих правил.", "  in violation of these rules."),
	} {
		fmt.Println("  " + ln)
	}
	fmt.Println()
	ans := strings.ToLower(readLine("  " + T("Введите «да» (или yes), чтобы принять: ",
		"Type “yes” (or да) to accept: ")))
	if ans != "да" && ans != "д" && ans != "y" && ans != "yes" {
		fmt.Println("  " + T("Без согласия запуск невозможен.", "Without acceptance the app cannot start."))
		return false
	}
	os.WriteFile(primary, []byte(time.Now().Format(time.RFC3339)), 0o644)
	os.Remove(legacy)
	fmt.Println()
	return true
}

// ---------- сеть ----------

// lanIP определяет IP этого ПК в локальной сети (для адреса агентов).
func (h *Hub) lanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	var priv, pub string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() {
				continue
			}
			if ip4.IsPrivate() && priv == "" {
				priv = ip4.String()
			} else if pub == "" {
				pub = ip4.String()
			}
		}
	}
	if priv != "" {
		return priv
	}
	if pub != "" {
		return pub
	}
	return "127.0.0.1"
}

// ---------- брандмауэр Windows ----------

// ensureFirewall добавляет правило входящих для всех копий софта
// (текущий exe + установленный uf0rs.stres.exe). Пустая строка = всё ок.
func ensureFirewall() string {
	var hints []string
	for _, p := range firewallTargets() {
		if hint := fwEnsureOne(p); hint != "" {
			hints = append(hints, hint)
		}
	}
	return strings.Join(hints, " & ")
}

// firewallTargets — пути, для которых нужно правило входящих.
func firewallTargets() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		if ex, err := filepath.EvalSymlinks(exe); err == nil {
			exe = ex
		}
		out = append(out, exe)
	}
	inst := filepath.Join(os.Getenv("LOCALAPPDATA"), "uf0rs", "bin", "uf0rs.stres.exe")
	if _, err := os.Stat(inst); err == nil {
		if ex, err := filepath.EvalSymlinks(inst); err == nil {
			inst = ex
		}
		dup := false
		for _, p := range out {
			if strings.EqualFold(p, inst) {
				dup = true
			}
		}
		if !dup {
			out = append(out, inst)
		}
	}
	return out
}

func fwEnsureOne(exe string) string {
	out, _ := exec.Command("netsh", "advfirewall", "firewall", "show", "rule",
		"name=StressForge Hub").CombinedOutput()
	// правило уже есть именно для этого файла?
	if strings.Contains(strings.ToLower(string(out)), strings.ToLower(exe)) {
		return ""
	}
	add := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		"name=StressForge Hub", "dir=in", "action=allow",
		"program="+exe, "enable=yes", "profile=private,domain")
	if out, err := add.CombinedOutput(); err == nil || strings.Contains(string(out), "Ok") {
		return ""
	}
	return fmt.Sprintf("netsh advfirewall firewall add rule name=\"StressForge Hub\" dir=in action=allow program=\"%s\" enable=yes", exe)
}

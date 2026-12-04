// StressForge Agent — запускается на подключаемом ПК.
// Работает В ФОНЕ: без окна консоли (окно не мешает), все события
// пишутся в %APPDATA%\StressForge\agent.log.
// При создании в хабе в exe вшивается адрес хаба: этот ПК привязан
// к тому ПК, где был создан файл, пока в софте не нажмут «Удалить ПК».
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"stressforge/internal/i18n"
	"stressforge/internal/protocol"
	"stressforge/internal/stress"
)

const version = "0.0.1"

// hubAddr подставляется при генерации exe (маркер → ip:port хаба).
var hubAddr = protocol.TrimAddr(protocol.AddrPlaceholder)

// agentLog — журнал работы агента (окна консоли нет).
var agentLog = log.New(io.Discard, "", 0)

// alog пишет событие в журнал (и в консоль, если она есть).
func alog(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	agentLog.Println(msg)
	fmt.Println(msg)
}

// alogS — событие без форматирования (переведённая строка целиком).
func alogS(msg string) {
	agentLog.Println(msg)
	fmt.Println(msg)
}

// openAgentLog открывает %APPDATA%\StressForge\agent.log с ротацией в 1 МБ.
func openAgentLog() *log.Logger {
	dir := filepath.Join(os.Getenv("APPDATA"), "StressForge")
	os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "agent.log")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		os.Remove(path + ".old")
		os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return log.New(io.Discard, "", 0)
	}
	return log.New(f, "", log.Ltime|log.Lmicroseconds)
}

// T — перевод строк агента: T("русский", "english").
var T = i18n.T

func main() {
	agentLog = openAgentLog()
	i18n.Load()
	alog("=== TSUNAMI Agent v%s | @uf0rs · @HSIIHprime · uf0rs.studio ===", version)

	// --- режим запуска ---
	// normal  — первый запуск: окно «Установить?» (только один раз)
	// silent  — тихая установка без окна (--install)
	// none    — работать без установки (--no-install)
	// installed — мы установленная копия: чистим исходник (--installed <файл>)
	mode := "normal"
	origPath := ""
	var positionals []string
	for _, a := range os.Args[1:] {
		switch {
		case a == "--installed":
			mode = "installed"
		case strings.HasPrefix(a, "--installed="):
			mode = "installed"
			origPath = strings.TrimPrefix(a, "--installed=")
		case a == "--install":
			mode = "silent"
		case a == "--no-install":
			mode = "none"
		default:
			positionals = append(positionals, a)
		}
	}
	if mode == "installed" && origPath == "" && len(positionals) > 0 {
		origPath = positionals[0] // копия запущена как: sf-agent.exe --installed <исходник>
		positionals = nil
	}

	addr := hubAddr
	if mode != "installed" && len(positionals) > 0 {
		addr = positionals[0] // ручной адрес: agent.exe 1.2.3.4:7777
	}
	if addr == "" || strings.HasPrefix(addr, "__SF_") {
		addr = "127.0.0.1:7777"
	}

	// --- установка при первом запуске (не из автозагрузки) ---
	exe, _ := os.Executable()
	if mode != "installed" && mode != "none" && !isInstalledPath(exe) {
		consent := mode == "silent"
		if mode == "normal" {
			consent = confirmInstall() // одно окно, только при первом запуске
		}
		if !consent {
			alogS(T("установка отклонена — выходим", "installation declined — exiting"))
			return
		}
		if err := installAndHandoff(exe); err != nil {
			alog(T("установка не вышла (%v) — запускаемся без установки",
				"install failed (%v) — running without install"), err)
		} else {
			return // дальше работает установленная копия
		}
	}
	if mode == "installed" && origPath != "" {
		// подчищаем исходный файл (например, с рабочего стола)
		time.Sleep(1200 * time.Millisecond)
		cleanupOriginal(origPath)
	}

	beep() // «тынь» — признак, что агент запущен

	id := loadAgentID()
	host, _ := os.Hostname()
	alog(T("Хаб: %s | ПК: %s (id %s)", "Hub: %s | PC: %s (id %s)"), addr, host, id)

	for {
		end, err := session(addr, id)
		switch end {
		case "kick":
			alogS(T("ПК удалён из софта — работа завершена.", "PC removed from the software — shutting down."))
			return
		case "uninstall":
			alogS(T("ПК удалён навсегда: автозагрузка убрана, файл самоуничтожается.",
				"PC removed forever: autostart cleared, file self-destructs."))
			return
		}
		if err != nil {
			alog(T("нет связи с хабом (%v), повтор через 2-5 с...",
				"no hub connection (%v), retry in 2-5 s..."), err)
		}
		// джиттер, чтобы десятки ПК не дёргали хаб синхронно
		time.Sleep(time.Duration(2000+rand.Intn(3000)) * time.Millisecond)
	}
}

// ---------- стабильный id ПК ----------
// id хранится отдельно для каждого пути к exe: два разных agent.exe
// на одном ПК видны хабу как разные ПК, один и тот же exe — один ПК.

func loadAgentID() string {
	exe, _ := os.Executable()
	key := sha256.Sum256([]byte(exe))
	dir := filepath.Join(os.Getenv("APPDATA"), "StressForge")
	file := filepath.Join(dir, "id-"+hex.EncodeToString(key[:6])+".id")
	if b, err := os.ReadFile(file); err == nil {
		if s := strings.TrimSpace(string(b)); len(s) >= 8 {
			return s
		}
	}
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s-%s-%d-%s", host, exe, time.Now().UnixNano(), os.Getenv("USERNAME"))))
	id := sanitize(host) + "-" + hex.EncodeToString(sum[:4])
	os.MkdirAll(dir, 0o755)
	os.WriteFile(file, []byte(id), 0o644)
	return id
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "PC"
	}
	if b.Len() > 24 {
		return b.String()[:24]
	}
	return b.String()
}

// ---------- задания ----------

type job struct {
	run    *protocol.RunJob
	stats  *stress.Stats
	cancel context.CancelFunc
	mu     sync.Mutex
	done   bool
}

type jobManager struct {
	mu   sync.Mutex
	jobs map[string]*job
}

func newJobManager() *jobManager { return &jobManager{jobs: map[string]*job{}} }

func (jm *jobManager) start(run *protocol.RunJob) {
	m := stress.ByID(run.Method)
	if m == nil {
		jm.fail(run, T("метод не поддерживается этой версией агента",
			"method not supported by this agent version"))
		return
	}
	target, err := stress.TargetForMethod(m, run.Target)
	if err != nil {
		jm.fail(run, T("цель не подходит для этого метода: ",
			"target does not fit this method: ")+err.Error())
		return
	}
	jm.mu.Lock()
	if old, ok := jm.jobs[run.JobID]; ok {
		old.cancel()
	}
	j := &job{run: run, stats: stress.NewStats()}
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	jm.jobs[run.JobID] = j
	jm.mu.Unlock()

	go func() {
		p := stress.Params{Threads: run.Threads, RPS: run.RPS, Seconds: run.Seconds, Extra: run.Extra}
		sec := p.Seconds
		if sec <= 0 {
			sec = m.Seconds
		}
		alog(T("старт: %s → %s (сек=%d потоков=%d rps=%d)",
			"start: %s → %s (sec=%d workers=%d rps=%d)"),
			run.Method, run.Target, sec, p.Threads, p.RPS)
		finished := make(chan struct{})
		go func() {
			stress.RunFor(ctx, m, target, p, j.stats)
			close(finished)
		}()
		// watchdog: если метод не завершился за отведённое время + запас —
		// останавливаем принудительно, чтобы задание не зависло навсегда
		timer := time.NewTimer(time.Duration(sec+15) * time.Second)
		defer timer.Stop()
		select {
		case <-finished:
		case <-timer.C:
			alog(T("%s не завершился за %d с — принудительная остановка",
				"%s did not finish in %d s — forcing stop"), run.Method, sec+15)
			cancel()
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				alog(T("%s зависло — задание закрыто принудительно",
					"%s hung — job force-closed"), run.Method)
			}
		}
		j.mu.Lock()
		j.done = true
		j.mu.Unlock()
		r, e, _, _, el, _ := j.stats.Snapshot()
		alog(T("готово: %s — запросов=%d ошибок=%d за %.1f сек",
			"done: %s — req=%d err=%d in %.1f s"), run.Method, r, e, el)
	}()
}

func (jm *jobManager) stop(jobID string) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if jobID == "" {
		for _, j := range jm.jobs {
			if j.cancel != nil {
				j.cancel()
			}
		}
		return
	}
	if j, ok := jm.jobs[jobID]; ok && j.cancel != nil {
		j.cancel()
	}
}

// fail регистрирует уже завершённое задание с причиной отказа: хаб увидит
// Done=true и не будет вечно ждать JobID (мониторинг не зависнет).
func (jm *jobManager) fail(run *protocol.RunJob, note string) {
	j := &job{run: run, stats: stress.NewStats(), cancel: func() {}}
	j.stats.SetNote(note)
	j.mu.Lock()
	j.done = true
	j.mu.Unlock()
	jm.mu.Lock()
	jm.jobs[run.JobID] = j
	jm.mu.Unlock()
	alog(T("задание не запущено: %s → %s (%s)",
		"job not started: %s → %s (%s)"), run.Method, run.Target, note)
}

func (jm *jobManager) statuses() []protocol.JobStatus {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	jm.pruneLocked()
	out := make([]protocol.JobStatus, 0, len(jm.jobs))
	for _, j := range jm.jobs {
		j.mu.Lock()
		done := j.done
		j.mu.Unlock()
		r, e, a, b, el, note := j.stats.Snapshot()
		out = append(out, protocol.JobStatus{
			JobID: j.run.JobID, Method: j.run.Method, Target: j.run.Target,
			Running: !done, Done: done,
			Requests: r, Errors: e, Active: a, Bytes: b, Elapsed: el, Note: note,
			LastErr: j.stats.LastErr(),
		})
	}
	return out
}

// pruneLocked оставляет не больше 20 заданий, удаляя самые старые завершённые.
func (jm *jobManager) pruneLocked() {
	const keep = 20
	if len(jm.jobs) <= keep {
		return
	}
	type ent struct {
		id      string
		started time.Time
	}
	var done []ent
	for id, j := range jm.jobs {
		j.mu.Lock()
		d := j.done
		j.mu.Unlock()
		if d {
			done = append(done, ent{id, j.stats.Started})
		}
	}
	sort.Slice(done, func(i, k int) bool { return done[i].started.Before(done[k].started) })
	need := len(jm.jobs) - keep
	for _, e := range done {
		if need <= 0 {
			break
		}
		delete(jm.jobs, e.id)
		need--
	}
}

// ---------- сессия с хабом ----------

// session возвращает "kick"/"uninstall" либо ошибку связи.
func session(addr, id string) (string, error) {
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	pc := protocol.NewConn(conn, conn)

	host, _ := os.Hostname()
	if err := pc.Send(&protocol.Envelope{
		Type: protocol.MsgHello,
		Hello: &protocol.Hello{
			AgentID: id, Hostname: host,
			OS: runtime.GOOS, Arch: runtime.GOARCH,
			Cores: runtime.NumCPU(), Version: version,
		},
	}); err != nil {
		return "", err
	}
	alogS(T("подключено, ПК зарегистрирован на хабе", "connected, PC registered on the hub"))

	jm := newJobManager()
	done := make(chan struct{})

	// при выходе (Ctrl+C) — отменить задания
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-sig:
			jm.stop("")
			conn.Close()
		case <-done:
		}
		signal.Stop(sig)
	}()

	// периодический статус хабу
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if err := pc.Send(&protocol.Envelope{Type: protocol.MsgStatus, Status: &protocol.Status{Jobs: jm.statuses()}}); err != nil {
					return
				}
			}
		}
	}()

	// цикл чтения команд
	readErr := func() error {
		for {
			env, err := pc.Recv()
			if err != nil {
				return err
			}
			switch env.Type {
			case protocol.MsgRun:
				if env.Run != nil {
					jm.start(env.Run)
					alog(T("задание: %s → %s", "job: %s → %s"), env.Run.Method, env.Run.Target)
				}
			case protocol.MsgStop:
				jobID := ""
				if env.Stop != nil {
					jobID = env.Stop.JobID
				}
				jm.stop(jobID)
				alogS(T("остановка по команде хаба", "stopped by hub command"))
			case protocol.MsgKick:
				jm.stop("")
				reason := "удалён из софта"
				if env.Kick != nil && env.Kick.Reason != "" {
					reason = env.Kick.Reason
				}
				alog("%s", reason)
				return errKicked
			case protocol.MsgUninstall:
				jm.stop("")
				alogS(T("команда удаления ПК: убираю автозагрузку, планирую самоудаление",
					"remove PC command: clearing autostart, scheduling self-delete"))
				removeAutostart()
				selfDelete()
				return errUninstall
			case protocol.MsgPing:
				pc.Send(&protocol.Envelope{Type: protocol.MsgPong})
			}
		}
	}()

	// обрыв связи/выход: гасим задания — иначе после переподключения
	// старое продолжило бы крутиться параллельно с новым (двойная нагрузка)
	jm.stop("")
	close(done)
	if readErr == errKicked {
		return "kick", nil
	}
	if readErr == errUninstall {
		return "uninstall", nil
	}
	return "", readErr
}

var (
	errKicked    = fmt.Errorf("kicked")
	errUninstall = fmt.Errorf("uninstall")
)

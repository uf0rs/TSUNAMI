package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"stressforge/internal/protocol"
	"stressforge/internal/stress"
)

// Hub — сервер: принимает агентов, хранит цели, запускает тесты.
type Hub struct {
	mu           sync.Mutex
	port         int
	agents       map[string]*Agent
	order        []string      // порядок подключения → номера 1ПК, 2ПК…
	targets      []TargetEntry // добавленные цели
	test         *TestRun      // активный тест (один за раз)
	last         *lastSpec     // последний тест — для быстрого повтора
	logf         *log.Logger
	logFile      *os.File // дескриптор лога (закрывается при выходе)
	needFirewall bool     // требуется правило входящих для агентов
	lastMsg      string   // последнее сообщение (показывается в шапке)
}

// setMsg — сообщение в шапке (результат действия); "" — очистить.
func (h *Hub) setMsg(s string) {
	h.mu.Lock()
	h.lastMsg = s
	h.mu.Unlock()
}

// lastSpec — параметры последнего запуска (для «повторить»).
type lastSpec struct {
	Method string
	Target string
	Params stress.Params
	Local  bool // участвовал ли этот ПК в прошлом тесте
}

// Agent — подключённый ПК.
type Agent struct {
	Hello       protocol.Hello
	RemoteAddr  string
	ConnectedAt time.Time
	LastSeen    time.Time
	pc          *protocol.Conn
	conn        net.Conn // сырое соединение (закрыть при замене агента)
	mu          sync.Mutex
	jobs        []protocol.JobStatus
}

// TargetEntry — сохранённая цель.
type TargetEntry struct {
	Raw  string // строка, которую ввёл пользователь
	Kind string // WEB | SRV
}

// TestRun — текущий тест.
type TestRun struct {
	JobID      string
	Method     *stress.Method
	TargetRaw  string
	Params     stress.Params
	AgentIDs   []string
	Local      bool
	Started    time.Time
	Cancel     context.CancelFunc
	localMu    sync.Mutex
	localStats *stress.Stats
	localDone  bool
	repMu      sync.Mutex
	reportPath string // путь к сохранённому отчёту
}

func NewHub(port int) *Hub {
	logFile, err := os.OpenFile(filepath.Join(exeDir(), "stressforge-hub.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	// при ошибке открытия лог пишем в «чёрную дыру», а не в nil-файл
	writer := io.Writer(logFile)
	if err != nil || logFile == nil {
		writer = io.Discard
		logFile = nil
	}
	h := &Hub{
		port:    port,
		agents:  map[string]*Agent{},
		logFile: logFile,
		logf:    log.New(writer, "", log.Ltime),
	}
	return h
}

// CloseLog закрывает файл лога (вызывается при выходе).
func (h *Hub) CloseLog() {
	if h.logFile != nil {
		h.logFile.Close()
		h.logFile = nil
	}
}

func exeDir() string {
	p, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(p)
}

// ---------- сеть ----------

// acceptLoop принимает подключения агентов. Слушатель создаёт main,
// чтобы занятый порт сообщался сразу и с понятной подсказкой.
func (h *Hub) acceptLoop(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go h.handleConn(c)
	}
}

func (h *Hub) handleConn(c net.Conn) {
	remote := c.RemoteAddr().String()
	pc := protocol.NewConn(c, c)

	// на hello отводим 15 с — «висящие» соединения не держим
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	env, err := pc.Recv()
	if err != nil || env.Type != protocol.MsgHello || env.Hello == nil {
		c.Close()
		return
	}
	c.SetReadDeadline(time.Time{})
	hello := env.Hello
	a := &Agent{
		Hello:       *hello,
		RemoteAddr:  remote,
		ConnectedAt: time.Now(),
		LastSeen:    time.Now(),
		pc:          pc,
		conn:        c,
	}

	h.mu.Lock()
	old, existed := h.agents[hello.AgentID]
	if !existed {
		h.order = append(h.order, hello.AgentID)
	}
	h.agents[hello.AgentID] = a
	h.mu.Unlock()
	if existed && old != nil && old.pc != nil {
		old.pc.Send(&protocol.Envelope{Type: protocol.MsgKick,
			Kick: &protocol.Kick{Reason: T("ПК переподключился к хабу",
				"PC reconnected to the hub")}})
		// закрываем старый сокет — иначе он висит у мёртвого агента до TCP-таймаута
		if old.conn != nil {
			old.conn.Close()
		}
	}
	ip := remote
	if host, _, e := net.SplitHostPort(remote); e == nil {
		ip = host
	}
	h.logf.Printf("ПК подключился: %s (%s) ip=%s cores=%d", hello.Hostname, hello.AgentID, ip, hello.Cores)
	beep() // «тынь» — новый ПК подключился

	// цикл сообщений
	for {
		env, err := pc.Recv()
		if err != nil {
			break
		}
		a.mu.Lock()
		a.LastSeen = time.Now() // под блокировкой: читатели берут a.mu
		a.mu.Unlock()
		switch env.Type {
		case protocol.MsgStatus:
			if env.Status != nil {
				a.mu.Lock()
				a.jobs = env.Status.Jobs
				a.mu.Unlock()
			}
		case protocol.MsgPong:
			// ок
		}
	}
	c.Close()

	// убираем только если это всё ещё это подключение
	h.mu.Lock()
	if cur, ok := h.agents[hello.AgentID]; ok && cur == a {
		delete(h.agents, hello.AgentID)
		for i, id := range h.order {
			if id == hello.AgentID {
				h.order = append(h.order[:i], h.order[i+1:]...)
				break
			}
		}
	}
	h.mu.Unlock()
	h.logf.Printf("ПК отключился: %s (%s)", hello.Hostname, hello.AgentID)
}

// ---------- доступ к состоянию ----------

type numberedAgent struct {
	N        int // 1 = «1ПК»
	ID       string
	A        *Agent
	Online   bool
	StaleFor time.Duration
}

// numberedAgents возвращает ПК в порядке подключения с номерами.
func (h *Hub) numberedAgents() []numberedAgent {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]numberedAgent, 0, len(h.order))
	for _, id := range h.order {
		a, ok := h.agents[id]
		if !ok {
			continue
		}
		a.mu.Lock()
		last := a.LastSeen
		a.mu.Unlock()
		stale := time.Since(last)
		out = append(out, numberedAgent{
			N: len(out) + 1, ID: id, A: a,
			Online: stale < 8*time.Second, StaleFor: stale,
		})
	}
	return out
}

func (h *Hub) onlineAgents() []numberedAgent {
	var out []numberedAgent
	for _, na := range h.numberedAgents() {
		if na.Online {
			out = append(out, na)
		}
	}
	return out
}

// ---------- управление ПК ----------

// deleteAgent удаляет ПК: шлёт kick и убирает из списка («Удалить ПК»).
func (h *Hub) deleteAgent(id string) bool {
	h.mu.Lock()
	a, ok := h.agents[id]
	if ok {
		delete(h.agents, id)
		for i, x := range h.order {
			if x == id {
				h.order = append(h.order[:i], h.order[i+1:]...)
				break
			}
		}
	}
	h.mu.Unlock()
	if !ok {
		return false
	}
	if a.pc != nil {
		// полное удаление: автозагрузка + самоудаление файла агента на том ПК
		a.pc.Send(&protocol.Envelope{Type: protocol.MsgUninstall})
	}
	h.logf.Printf("ПК удалён (полное снятие): %s (%s)", a.Hello.Hostname, id)
	return true
}

// ---------- тесты ----------

// startTest запускает тест на локальном ПК и/или на агентах.
func (h *Hub) startTest(m *stress.Method, targetRaw string, p stress.Params, agentIDs []string, local bool) error {
	// FREE-редакция: закрытые методы, жёсткие лимиты и только этот ПК —
	// применяется здесь, поэтому обойти ограничения через повтор/мастер нельзя
	if methodLocked(m) {
		return fmt.Errorf("%s", freeUpsell())
	}
	if isFree() {
		var capped []string
		p, capped = freeClamp(m, p)
		if len(capped) > 0 {
			h.logf.Printf("FREE лимиты применены: %s", joinNotes(capped))
		}
		agentIDs = nil // ПК-кластер — только в полной версии
		local = true
	}
	target, err := stress.TargetForMethod(m, targetRaw)
	if err != nil {
		return err
	}
	h.mu.Lock()
	prev := h.test
	h.mu.Unlock()
	if prev != nil {
		// фиксируем отчёт прерываемого теста и останавливаем его везде
		prev.ensureReport(h, h.snapshotRun(prev), "заменён новым тестом")
		prev.Cancel()
		stopEnv := &protocol.Envelope{Type: protocol.MsgStop, Stop: &protocol.StopJob{JobID: prev.JobID}}
		for _, id := range prev.AgentIDs {
			h.mu.Lock()
			a := h.agents[id]
			h.mu.Unlock()
			if a != nil && a.pc != nil {
				a.pc.Send(stopEnv)
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	run := &TestRun{
		JobID:     fmt.Sprintf("t%d", time.Now().UnixNano()),
		Method:    m,
		TargetRaw: targetRaw,
		Params:    p,
		AgentIDs:  agentIDs,
		Local:     local,
		Started:   time.Now(),
		Cancel:    cancel,
	}
	if local {
		run.localStats = stress.NewStats()
		go func() {
			stress.RunFor(ctx, m, target, p, run.localStats)
			run.localMu.Lock()
			run.localDone = true
			run.localMu.Unlock()
		}()
	}

	env := &protocol.Envelope{Type: protocol.MsgRun, Run: &protocol.RunJob{
		JobID: run.JobID, Method: m.ID, Target: targetRaw,
		Seconds: p.Seconds, Threads: p.Threads, RPS: p.RPS, Extra: p.Extra,
	}}
	for _, id := range agentIDs {
		h.mu.Lock()
		a := h.agents[id]
		h.mu.Unlock()
		if a != nil && a.pc != nil {
			if err := a.pc.Send(env); err != nil {
				h.logf.Printf("ошибка отправки задания %s: %v", a.Hello.Hostname, err)
			}
		}
	}

	h.mu.Lock()
	h.test = run
	h.last = &lastSpec{Method: m.ID, Target: targetRaw, Params: p, Local: local}
	h.mu.Unlock()
	h.logf.Printf("Тест запущен: %s → %s (ПК: %d, локально: %v, %d сек)",
		m.ID, targetRaw, len(agentIDs), local, p.Seconds)

	// наблюдатель: как только тест завершится — сохраняем отчёт
	// (если отчёт уже сохранит мониторинг или остановка — это защита «в один раз»)
	go h.watchTest(run)
	return nil
}

// watchTest ждёт завершения теста и сохраняет отчёт.
func (h *Hub) watchTest(run *TestRun) {
	for i := 0; i < 3600; i++ { // не дольше часа
		time.Sleep(time.Second)
		h.mu.Lock()
		active := h.test == run
		h.mu.Unlock()
		if !active {
			return // остановлено или заменено — отчёт сохранит stopTest
		}
		snap := h.snapshotRun(run)
		if snap.Done {
			run.ensureReport(h, snap, "завершён")
			return
		}
	}
}

// stopTest останавливает активный тест везде; возвращает (остановлен?, путь к отчёту).
func (h *Hub) stopTest() (bool, string) {
	h.mu.Lock()
	run := h.test
	h.test = nil
	h.mu.Unlock()
	if run == nil {
		return false, ""
	}
	snap := h.snapshotRun(run) // снимок до отмены — финальные цифры
	run.Cancel()
	env := &protocol.Envelope{Type: protocol.MsgStop, Stop: &protocol.StopJob{JobID: run.JobID}}
	for _, id := range run.AgentIDs {
		h.mu.Lock()
		a := h.agents[id]
		h.mu.Unlock()
		if a != nil && a.pc != nil {
			a.pc.Send(env)
		}
	}
	path := run.ensureReport(h, snap, "остановлен")
	h.logf.Printf("Тест остановлен: %s", run.JobID)
	return true, path
}

// ---------- снимок для мониторинга ----------

type testRow struct {
	Name   string // «1ПК» / «ЛОКАЛ»
	Host   string
	Job    protocol.JobStatus
	Alive  bool
	NoLink bool
}

type testSnapshot struct {
	Rows      []testRow
	TotalReq  int64
	TotalErr  int64
	TotalConn int64
	Done      bool
	Elapsed   time.Duration
}

func (h *Hub) snapshot() testSnapshot {
	h.mu.Lock()
	run := h.test
	h.mu.Unlock()
	if run == nil {
		return testSnapshot{}
	}
	return h.snapshotRun(run)
}

// snapshotRun строит снимок конкретного теста — работает и после его остановки.
func (h *Hub) snapshotRun(run *TestRun) testSnapshot {
	snap := testSnapshot{}
	snap.Elapsed = time.Since(run.Started)

	// номера ПК: 1ПК, 2ПК, 3ПК…
	nums := map[string]int{}
	for _, na := range h.numberedAgents() {
		nums[na.ID] = na.N
	}

	done := true
	if run.Local {
		run.localMu.Lock()
		ld := run.localDone
		run.localMu.Unlock()
		r, e, a, _, el, note := run.localStats.Snapshot()
		snap.Rows = append(snap.Rows, testRow{
			Name: "ЛОКАЛ", Host: "этот ПК",
			Job: protocol.JobStatus{
				Method: run.Method.ID, Target: run.TargetRaw,
				Running: !ld, Done: ld, Requests: r, Errors: e, Active: a, Elapsed: el, Note: note,
				LastErr: run.localStats.LastErr(),
			},
			Alive: true,
		})
		snap.TotalReq += r
		snap.TotalErr += e
		snap.TotalConn += a
		if !ld {
			done = false
		}
	}
	for _, id := range run.AgentIDs {
		h.mu.Lock()
		agent := h.agents[id]
		h.mu.Unlock()
		row := testRow{Name: "?", Host: "?"}
		if agent == nil {
			row.NoLink = true
			row.Job = protocol.JobStatus{Method: run.Method.ID, Target: run.TargetRaw, Done: true}
			snap.Rows = append(snap.Rows, row)
			continue // ПК удалён — не ждём его
		}
		agent.mu.Lock()
		jobs := append([]protocol.JobStatus(nil), agent.jobs...)
		last := agent.LastSeen
		agent.mu.Unlock()
		row.Host = agent.Hello.Hostname
		if n := nums[id]; n > 0 {
			row.Name = fmt.Sprintf("%dПК", n)
		} else {
			row.Name = "ПК"
		}
		var found *protocol.JobStatus
		for i := range jobs {
			if jobs[i].JobID == run.JobID {
				found = &jobs[i]
				break
			}
		}
		if found == nil {
			row.Job = protocol.JobStatus{Method: run.Method.ID, Target: run.TargetRaw}
			if time.Since(last) > 8*time.Second {
				row.NoLink = true // оффлайн — не ждём его
			} else {
				done = false // онлайн, статус ещё не пришёл
			}
		} else {
			row.Job = *found
			row.Alive = true
			if !found.Done {
				done = false
			}
		}
		snap.Rows = append(snap.Rows, row)
		snap.TotalReq += row.Job.Requests
		snap.TotalErr += row.Job.Errors
		snap.TotalConn += row.Job.Active
	}
	snap.Done = done
	return snap
}

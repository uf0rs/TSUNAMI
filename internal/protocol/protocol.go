// Package protocol — формат сообщений между хабом (hub.exe) и агентами (agent.exe).
// Транспорт: TCP, сообщения — JSON, разделённые переводом строки.
package protocol

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

// Msg — типы сообщений.
const (
	MsgHello     = "hello"     // агент → хаб: регистрация ПК
	MsgStatus    = "status"    // агент → хаб: состояние заданий
	MsgRun       = "run"       // хаб → агент: запустить тест
	MsgStop      = "stop"      // хаб → агент: остановить тест
	MsgKick      = "kick"      // хаб → агент: «заменено подключением»
	MsgUninstall = "uninstall" // хаб → агент: удалить ПК полностью (автозагрузка + файл)
	MsgPing      = "ping"      // хаб → агент
	MsgPong      = "pong"      // агент → хаб
)

// AddrPlaceholder — фиксированный маркер (79 байт) в шаблоне агента.
// При генерации agent.exe хаб заменяет его на «ip:port» хаба с нулевым
// выравниванием, поэтому агент навсегда привязан к ПК, где был создан.
const AddrPlaceholder = "__SF_HUB_ADDR__0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// Envelope — конверт сообщения.
type Envelope struct {
	Type   string   `json:"type"`
	Hello  *Hello   `json:"hello,omitempty"`
	Status *Status  `json:"status,omitempty"`
	Run    *RunJob  `json:"run,omitempty"`
	Stop   *StopJob `json:"stop,omitempty"`
	Kick   *Kick    `json:"kick,omitempty"`
}

// Hello — представление подключённого ПК.
type Hello struct {
	AgentID  string `json:"agent_id"`
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Cores    int    `json:"cores"`
	Version  string `json:"version"`
}

// JobStatus — состояние одного задания на ПК.
type JobStatus struct {
	JobID    string  `json:"job_id"`
	Method   string  `json:"method"`
	Target   string  `json:"target"`
	Running  bool    `json:"running"`
	Done     bool    `json:"done"`
	Requests int64   `json:"requests"`
	Errors   int64   `json:"errors"`
	Active   int64   `json:"active"`
	Bytes    int64   `json:"bytes"`
	Elapsed  float64 `json:"elapsed"`
	Note     string  `json:"note,omitempty"`
	LastErr  string  `json:"last_err,omitempty"` // причина ошибок (классифицирована)
}

// Status — агент шлёт периодически (каждые 2 с).
type Status struct {
	Jobs []JobStatus `json:"jobs"`
}

// RunJob — команда на запуск теста.
type RunJob struct {
	JobID   string            `json:"job_id"`
	Method  string            `json:"method"`
	Target  string            `json:"target"`
	Seconds int               `json:"seconds"`
	Threads int               `json:"threads"` // 0 = авто (по методу)
	RPS     int               `json:"rps"`     // -1 = авто, 0 = без лимита
	Extra   map[string]string `json:"extra,omitempty"`
}

// StopJob — команда остановки; пустой JobID = все задания.
type StopJob struct {
	JobID string `json:"job_id"`
}

// Kick — «Удалить ПК»: агент завершает работу и больше не переподключается.
type Kick struct {
	Reason string `json:"reason"`
}

// TrimAddr убирает нулевой хвост после патчинга маркера.
func TrimAddr(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return s[:i]
		}
	}
	return s
}

// Conn — обёртка над TCP-соединением с сериализацией записей.
type Conn struct {
	mu sync.Mutex
	r  *bufio.Reader
	w  io.Writer
}

// NewConn создаёт обёртку.
func NewConn(r io.Reader, w io.Writer) *Conn {
	return &Conn{r: bufio.NewReaderSize(r, 64*1024), w: w}
}

// Send пишет одно сообщение (потокобезопасно).
func (c *Conn) Send(env *Envelope) error {
	b, err := json.Marshal(env)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.w.Write(b)
	return err
}

// Recv читает одно сообщение.
func (c *Conn) Recv() (*Envelope, error) {
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var env Envelope
	if err := json.Unmarshal(line, &env); err != nil {
		return nil, fmt.Errorf("разбор сообщения: %w", err)
	}
	return &env, nil
}

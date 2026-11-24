// Package domain define as entidades do manager: agentes e tarefas.
package domain

import "time"

type Agent struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`            // prompt de sistema (papel do agente)
	Model     string    `json:"model,omitempty"` // vazio = padrão do runner
	Dir       string    `json:"dir,omitempty"`   // diretório de trabalho
	SessionID string    `json:"session_id"`      // continuidade de conversa
	CreatedAt time.Time `json:"created_at"`
}

type TaskStatus string

const (
	TaskQueued  TaskStatus = "queued"
	TaskRunning TaskStatus = "running"
	TaskDone    TaskStatus = "done"
	TaskFailed  TaskStatus = "failed"
)

type Task struct {
	ID        string     `json:"id"`
	AgentID   string     `json:"agent_id"`
	Prompt    string     `json:"prompt"`
	Status    TaskStatus `json:"status"`
	Result    string     `json:"result,omitempty"`
	Error     string     `json:"error,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	DoneAt    *time.Time `json:"done_at,omitempty"`
}

func (t Task) Finished() bool { return t.Status == TaskDone || t.Status == TaskFailed }

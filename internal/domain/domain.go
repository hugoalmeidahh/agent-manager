// Package domain define as entidades do manager: agentes e tarefas.
package domain

import "time"

type Agent struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`                  // prompt de sistema (papel do agente)
	Description string    `json:"description,omitempty"` // resumo para o manager escolher o agente
	Tools       []string  `json:"tools,omitempty"`       // ferramentas permitidas; vazio = padrão do runner
	Model       string    `json:"model,omitempty"`       // vazio = padrão do runner
	Dir         string    `json:"dir,omitempty"`         // diretório de trabalho
	SessionID   string    `json:"session_id"`            // continuidade de conversa
	CreatedAt   time.Time `json:"created_at"`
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

type JobStatus string

const (
	JobPlanning JobStatus = "planning"
	JobRunning  JobStatus = "running"
	JobDone     JobStatus = "done"
	JobFailed   JobStatus = "failed"
)

// Step é uma subtarefa do plano, executada por um agente (referido pelo nome).
type Step struct {
	ID        string     `json:"id"`
	Agent     string     `json:"agent"`
	Prompt    string     `json:"prompt"`
	DependsOn []string   `json:"depends_on,omitempty"`
	TaskID    string     `json:"task_id,omitempty"`
	Status    TaskStatus `json:"status"`
	Result    string     `json:"result,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// Job é um pedido em linguagem natural: planejado, delegado em passos e consolidado.
type Job struct {
	ID        string     `json:"id"`
	Prompt    string     `json:"prompt"`
	Status    JobStatus  `json:"status"`
	Steps     []Step     `json:"steps,omitempty"`
	Result    string     `json:"result,omitempty"`
	Error     string     `json:"error,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	DoneAt    *time.Time `json:"done_at,omitempty"`
}

func (j Job) Finished() bool { return j.Status == JobDone || j.Status == JobFailed }

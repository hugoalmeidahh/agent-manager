// Package manager cria agentes, executa tarefas e guarda o retorno.
package manager

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"agent-manager/internal/domain"
	"agent-manager/internal/runner"
)

var (
	ErrNotFound = errors.New("não encontrado")
	ErrInvalid  = errors.New("dados inválidos")
)

type Manager struct {
	run     runner.Runner
	timeout time.Duration
	baseCtx context.Context

	mu     sync.Mutex
	agents map[string]*agentState
	tasks  map[string]*taskState
	jobs   map[string]*jobState
}

type agentState struct {
	agent   domain.Agent
	turn    sync.Mutex // um agente processa uma tarefa por vez (mantém a sessão coerente)
	started bool       // já houve a primeira mensagem
}

type taskState struct {
	task domain.Task
	done chan struct{}
}

// New cria um manager. As tarefas rodam até ctx ser cancelado ou o timeout estourar.
func New(ctx context.Context, r runner.Runner, taskTimeout time.Duration) *Manager {
	return &Manager{run: r, timeout: taskTimeout, baseCtx: ctx,
		agents: map[string]*agentState{}, tasks: map[string]*taskState{}, jobs: map[string]*jobState{}}
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:])
}

// CreateAgent registra um agente novo.
func (m *Manager) CreateAgent(name, role, model, dir string) (domain.Agent, error) {
	return m.AddAgent(domain.Agent{Name: name, Role: role, Model: model, Dir: dir})
}

// AddAgent registra um agente a partir de um modelo (ex.: definição do registry),
// preenchendo ID, sessão e data de criação.
func (m *Manager) AddAgent(a domain.Agent) (domain.Agent, error) {
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" {
		return domain.Agent{}, fmt.Errorf("%w: name é obrigatório", ErrInvalid)
	}
	a.ID, a.SessionID, a.CreatedAt = newID("ag"), newUUID(), time.Now().UTC()
	m.mu.Lock()
	m.agents[a.ID] = &agentState{agent: a}
	m.mu.Unlock()
	return a, nil
}

func (m *Manager) ListAgents() []domain.Agent {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Agent, 0, len(m.agents))
	for _, s := range m.agents {
		out = append(out, s.agent)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (m *Manager) GetAgent(id string) (domain.Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.agents[id]
	if !ok {
		return domain.Agent{}, ErrNotFound
	}
	return s.agent, nil
}

// DeleteAgent remove o agente. Tarefas já enfileiradas terminam normalmente.
func (m *Manager) DeleteAgent(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.agents[id]; !ok {
		return ErrNotFound
	}
	delete(m.agents, id)
	return nil
}

// Submit enfileira uma tarefa para o agente e retorna na hora; o resultado vem por GetTask/Wait.
func (m *Manager) Submit(agentID, prompt string) (domain.Task, error) {
	if strings.TrimSpace(prompt) == "" {
		return domain.Task{}, fmt.Errorf("%w: prompt é obrigatório", ErrInvalid)
	}
	m.mu.Lock()
	as, ok := m.agents[agentID]
	if !ok {
		m.mu.Unlock()
		return domain.Task{}, ErrNotFound
	}
	ts := &taskState{task: domain.Task{ID: newID("tk"), AgentID: agentID, Prompt: prompt,
		Status: domain.TaskQueued, CreatedAt: time.Now().UTC()}, done: make(chan struct{})}
	m.tasks[ts.task.ID] = ts
	snapshot := ts.task
	m.mu.Unlock()

	go m.execute(as, ts)
	return snapshot, nil
}

func (m *Manager) execute(as *agentState, ts *taskState) {
	defer close(ts.done)
	as.turn.Lock()
	defer as.turn.Unlock()

	now := time.Now().UTC()
	m.update(ts, func(t *domain.Task) { t.Status = domain.TaskRunning; t.StartedAt = &now })

	ctx, cancel := context.WithTimeout(m.baseCtx, m.timeout)
	defer cancel()
	first := !as.started
	out, err := m.run.Run(ctx, as.agent, ts.task.Prompt, first)
	if err == nil {
		as.started = true // a sessão só passa a existir após uma primeira execução bem-sucedida
	}

	end := time.Now().UTC()
	m.update(ts, func(t *domain.Task) {
		t.DoneAt = &end
		if err != nil {
			t.Status, t.Error = domain.TaskFailed, err.Error()
			return
		}
		t.Status, t.Result = domain.TaskDone, out
	})
}

func (m *Manager) update(ts *taskState, f func(*domain.Task)) {
	m.mu.Lock()
	f(&ts.task)
	m.mu.Unlock()
}

func (m *Manager) GetTask(id string) (domain.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ts, ok := m.tasks[id]
	if !ok {
		return domain.Task{}, ErrNotFound
	}
	return ts.task, nil
}

// ListTasks lista as tarefas, de um agente ou de todos (agentID vazio), da mais antiga à mais nova.
func (m *Manager) ListTasks(agentID string) []domain.Task {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []domain.Task{}
	for _, ts := range m.tasks {
		if agentID == "" || ts.task.AgentID == agentID {
			out = append(out, ts.task)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

// Wait bloqueia até a tarefa terminar (ou ctx acabar) e devolve o estado final.
func (m *Manager) Wait(ctx context.Context, id string) (domain.Task, error) {
	m.mu.Lock()
	ts, ok := m.tasks[id]
	m.mu.Unlock()
	if !ok {
		return domain.Task{}, ErrNotFound
	}
	select {
	case <-ts.done:
	case <-ctx.Done():
	}
	return m.GetTask(id)
}

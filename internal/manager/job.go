package manager

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"agent-manager/internal/domain"
)

type jobState struct {
	job  domain.Job
	done chan struct{}
}

// SubmitJob planeja o pedido, delega os passos aos agentes e consolida; retorna na hora.
func (m *Manager) SubmitJob(prompt string) (domain.Job, error) {
	if strings.TrimSpace(prompt) == "" {
		return domain.Job{}, fmt.Errorf("%w: prompt é obrigatório", ErrInvalid)
	}
	if len(m.ListAgents()) == 0 {
		return domain.Job{}, fmt.Errorf("%w: não há agentes cadastrados", ErrInvalid)
	}
	js := &jobState{job: domain.Job{ID: newID("jb"), Prompt: prompt, Status: domain.JobPlanning,
		CreatedAt: time.Now().UTC()}, done: make(chan struct{})}
	m.mu.Lock()
	m.jobs[js.job.ID] = js
	snap := js.job
	m.mu.Unlock()
	go m.runJob(js)
	return snap, nil
}

func (m *Manager) GetJob(id string) (domain.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	js, ok := m.jobs[id]
	if !ok {
		return domain.Job{}, ErrNotFound
	}
	return cloneJob(js.job), nil
}

func (m *Manager) ListJobs() []domain.Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []domain.Job{}
	for _, js := range m.jobs {
		out = append(out, cloneJob(js.job))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (m *Manager) WaitJob(ctx context.Context, id string) (domain.Job, error) {
	m.mu.Lock()
	js, ok := m.jobs[id]
	m.mu.Unlock()
	if !ok {
		return domain.Job{}, ErrNotFound
	}
	select {
	case <-js.done:
	case <-ctx.Done():
	}
	return m.GetJob(id)
}

func cloneJob(j domain.Job) domain.Job {
	j.Steps = append([]domain.Step(nil), j.Steps...)
	return j
}

func (m *Manager) updateJob(js *jobState, f func(*domain.Job)) {
	m.mu.Lock()
	f(&js.job)
	m.mu.Unlock()
}

func (m *Manager) failJob(js *jobState, err error) {
	end := time.Now().UTC()
	m.updateJob(js, func(j *domain.Job) { j.Status, j.Error, j.DoneAt = domain.JobFailed, err.Error(), &end })
}

// ask faz uma chamada avulsa ao runner (sessão nova, sem ferramentas) para planejar/consolidar.
func (m *Manager) ask(role, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(m.baseCtx, m.timeout)
	defer cancel()
	a := domain.Agent{Name: "manager", Role: role, SessionID: newUUID()}
	return m.run.Run(ctx, a, prompt, true)
}

func (m *Manager) runJob(js *jobState) {
	defer close(js.done)
	agents := m.ListAgents()

	out, err := m.ask(fmt.Sprintf(plannerRole, maxSteps), plannerPrompt(js.job.Prompt, agents))
	if err != nil {
		m.failJob(js, fmt.Errorf("planejamento: %w", err))
		return
	}
	steps, err := parsePlan(out, agents)
	if err != nil {
		m.failJob(js, fmt.Errorf("planejamento: %w", err))
		return
	}
	m.updateJob(js, func(j *domain.Job) { j.Steps, j.Status = append([]domain.Step(nil), steps...), domain.JobRunning })

	m.executeSteps(js, steps)

	final := m.snapshotSteps(js)
	var result string
	if len(final) == 1 { // um passo só: nada a consolidar
		if final[0].Status != domain.TaskDone {
			m.failJob(js, fmt.Errorf("passo %s falhou: %s", final[0].ID, final[0].Error))
			return
		}
		result = final[0].Result
	} else {
		anyDone := false
		for _, s := range final {
			anyDone = anyDone || s.Status == domain.TaskDone
		}
		if !anyDone {
			m.failJob(js, fmt.Errorf("todos os passos falharam"))
			return
		}
		if result, err = m.ask(consolidatorRole, consolidationPrompt(js.job.Prompt, final)); err != nil {
			m.failJob(js, fmt.Errorf("consolidação: %w", err))
			return
		}
	}
	end := time.Now().UTC()
	m.updateJob(js, func(j *domain.Job) { j.Status, j.Result, j.DoneAt = domain.JobDone, result, &end })
}

func (m *Manager) snapshotSteps(js *jobState) []domain.Step {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Step(nil), js.job.Steps...)
}

// executeSteps roda os passos respeitando dependências; independentes rodam em paralelo.
func (m *Manager) executeSteps(js *jobState, steps []domain.Step) {
	finished := map[string]chan struct{}{}
	for _, s := range steps {
		finished[s.ID] = make(chan struct{})
	}
	for i, s := range steps {
		go func() {
			defer close(finished[s.ID])
			for _, d := range s.DependsOn {
				<-finished[d]
			}
			m.runStep(js, i, s)
		}()
	}
	for _, s := range steps {
		<-finished[s.ID]
	}
}

func (m *Manager) runStep(js *jobState, idx int, s domain.Step) {
	set := func(f func(*domain.Step)) { m.updateJob(js, func(j *domain.Job) { f(&j.Steps[idx]) }) }
	fail := func(msg string) { set(func(st *domain.Step) { st.Status, st.Error = domain.TaskFailed, msg }) }

	m.mu.Lock()
	results := map[string]string{}
	for _, d := range s.DependsOn {
		for _, o := range js.job.Steps {
			if o.ID != d {
				continue
			}
			if o.Status != domain.TaskDone {
				m.mu.Unlock()
				fail("dependência " + d + " falhou")
				return
			}
			results[d] = o.Result
		}
	}
	agentID := ""
	for id, as := range m.agents {
		if as.agent.Name == s.Agent {
			agentID = id
		}
	}
	m.mu.Unlock()

	if agentID == "" {
		fail("agente " + s.Agent + " não existe mais")
		return
	}
	t, err := m.Submit(agentID, stepPrompt(s, results))
	if err != nil {
		fail(err.Error())
		return
	}
	set(func(st *domain.Step) { st.TaskID, st.Status = t.ID, domain.TaskRunning })
	t, _ = m.Wait(m.baseCtx, t.ID)
	set(func(st *domain.Step) { st.Status, st.Result, st.Error = t.Status, t.Result, t.Error })
}

// Ask faz uma chamada avulsa ao runner (sessão nova, sem ferramentas), p.ex. para resumir uma conversa.
func (m *Manager) Ask(role, prompt string) (string, error) { return m.ask(role, prompt) }

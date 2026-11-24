package manager

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"agent-manager/internal/domain"
	"agent-manager/internal/runner"
)

func TestCreateAndRun(t *testing.T) {
	m := New(context.Background(), runner.Echo{}, time.Second)
	ag, err := m.CreateAgent("pesquisador", "papel", "", "")
	if err != nil {
		t.Fatal(err)
	}
	tk, err := m.Submit(ag.ID, "oi")
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Wait(context.Background(), tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.TaskDone || got.Result != "[pesquisador] oi" {
		t.Fatalf("resultado inesperado: %+v", got)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	m := New(context.Background(), runner.Echo{}, time.Second)
	if _, err := m.CreateAgent("  ", "", "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("esperava ErrInvalid, veio %v", err)
	}
	if _, err := m.Submit("nope", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("esperava ErrNotFound, veio %v", err)
	}
	ag, _ := m.CreateAgent("a", "", "", "")
	if _, err := m.Submit(ag.ID, " "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("esperava ErrInvalid, veio %v", err)
	}
}

// recorder registra a ordem e o flag `first` de cada execução.
type recorder struct {
	mu    sync.Mutex
	calls []bool
	fail  bool
}

func (r *recorder) Run(_ context.Context, _ domain.Agent, _ string, first bool) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, first)
	if r.fail {
		return "", errors.New("boom")
	}
	return "ok", nil
}

func TestFirstFlagAndSerialPerAgent(t *testing.T) {
	rec := &recorder{}
	m := New(context.Background(), rec, time.Second)
	ag, _ := m.CreateAgent("a", "", "", "")
	var ids []string
	for i := 0; i < 3; i++ {
		tk, _ := m.Submit(ag.ID, "p")
		ids = append(ids, tk.ID)
	}
	for _, id := range ids {
		m.Wait(context.Background(), id)
	}
	if len(rec.calls) != 3 || !rec.calls[0] || rec.calls[1] || rec.calls[2] {
		t.Fatalf("flag first incorreto: %v", rec.calls)
	}
}

func TestFailureKeepsFirst(t *testing.T) {
	rec := &recorder{fail: true}
	m := New(context.Background(), rec, time.Second)
	ag, _ := m.CreateAgent("a", "", "", "")
	tk, _ := m.Submit(ag.ID, "p")
	got, _ := m.Wait(context.Background(), tk.ID)
	if got.Status != domain.TaskFailed || got.Error != "boom" {
		t.Fatalf("esperava falha: %+v", got)
	}
	rec.mu.Lock()
	rec.fail = false
	rec.mu.Unlock()
	tk, _ = m.Submit(ag.ID, "p")
	m.Wait(context.Background(), tk.ID)
	if !rec.calls[1] {
		t.Fatalf("após falha na 1ª, a próxima ainda deve ser a primeira: %v", rec.calls)
	}
}

func TestDeleteAgent(t *testing.T) {
	m := New(context.Background(), runner.Echo{}, time.Second)
	ag, _ := m.CreateAgent("a", "", "", "")
	if err := m.DeleteAgent(ag.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.GetAgent(ag.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("agente deveria ter sumido")
	}
}

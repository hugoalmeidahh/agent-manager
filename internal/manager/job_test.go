package manager

import (
	"context"
	"strings"
	"testing"
	"time"

	"agent-manager/internal/domain"
)

// fakeRunner responde como planejador/consolidador (agente "manager") ou como agente comum.
type fakeRunner struct {
	plan string
	fail map[string]bool // agentes que falham
}

func (f fakeRunner) Run(_ context.Context, a domain.Agent, prompt string, _ bool) (string, error) {
	switch {
	case a.Name == "manager" && strings.Contains(a.Role, "planejador"):
		return "```json\n" + f.plan + "\n```", nil
	case a.Name == "manager":
		return "CONSOLIDADO", nil
	case f.fail[a.Name]:
		return "", context.DeadlineExceeded
	}
	return a.Name + ":" + prompt, nil
}

func newJobManager(t *testing.T, plan string, fail ...string) *Manager {
	t.Helper()
	f := fakeRunner{plan: plan, fail: map[string]bool{}}
	for _, n := range fail {
		f.fail[n] = true
	}
	m := New(context.Background(), f, 5*time.Second)
	for _, n := range []string{"a", "b"} {
		if _, err := m.CreateAgent(n, "papel "+n, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func runJob(t *testing.T, m *Manager) domain.Job {
	t.Helper()
	j, err := m.SubmitJob("pedido")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	j, _ = m.WaitJob(ctx, j.ID)
	return j
}

func TestJobParaleloEDependencia(t *testing.T) {
	m := newJobManager(t, `{"steps":[
		{"id":"s1","agent":"a","prompt":"x"},
		{"id":"s2","agent":"b","prompt":"y"},
		{"id":"s3","agent":"a","prompt":"z","depends_on":["s1","s2"]}]}`)
	j := runJob(t, m)
	if j.Status != domain.JobDone || j.Result != "CONSOLIDADO" {
		t.Fatalf("job: %+v", j)
	}
	s3 := j.Steps[2]
	if s3.Status != domain.TaskDone || !strings.Contains(s3.Result, "a:x") || !strings.Contains(s3.Result, "b:y") {
		t.Fatalf("s3 deveria receber resultados de s1 e s2: %+v", s3)
	}
}

func TestJobUmPassoNaoConsolida(t *testing.T) {
	m := newJobManager(t, `{"steps":[{"id":"s1","agent":"a","prompt":"x"}]}`)
	if j := runJob(t, m); j.Status != domain.JobDone || j.Result != "a:x" {
		t.Fatalf("job: %+v", j)
	}
}

func TestJobFalhaPropagaParaDependentes(t *testing.T) {
	m := newJobManager(t, `{"steps":[
		{"id":"s1","agent":"a","prompt":"x"},
		{"id":"s2","agent":"b","prompt":"y","depends_on":["s1"]}]}`, "a")
	j := runJob(t, m)
	if j.Status != domain.JobFailed || j.Steps[1].Error == "" {
		t.Fatalf("esperava falha total: %+v", j)
	}
}

func TestPlanoInvalido(t *testing.T) {
	for name, plan := range map[string]string{
		"agente inexistente": `{"steps":[{"id":"s1","agent":"zzz","prompt":"x"}]}`,
		"ciclo":              `{"steps":[{"id":"s1","agent":"a","prompt":"x","depends_on":["s2"]},{"id":"s2","agent":"a","prompt":"y","depends_on":["s1"]}]}`,
		"dep inexistente":    `{"steps":[{"id":"s1","agent":"a","prompt":"x","depends_on":["q"]}]}`,
		"sem json":           `nada`,
		"vazio":              `{"steps":[]}`,
	} {
		j := runJob(t, newJobManager(t, plan))
		if j.Status != domain.JobFailed || !strings.Contains(j.Error, "planejamento") {
			t.Errorf("%s: esperava falha de planejamento: %+v", name, j)
		}
	}
}

func TestSubmitJobValidacao(t *testing.T) {
	m := New(context.Background(), fakeRunner{}, time.Second)
	if _, err := m.SubmitJob("x"); err == nil {
		t.Fatal("sem agentes deveria falhar")
	}
	if _, err := m.SubmitJob(" "); err == nil {
		t.Fatal("prompt vazio deveria falhar")
	}
}

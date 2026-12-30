package chat

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agent-manager/internal/domain"
)

type fakeEngine struct{ prompts []string }

func (f *fakeEngine) SubmitJob(p string) (domain.Job, error) {
	f.prompts = append(f.prompts, p)
	return domain.Job{ID: "jb_1", Steps: []domain.Step{{Agent: "revisor"}}}, nil
}
func (f *fakeEngine) WaitJob(_ context.Context, id string) (domain.Job, error) {
	return domain.Job{ID: id, Status: domain.JobDone, Result: "resposta", Steps: []domain.Step{{Agent: "revisor"}}}, nil
}
func (f *fakeEngine) Ask(_, _ string) (string, error) {
	return `{"title":"Revisão de código","summary":"Pediu revisão do parser.","topics":["Parser","revisão"]}`, nil
}

func waitIdle(t *testing.T, s *Service, id string) Conversation {
	t.Helper()
	for i := 0; i < 200; i++ {
		c, _ := s.Get(id)
		if !c.Busy && c.Summary != "" {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout")
	return Conversation{}
}

func TestSendPersistsMarkdownMemoryAndGraph(t *testing.T) {
	dir := t.TempDir()
	eng := &fakeEngine{}
	s, _ := New(context.Background(), eng, dir)
	c, err := s.Send("", "revise o parser")
	if err != nil {
		t.Fatal(err)
	}
	c = waitIdle(t, s, c.ID)
	if len(c.Messages) != 2 || c.Messages[1].Text != "resposta" || c.Agents[0] != "revisor" {
		t.Fatalf("conversa: %+v", c)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "conversations", c.ID+".md"))
	if !strings.Contains(string(md), "revise o parser") || !strings.Contains(string(md), "## Manager") {
		t.Fatalf("md:\n%s", md)
	}
	time.Sleep(50 * time.Millisecond)
	if !strings.Contains(s.Memory(), "Pediu revisão do parser") {
		t.Fatalf("memória: %q", s.Memory())
	}
	nodes, edges := s.Graph()
	if len(nodes) != 4 || len(edges) != 3 { // conversa + 2 tópicos + 1 agente
		t.Fatalf("grafo: %d nós, %d arestas", len(nodes), len(edges))
	}
	// 2ª conversa recebe a memória da 1ª no prompt
	c2, _ := s.Send("", "outra coisa")
	waitIdle(t, s, c2.ID)
	if !strings.Contains(eng.prompts[1], "Pediu revisão do parser") {
		t.Fatalf("prompt sem memória: %s", eng.prompts[1])
	}
	// reabre do disco
	s2, _ := New(context.Background(), eng, dir)
	if got, err := s2.Get(c.ID); err != nil || len(got.Messages) != 2 {
		t.Fatalf("reload: %v %+v", err, got)
	}
}

func TestSendValidation(t *testing.T) {
	s, _ := New(context.Background(), &fakeEngine{}, t.TempDir())
	if _, err := s.Send("", "  "); err == nil {
		t.Fatal("mensagem vazia deveria falhar")
	}
	if _, err := s.Send("nao-existe", "oi"); err == nil {
		t.Fatal("conversa inexistente deveria falhar")
	}
}

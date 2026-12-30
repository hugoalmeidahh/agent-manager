// Package chat guarda as conversas em disco (JSON + um .md legível por conversa),
// mantém uma memória resumida entre sessões e monta o grafo conversas↔tópicos↔agentes.
package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"agent-manager/internal/domain"
	"agent-manager/internal/manager"
)

// Engine é o que o chat precisa do manager.
type Engine interface {
	SubmitJob(prompt string) (domain.Job, error)
	WaitJob(ctx context.Context, id string) (domain.Job, error)
	Ask(role, prompt string) (string, error)
}

type Message struct {
	Role  string    `json:"role"` // user | assistant
	Text  string    `json:"text"`
	At    time.Time `json:"at"`
	JobID string    `json:"job_id,omitempty"`
}

type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary,omitempty"`
	Topics    []string  `json:"topics,omitempty"`
	Agents    []string  `json:"agents,omitempty"`
	Busy      bool      `json:"busy"`
	Messages  []Message `json:"messages,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Service struct {
	eng Engine
	ctx context.Context
	dir string // <data>/conversations
	mem string // <data>/memory.md

	mu    sync.Mutex
	convs map[string]*Conversation
}

// New carrega as conversas já salvas em dataDir.
func New(ctx context.Context, eng Engine, dataDir string) (*Service, error) {
	s := &Service{eng: eng, ctx: ctx, dir: filepath.Join(dataDir, "conversations"),
		mem: filepath.Join(dataDir, "memory.md"), convs: map[string]*Conversation{}}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, err
	}
	files, _ := filepath.Glob(filepath.Join(s.dir, "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var c Conversation
		if json.Unmarshal(b, &c) == nil && c.ID != "" {
			c.Busy = false // processo anterior pode ter caído no meio
			s.convs[c.ID] = &c
		}
	}
	return s, nil
}

func (s *Service) List() []Conversation {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Conversation{}
	for _, c := range s.convs {
		v := *c
		v.Messages = nil
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Service) Get(id string) (Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.convs[id]
	if !ok {
		return Conversation{}, manager.ErrNotFound
	}
	v := *c
	v.Messages = append([]Message(nil), c.Messages...)
	return v, nil
}

func (s *Service) Delete(id string) error {
	s.mu.Lock()
	_, ok := s.convs[id]
	delete(s.convs, id)
	s.mu.Unlock()
	if !ok {
		return manager.ErrNotFound
	}
	_ = os.Remove(filepath.Join(s.dir, id+".json"))
	_ = os.Remove(filepath.Join(s.dir, id+".md"))
	s.writeMemory()
	return nil
}

// Send registra a mensagem e processa a resposta em segundo plano (consulte via Get até Busy=false).
// convID vazio cria uma conversa nova.
func (s *Service) Send(convID, text string) (Conversation, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Conversation{}, fmt.Errorf("%w: message é obrigatório", manager.ErrInvalid)
	}
	now := time.Now().UTC()
	s.mu.Lock()
	c, ok := s.convs[convID]
	if convID != "" && !ok {
		s.mu.Unlock()
		return Conversation{}, manager.ErrNotFound
	}
	if !ok {
		c = &Conversation{ID: newID(), Title: truncate(oneLine(text), 60), CreatedAt: now}
		s.convs[c.ID] = c
	}
	if c.Busy {
		s.mu.Unlock()
		return Conversation{}, fmt.Errorf("%w: a conversa ainda está respondendo", manager.ErrInvalid)
	}
	prompt := s.buildPrompt(c, text)
	c.Messages = append(c.Messages, Message{Role: "user", Text: text, At: now})
	c.Busy, c.UpdatedAt = true, now
	s.saveLocked(c)
	v := *c
	s.mu.Unlock()
	go s.answer(c.ID, prompt)
	return v, nil
}

func (s *Service) answer(id, prompt string) {
	reply, jobID, agents := "", "", []string(nil)
	job, err := s.eng.SubmitJob(prompt)
	if err == nil {
		jobID = job.ID
		job, _ = s.eng.WaitJob(s.ctx, job.ID)
		if job.Status == domain.JobDone {
			reply = job.Result
		} else {
			err = errors.New(job.Error)
		}
		for _, st := range job.Steps {
			agents = append(agents, st.Agent)
		}
	}
	if err != nil {
		reply = "⚠️ Não consegui responder: " + err.Error()
	}
	s.mu.Lock()
	c := s.convs[id]
	if c == nil {
		s.mu.Unlock()
		return
	}
	c.Messages = append(c.Messages, Message{Role: "assistant", Text: reply, At: time.Now().UTC(), JobID: jobID})
	c.Agents = union(c.Agents, agents)
	c.Busy, c.UpdatedAt = false, time.Now().UTC()
	s.saveLocked(c)
	snap := *c
	snap.Messages = append([]Message(nil), c.Messages...)
	s.mu.Unlock()

	s.summarize(snap) // resumo + tópicos (memória); falha não derruba nada
}

const summarizerRole = `Você resume conversas para uma memória de longo prazo. Responda APENAS com JSON: {"title":"<até 60 caracteres>","summary":"<até 3 frases, o que foi pedido, decidido e ficou pendente>","topics":["<3 a 6 tópicos curtos em minúsculas>"]}`

func (s *Service) summarize(c Conversation) {
	var title, summary string
	var topics []string
	out, err := s.eng.Ask(summarizerRole, transcript(c.Messages, 6000))
	if err == nil {
		i, j := strings.Index(out, "{"), strings.LastIndex(out, "}")
		var r struct {
			Title, Summary string
			Topics         []string
		}
		if i >= 0 && j > i && json.Unmarshal([]byte(out[i:j+1]), &r) == nil {
			title, summary, topics = r.Title, r.Summary, r.Topics
		}
	}
	if summary == "" { // fallback sem IA
		summary, topics = truncate(oneLine(c.Messages[0].Text), 200), keywords(c.Messages, 5)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.convs[c.ID]
	if cur == nil {
		return
	}
	if title != "" && len(cur.Messages) <= 2 {
		cur.Title = truncate(oneLine(title), 60)
	}
	cur.Summary, cur.Topics = summary, normTopics(topics)
	s.saveLocked(cur)
}

// buildPrompt injeta memória (resumos de outras conversas) e o histórico recente. Chamar com s.mu preso.
func (s *Service) buildPrompt(c *Conversation, text string) string {
	var b strings.Builder
	if m := s.memoryLocked(c.ID, 8); m != "" {
		b.WriteString("Memória de conversas anteriores (contexto, não é pedido):\n" + m + "\n")
	}
	if len(c.Messages) > 0 {
		b.WriteString("Histórico recente desta conversa:\n" + transcript(c.Messages, 4000) + "\n")
	}
	b.WriteString("Mensagem atual do usuário:\n" + text)
	return b.String()
}

func (s *Service) memoryLocked(skip string, n int) string {
	list := make([]*Conversation, 0, len(s.convs))
	for _, c := range s.convs {
		if c.ID != skip && c.Summary != "" {
			list = append(list, c)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UpdatedAt.After(list[j].UpdatedAt) })
	if len(list) > n {
		list = list[:n]
	}
	var b strings.Builder
	for _, c := range list {
		fmt.Fprintf(&b, "- %s: %s [%s]\n", c.Title, c.Summary, strings.Join(c.Topics, ", "))
	}
	return b.String()
}

// Memory devolve o conteúdo de memory.md.
func (s *Service) Memory() string {
	b, _ := os.ReadFile(s.mem)
	return string(b)
}

func (s *Service) writeMemory() {
	s.mu.Lock()
	body := s.memoryLocked("", 1000)
	s.mu.Unlock()
	_ = os.WriteFile(s.mem, []byte("# Memória do agent-manager\n\nResumo das conversas (mais recentes primeiro). Gerado automaticamente.\n\n"+body), 0o644)
}

func (s *Service) saveLocked(c *Conversation) {
	if b, err := json.MarshalIndent(c, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(s.dir, c.ID+".json"), b, 0o644)
	}
	_ = os.WriteFile(filepath.Join(s.dir, c.ID+".md"), []byte(markdown(c)), 0o644)
	go s.writeMemory()
}

func markdown(c *Conversation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: %s\ntitle: %q\ncreated: %s\nupdated: %s\ntopics: [%s]\nagents: [%s]\n---\n\n# %s\n\n",
		c.ID, c.Title, c.CreatedAt.Format(time.RFC3339), c.UpdatedAt.Format(time.RFC3339),
		strings.Join(c.Topics, ", "), strings.Join(c.Agents, ", "), c.Title)
	if c.Summary != "" {
		b.WriteString("> " + c.Summary + "\n\n")
	}
	for _, m := range c.Messages {
		who := "Você"
		if m.Role == "assistant" {
			who = "Manager"
		}
		fmt.Fprintf(&b, "## %s · %s\n\n%s\n\n", who, m.At.Local().Format("02/01/2006 15:04"), m.Text)
	}
	return b.String()
}

type Node struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Type  string `json:"type"` // conversation | topic | agent
}
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Graph liga conversas aos seus tópicos e aos agentes que participaram.
func (s *Service) Graph() (nodes []Node, edges []Edge) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	add := func(n Node) {
		if !seen[n.ID] {
			seen[n.ID] = true
			nodes = append(nodes, n)
		}
	}
	nodes, edges = []Node{}, []Edge{}
	for _, c := range s.convs {
		add(Node{"c:" + c.ID, c.Title, "conversation"})
		for _, t := range c.Topics {
			add(Node{"t:" + t, t, "topic"})
			edges = append(edges, Edge{"c:" + c.ID, "t:" + t})
		}
		for _, a := range c.Agents {
			add(Node{"a:" + a, a, "agent"})
			edges = append(edges, Edge{"c:" + c.ID, "a:" + a})
		}
	}
	return
}

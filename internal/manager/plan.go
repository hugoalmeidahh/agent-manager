package manager

import (
	"encoding/json"
	"fmt"
	"strings"

	"agent-manager/internal/domain"
)

const maxSteps = 8

const plannerRole = `Você é o planejador de um manager de agentes. Decomponha o pedido do usuário em subtarefas e atribua cada uma a UM dos agentes disponíveis.
Responda APENAS com JSON, sem texto extra, no formato:
{"steps":[{"id":"s1","agent":"<nome do agente>","prompt":"<instrução completa e autocontida>","depends_on":[]}]}
Regras: use só agentes da lista; ids únicos; depends_on lista ids de passos cujo resultado este passo precisa (será anexado ao prompt); passos independentes devem ficar sem dependência entre si, para rodarem em paralelo; no máximo %d passos; se uma tarefa simples basta, use um único passo.`

const consolidatorRole = `Você consolida resultados de subtarefas executadas por agentes numa única resposta final ao pedido original. Seja direto, integre os resultados sem repeti-los e aponte falhas ou lacunas se houver.`

func plannerPrompt(request string, agents []domain.Agent) string {
	var b strings.Builder
	b.WriteString("Agentes disponíveis:\n")
	for _, a := range agents {
		d := a.Description
		if d == "" {
			d = a.Role
		}
		fmt.Fprintf(&b, "- %s: %s\n", a.Name, oneLine(d))
	}
	b.WriteString("\nPedido do usuário:\n" + request)
	return b.String()
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

// parsePlan extrai e valida o plano devolvido pelo planejador.
func parsePlan(out string, agents []domain.Agent) ([]domain.Step, error) {
	i, j := strings.Index(out, "{"), strings.LastIndex(out, "}")
	if i < 0 || j < i {
		return nil, fmt.Errorf("%w: planejador não devolveu JSON", ErrInvalid)
	}
	var p struct {
		Steps []domain.Step `json:"steps"`
	}
	if err := json.Unmarshal([]byte(out[i:j+1]), &p); err != nil {
		return nil, fmt.Errorf("%w: plano inválido: %v", ErrInvalid, err)
	}
	if err := validatePlan(p.Steps, agents); err != nil {
		return nil, err
	}
	for k := range p.Steps {
		p.Steps[k].Status = domain.TaskQueued
	}
	return p.Steps, nil
}

func validatePlan(steps []domain.Step, agents []domain.Agent) error {
	if len(steps) == 0 || len(steps) > maxSteps {
		return fmt.Errorf("%w: plano deve ter de 1 a %d passos (veio %d)", ErrInvalid, maxSteps, len(steps))
	}
	names := map[string]bool{}
	for _, a := range agents {
		names[a.Name] = true
	}
	ids := map[string]bool{}
	for _, s := range steps {
		switch {
		case s.ID == "" || ids[s.ID]:
			return fmt.Errorf("%w: id de passo vazio ou repetido (%q)", ErrInvalid, s.ID)
		case !names[s.Agent]:
			return fmt.Errorf("%w: passo %s usa agente inexistente %q", ErrInvalid, s.ID, s.Agent)
		case strings.TrimSpace(s.Prompt) == "":
			return fmt.Errorf("%w: passo %s sem prompt", ErrInvalid, s.ID)
		}
		ids[s.ID] = true
	}
	deps := map[string][]string{}
	for _, s := range steps {
		for _, d := range s.DependsOn {
			if !ids[d] {
				return fmt.Errorf("%w: passo %s depende de %q, que não existe", ErrInvalid, s.ID, d)
			}
		}
		deps[s.ID] = s.DependsOn
	}
	// ciclos: remove repetidamente passos sem dependências pendentes.
	done := map[string]bool{}
	for progress := true; progress; {
		progress = false
		for id, ds := range deps {
			if done[id] {
				continue
			}
			ok := true
			for _, d := range ds {
				ok = ok && done[d]
			}
			if ok {
				done[id], progress = true, true
			}
		}
	}
	if len(done) != len(steps) {
		return fmt.Errorf("%w: plano tem dependência circular", ErrInvalid)
	}
	return nil
}

// stepPrompt anexa ao prompt do passo o resultado das dependências.
func stepPrompt(s domain.Step, results map[string]string) string {
	if len(s.DependsOn) == 0 {
		return s.Prompt
	}
	var b strings.Builder
	b.WriteString(s.Prompt + "\n\nResultados de passos anteriores:\n")
	for _, d := range s.DependsOn {
		fmt.Fprintf(&b, "\n### %s\n%s\n", d, results[d])
	}
	return b.String()
}

func consolidationPrompt(request string, steps []domain.Step) string {
	var b strings.Builder
	b.WriteString("Pedido original:\n" + request + "\n\nResultados dos passos:\n")
	for _, s := range steps {
		fmt.Fprintf(&b, "\n### %s (agente %s) — %s\n", s.ID, s.Agent, s.Status)
		if s.Status == domain.TaskDone {
			b.WriteString(s.Result + "\n")
		} else {
			b.WriteString("FALHOU: " + s.Error + "\n")
		}
	}
	return b.String()
}

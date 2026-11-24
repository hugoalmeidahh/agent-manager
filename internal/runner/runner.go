// Package runner executa um agente: recebe um prompt e devolve a resposta.
package runner

import (
	"context"

	"agent-manager/internal/domain"
)

// Runner é o motor de um agente. `first` indica a primeira mensagem da sessão.
type Runner interface {
	Run(ctx context.Context, a domain.Agent, prompt string, first bool) (string, error)
}

// Echo devolve o prompt com o papel do agente; serve para testes e demonstração sem IA.
type Echo struct{}

func (Echo) Run(_ context.Context, a domain.Agent, prompt string, _ bool) (string, error) {
	return "[" + a.Name + "] " + prompt, nil
}

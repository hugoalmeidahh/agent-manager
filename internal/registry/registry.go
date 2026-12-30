// Package registry carrega as definições de agentes de arquivos agents/*.md.
//
// Formato: front matter simples (chave: valor) entre linhas "---", seguido do prompt:
//
//	---
//	name: revisor
//	description: Revisa código criticamente
//	model: sonnet            # opcional
//	tools: Read, Grep, Glob  # opcional; vazio = padrão do runner
//	dir: /caminho            # opcional
//	---
//	Você é um revisor...
package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"agent-manager/internal/domain"
)

// Load lê todos os *.md de dir. Diretório inexistente não é erro (devolve vazio).
func Load(dir string) ([]domain.Agent, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var out []domain.Agent
	seen := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		a, err := Parse(string(b))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		if prev, dup := seen[a.Name]; dup {
			return nil, fmt.Errorf("%s: nome %q já definido em %s", filepath.Base(f), a.Name, prev)
		}
		seen[a.Name] = filepath.Base(f)
		out = append(out, a)
	}
	return out, nil
}

// Parse converte o conteúdo de um arquivo de agente em domain.Agent (sem ID/sessão).
func Parse(src string) (domain.Agent, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	rest, ok := strings.CutPrefix(src, "---\n")
	if !ok {
		return domain.Agent{}, fmt.Errorf("front matter ausente (esperado '---' na primeira linha)")
	}
	head, body, ok := strings.Cut(rest, "\n---")
	if !ok {
		return domain.Agent{}, fmt.Errorf("front matter não fechado")
	}
	body = strings.TrimPrefix(body, "\n")

	var a domain.Agent
	for _, line := range strings.Split(head, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return domain.Agent{}, fmt.Errorf("linha inválida no front matter: %q", line)
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch k {
		case "name":
			a.Name = v
		case "description":
			a.Description = v
		case "model":
			a.Model = v
		case "dir":
			a.Dir = v
		case "tools":
			for _, t := range strings.Split(v, ",") {
				if t = strings.TrimSpace(t); t != "" {
					a.Tools = append(a.Tools, t)
				}
			}
		default:
			return domain.Agent{}, fmt.Errorf("chave desconhecida no front matter: %q", k)
		}
	}
	if a.Name == "" {
		return domain.Agent{}, fmt.Errorf("name é obrigatório")
	}
	a.Role = strings.TrimSpace(body)
	return a, nil
}

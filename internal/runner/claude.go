package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"agent-manager/internal/domain"
)

// Claude executa o agente como um subprocesso `claude -p`, mantendo a sessão entre mensagens.
type Claude struct {
	Bin            string // padrão: "claude"
	DefaultModel   string
	PermissionMode string // ex.: "acceptEdits"; vazio = padrão do CLI
}

type claudeResult struct {
	Result  string `json:"result"`
	IsError bool   `json:"is_error"`
}

func (c Claude) Run(ctx context.Context, a domain.Agent, prompt string, first bool) (string, error) {
	bin := c.Bin
	if bin == "" {
		bin = "claude"
	}
	args := []string{"-p", "--output-format", "json"}
	if first {
		args = append(args, "--session-id", a.SessionID)
		if a.Role != "" {
			args = append(args, "--append-system-prompt", a.Role)
		}
	} else {
		args = append(args, "--resume", a.SessionID)
	}
	model := a.Model
	if model == "" {
		model = c.DefaultModel
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if c.PermissionMode != "" {
		args = append(args, "--permission-mode", c.PermissionMode)
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = a.Dir
	cmd.Stdin = strings.NewReader(prompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("claude: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var res claudeResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return "", fmt.Errorf("claude: saída inválida: %w", err)
	}
	if res.IsError {
		return "", errors.New(res.Result)
	}
	return res.Result, nil
}

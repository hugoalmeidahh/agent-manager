package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"agent-manager/internal/domain"
)

// Claude executa o agente como um subprocesso `claude -p`, mantendo a sessão entre mensagens.
type Claude struct {
	Bin            string // padrão: "claude"
	DefaultModel   string
	PermissionMode string // ex.: "acceptEdits"; vazio = padrão do CLI
}

// Detect localiza o binário do Claude Code CLI e confirma que ele executa (`--version`).
// Devolve o caminho resolvido e a versão. bin vazio = "claude" no PATH.
func Detect(bin string) (path, version string, err error) {
	if bin == "" {
		bin = "claude"
	}
	path, err = exec.LookPath(bin)
	if err != nil {
		return "", "", fmt.Errorf("claude CLI não encontrado (%q): %w", bin, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", "", fmt.Errorf("claude CLI em %s não executou: %w", path, err)
	}
	return path, strings.TrimSpace(string(out)), nil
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
	if len(a.Tools) > 0 {
		args = append(args, "--allowedTools", strings.Join(a.Tools, ","))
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

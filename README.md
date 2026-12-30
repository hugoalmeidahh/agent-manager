# agent-manager

Manager próprio de agentes em Go. Cria agentes, entrega tarefas e devolve o retorno. Visão em `../../docs/00-visao-geral.md`.

## Rodar
```bash
go build -o bin/agent-manager ./cmd/agent-manager
./bin/agent-manager                 # runner=auto: usa o CLI `claude` se existir, senão echo
# UI de chat: http://127.0.0.1:4790/
./bin/agent-manager -runner echo    # sem IA, para testar
go test -race ./...
```
Agentes também podem ser definidos em `agents/*.md` (ver `internal/registry`); `tools` vira `--allowedTools` no runner claude.
Flags: `-data` (data), `-agents` (agents), `-addr` (127.0.0.1:4790), `-runner` auto|claude|echo, `-claude-bin`, `-model` (sonnet), `-permission-mode`, `-task-timeout` (10m).

## API
| Método | Rota | O que faz |
|---|---|---|
| POST | `/agents` | cria agente `{name, role, model?, dir?}` |
| GET | `/agents`, `/agents/{id}` | lista / consulta |
| DELETE | `/agents/{id}` | remove |
| POST | `/agents/{id}/tasks[?wait=<seg>]` | envia `{prompt}`; com `wait` já devolve o resultado |
| POST | `/jobs[?wait=<seg>]` | envia `{prompt}`; o manager planeja, delega aos agentes e consolida |
| GET | `/jobs`, `/jobs/{id}` | consulta jobs (plano, passos, resultado) |
| POST | `/chat` | `{conversation_id?, message}` → grava a mensagem e responde em segundo plano (consulte `/conversations/{id}` até `busy=false`) |
| GET | `/conversations`, `/conversations/{id}` | histórico; DELETE remove |
| GET | `/graph`, `/memory` | grafo conversas↔tópicos↔agentes; memory.md |
| GET | `/tasks[?agent=<id>]`, `/tasks/{id}` | consulta tarefas e retornos |

Exemplo:
```bash
curl -XPOST localhost:4790/agents -d '{"name":"revisor","role":"Revise criticamente."}'
curl -XPOST "localhost:4790/agents/<id>/tasks?wait=120" -d '{"prompt":"Revise isto..."}'
```

## Estrutura
- `internal/domain` — Agent e Task.
- `internal/registry` — carrega `agents/*.md`.
- `internal/runner` — `Runner` (interface), `Claude` (subprocesso `claude -p`, sessão mantida por agente) e `Echo`.
- `internal/manager` — cria agentes e executa tarefas (assíncronas; uma por vez por agente); `job.go`/`plan.go`: planejar, delegar, consolidar.
- `internal/httpapi` — API HTTP/JSON.
- `cmd/agent-manager` — servidor.

## Chat, memória e avatar
- UI em `/` (embutida no binário, sem dependências): sidebar (menu no topo, histórico no meio), chat, grafo e agentes.
- Cada conversa vira `data/conversations/<id>.md` (+ `.json`); `data/memory.md` junta o resumo e os tópicos de todas. Os resumos mais recentes entram no prompt das conversas novas. Resumo/tópicos vêm de 1 chamada extra ao runner por resposta (fallback sem IA: palavras mais frequentes).
- Avatar (orb animado) com voz via Web Speech API do navegador (Chrome/Edge): **Ctrl+Espaço** fala, **Esc** para, ou marque "Sempre ouvindo" e diga "Jarvis, …". Respostas em voz via speechSynthesis.

## Limitações atuais
Agentes e jobs só em memória (some ao reiniciar; conversas persistem em `data/`), sem autenticação (escuta só em loopback; recusa POST/DELETE de outra origem e `Host` com nome de domínio), sem streaming de progresso.

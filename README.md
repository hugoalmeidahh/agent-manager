# agent-manager

Manager próprio de agentes em Go. Cria agentes, entrega tarefas e devolve o retorno. Visão em `../../docs/00-visao-geral.md`.

## Rodar
```bash
go build -o bin/agent-manager ./cmd/agent-manager
./bin/agent-manager                 # runner=claude (usa o CLI `claude` logado)
./bin/agent-manager -runner echo    # sem IA, para testar
go test -race ./...
```
Flags: `-addr` (127.0.0.1:4790), `-runner` claude|echo, `-model` (sonnet), `-permission-mode`, `-task-timeout` (10m).

## API
| Método | Rota | O que faz |
|---|---|---|
| POST | `/agents` | cria agente `{name, role, model?, dir?}` |
| GET | `/agents`, `/agents/{id}` | lista / consulta |
| DELETE | `/agents/{id}` | remove |
| POST | `/agents/{id}/tasks[?wait=<seg>]` | envia `{prompt}`; com `wait` já devolve o resultado |
| GET | `/tasks[?agent=<id>]`, `/tasks/{id}` | consulta tarefas e retornos |

Exemplo:
```bash
curl -XPOST localhost:4790/agents -d '{"name":"revisor","role":"Revise criticamente."}'
curl -XPOST "localhost:4790/agents/<id>/tasks?wait=120" -d '{"prompt":"Revise isto..."}'
```

## Estrutura
- `internal/domain` — Agent e Task.
- `internal/runner` — `Runner` (interface), `Claude` (subprocesso `claude -p`, sessão mantida por agente) e `Echo`.
- `internal/manager` — cria agentes e executa tarefas (assíncronas; uma por vez por agente).
- `internal/httpapi` — API HTTP/JSON.
- `cmd/agent-manager` — servidor.

## Limitações atuais
Estado só em memória (some ao reiniciar), sem autenticação (escuta só em loopback), sem streaming de progresso.

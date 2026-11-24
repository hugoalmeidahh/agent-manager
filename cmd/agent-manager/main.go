package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"agent-manager/internal/httpapi"
	"agent-manager/internal/manager"
	"agent-manager/internal/runner"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4790", "endereço do servidor")
	engine := flag.String("runner", "claude", "motor dos agentes: claude | echo")
	model := flag.String("model", "sonnet", "modelo padrão (runner claude)")
	perm := flag.String("permission-mode", "", "permission mode do claude (ex.: acceptEdits)")
	timeout := flag.Duration("task-timeout", 10*time.Minute, "tempo máximo por tarefa")
	flag.Parse()

	var r runner.Runner
	switch *engine {
	case "claude":
		r = runner.Claude{DefaultModel: *model, PermissionMode: *perm}
	case "echo":
		r = runner.Echo{}
	default:
		log.Fatalf("runner desconhecido: %q", *engine)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{Addr: *addr, Handler: httpapi.New(manager.New(ctx, r, *timeout))}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	log.Printf("agent-manager em http://%s (runner=%s)", *addr, *engine)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

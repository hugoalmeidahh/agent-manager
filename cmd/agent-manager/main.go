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

	"agent-manager/internal/chat"
	"agent-manager/internal/httpapi"
	"agent-manager/internal/manager"
	"agent-manager/internal/registry"
	"agent-manager/internal/runner"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4790", "endereço do servidor")
	engine := flag.String("runner", "auto", "motor dos agentes: auto | claude | echo (auto = claude se estiver instalado, senão echo)")
	claudeBin := flag.String("claude-bin", "", "caminho do claude CLI (padrão: \"claude\" no PATH)")
	model := flag.String("model", "sonnet", "modelo padrão (runner claude)")
	perm := flag.String("permission-mode", "", "permission mode do claude (ex.: acceptEdits)")
	timeout := flag.Duration("task-timeout", 10*time.Minute, "tempo máximo por tarefa")
	agentsDir := flag.String("agents", "agents", "diretório com as definições de agentes (*.md)")
	dataDir := flag.String("data", "data", "pasta local das conversas (.json/.md) e da memória")
	flag.Parse()

	var r runner.Runner
	if *engine == "auto" {
		if _, _, err := runner.Detect(*claudeBin); err != nil {
			log.Printf("auto: %v; usando runner echo", err)
			*engine = "echo"
		} else {
			*engine = "claude"
		}
	}
	switch *engine {
	case "claude":
		path, ver, err := runner.Detect(*claudeBin)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("claude CLI: %s (%s)", path, ver)
		r = runner.Claude{Bin: path, DefaultModel: *model, PermissionMode: *perm}
	case "echo":
		r = runner.Echo{}
	default:
		log.Fatalf("runner desconhecido: %q", *engine)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mgr := manager.New(ctx, r, *timeout)
	defs, err := registry.Load(*agentsDir)
	if err != nil {
		log.Fatalf("registry: %v", err)
	}
	for _, d := range defs {
		if _, err := mgr.AddAgent(d); err != nil {
			log.Fatalf("registry: %v", err)
		}
	}
	log.Printf("%d agente(s) carregado(s) de %s", len(defs), *agentsDir)

	cs, err := chat.New(ctx, mgr, *dataDir)
	if err != nil {
		log.Fatalf("chat: %v", err)
	}
	srv := &http.Server{Addr: *addr, Handler: httpapi.New(mgr, cs)}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	log.Printf("agent-manager em http://%s (runner=%s, dados em %s)", *addr, *engine, *dataDir)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

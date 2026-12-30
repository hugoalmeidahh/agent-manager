// Package httpapi expõe o manager por HTTP/JSON.
package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"agent-manager/internal/chat"
	"agent-manager/internal/manager"
)

//go:embed web
var webFS embed.FS

type API struct {
	m *manager.Manager
	c *chat.Service
}

// New monta as rotas. Com um chat.Service, habilita também a UI (/) e as rotas de conversas.
func New(m *manager.Manager, cs ...*chat.Service) http.Handler {
	a := &API{m: m}
	mux := http.NewServeMux()
	if len(cs) > 0 {
		a.c = cs[0]
		mux.Handle("GET /{$}", http.RedirectHandler("/ui/", http.StatusFound))
		mux.Handle("GET /ui/", http.StripPrefix("/ui/", http.FileServerFS(mustSub())))
		mux.HandleFunc("POST /chat", a.chatSend)
		mux.HandleFunc("GET /conversations", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, a.c.List()) })
		mux.HandleFunc("GET /conversations/{id}", a.getConv)
		mux.HandleFunc("DELETE /conversations/{id}", a.deleteConv)
		mux.HandleFunc("GET /graph", a.graph)
		mux.HandleFunc("GET /memory", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			_, _ = w.Write([]byte(a.c.Memory()))
		})
	}
	mux.HandleFunc("POST /agents", a.createAgent)
	mux.HandleFunc("GET /agents", a.listAgents)
	mux.HandleFunc("GET /agents/{id}", a.getAgent)
	mux.HandleFunc("DELETE /agents/{id}", a.deleteAgent)
	mux.HandleFunc("POST /agents/{id}/tasks", a.submit)
	mux.HandleFunc("GET /tasks", a.listTasks)
	mux.HandleFunc("GET /tasks/{id}", a.getTask)
	mux.HandleFunc("POST /jobs", a.submitJob)
	mux.HandleFunc("GET /jobs", a.listJobs)
	mux.HandleFunc("GET /jobs/{id}", a.getJob)
	return protect(mux)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, manager.ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, manager.ErrInvalid):
		code = http.StatusBadRequest
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
		return false
	}
	return true
}

func (a *API) createAgent(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Role, Model, Dir string }
	if !decode(w, r, &in) {
		return
	}
	ag, err := a.m.CreateAgent(in.Name, in.Role, in.Model, in.Dir)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ag)
}

func (a *API) listAgents(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.m.ListAgents())
}

func (a *API) getAgent(w http.ResponseWriter, r *http.Request) {
	ag, err := a.m.GetAgent(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ag)
}

func (a *API) deleteAgent(w http.ResponseWriter, r *http.Request) {
	if err := a.m.DeleteAgent(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// submit aceita ?wait=<segundos> para esperar o retorno na mesma chamada.
func (a *API) submit(w http.ResponseWriter, r *http.Request) {
	var in struct{ Prompt string }
	if !decode(w, r, &in) {
		return
	}
	t, err := a.m.Submit(r.PathValue("id"), in.Prompt)
	if err != nil {
		fail(w, err)
		return
	}
	if d, err := time.ParseDuration(r.URL.Query().Get("wait") + "s"); err == nil && d > 0 {
		ctx, cancel := contextWithTimeout(r, d)
		defer cancel()
		if t2, err := a.m.Wait(ctx, t.ID); err == nil {
			t = t2
		}
		writeJSON(w, http.StatusOK, t)
		return
	}
	writeJSON(w, http.StatusAccepted, t)
}

func (a *API) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.m.ListTasks(r.URL.Query().Get("agent")))
}

func (a *API) getTask(w http.ResponseWriter, r *http.Request) {
	t, err := a.m.GetTask(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// submitJob aceita ?wait=<segundos> para esperar o resultado consolidado.
func (a *API) submitJob(w http.ResponseWriter, r *http.Request) {
	var in struct{ Prompt string }
	if !decode(w, r, &in) {
		return
	}
	j, err := a.m.SubmitJob(in.Prompt)
	if err != nil {
		fail(w, err)
		return
	}
	if d, err := time.ParseDuration(r.URL.Query().Get("wait") + "s"); err == nil && d > 0 {
		ctx, cancel := contextWithTimeout(r, d)
		defer cancel()
		if j2, err := a.m.WaitJob(ctx, j.ID); err == nil {
			j = j2
		}
		writeJSON(w, http.StatusOK, j)
		return
	}
	writeJSON(w, http.StatusAccepted, j)
}

func (a *API) listJobs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.m.ListJobs())
}

func (a *API) getJob(w http.ResponseWriter, r *http.Request) {
	j, err := a.m.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func mustSub() fs.FS {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	return sub
}

func (a *API) chatSend(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ConversationID string `json:"conversation_id"`
		Message        string `json:"message"`
	}
	if !decode(w, r, &in) {
		return
	}
	c, err := a.c.Send(in.ConversationID, in.Message)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, c)
}

func (a *API) getConv(w http.ResponseWriter, r *http.Request) {
	c, err := a.c.Get(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *API) deleteConv(w http.ResponseWriter, r *http.Request) {
	if err := a.c.Delete(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) graph(w http.ResponseWriter, _ *http.Request) {
	n, e := a.c.Graph()
	writeJSON(w, http.StatusOK, map[string]any{"nodes": n, "edges": e})
}

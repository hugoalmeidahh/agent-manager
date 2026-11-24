// Package httpapi expõe o manager por HTTP/JSON.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"agent-manager/internal/manager"
)

type API struct{ m *manager.Manager }

func New(m *manager.Manager) http.Handler {
	a := &API{m: m}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /agents", a.createAgent)
	mux.HandleFunc("GET /agents", a.listAgents)
	mux.HandleFunc("GET /agents/{id}", a.getAgent)
	mux.HandleFunc("DELETE /agents/{id}", a.deleteAgent)
	mux.HandleFunc("POST /agents/{id}/tasks", a.submit)
	mux.HandleFunc("GET /tasks", a.listTasks)
	mux.HandleFunc("GET /tasks/{id}", a.getTask)
	return mux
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

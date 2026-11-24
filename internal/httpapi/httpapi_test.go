package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agent-manager/internal/manager"
	"agent-manager/internal/runner"
)

func TestFlow(t *testing.T) {
	srv := httptest.NewServer(New(manager.New(context.Background(), runner.Echo{}, time.Second)))
	defer srv.Close()

	post := func(path, body string) (*http.Response, map[string]any) {
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}

	resp, ag := post("/agents", `{"name":"revisor","role":"critico"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create agent: %d", resp.StatusCode)
	}
	resp, tk := post("/agents/"+ag["id"].(string)+"/tasks?wait=5", `{"prompt":"revise"}`)
	if resp.StatusCode != 200 || tk["status"] != "done" || tk["result"] != "[revisor] revise" {
		t.Fatalf("task: %d %v", resp.StatusCode, tk)
	}
	if resp, _ := post("/agents", `{"name":""}`); resp.StatusCode != 400 {
		t.Fatalf("esperava 400, veio %d", resp.StatusCode)
	}
	if resp, _ := post("/agents/xx/tasks", `{"prompt":"a"}`); resp.StatusCode != 404 {
		t.Fatalf("esperava 404, veio %d", resp.StatusCode)
	}
}

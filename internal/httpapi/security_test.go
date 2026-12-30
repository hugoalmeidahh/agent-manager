package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtect(t *testing.T) {
	h := protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	cases := []struct {
		name, method, host, origin, site string
		want                             int
	}{
		{"curl", "POST", "127.0.0.1:4790", "", "", 200},
		{"UI própria", "POST", "localhost:4790", "http://localhost:4790", "same-origin", 200},
		{"IPv6", "GET", "[::1]:4790", "", "", 200},
		{"outro site", "POST", "127.0.0.1:4790", "https://evil.example", "cross-site", 403},
		{"outra porta local", "DELETE", "127.0.0.1:4790", "http://127.0.0.1:3000", "same-site", 403},
		{"navegador sem Sec-Fetch-Site", "POST", "127.0.0.1:4790", "https://evil.example", "", 403},
		{"DNS rebinding", "GET", "evil.example:4790", "", "same-origin", 403},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, "/chat", nil)
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: status %d, esperado %d", c.name, w.Code, c.want)
		}
	}
}

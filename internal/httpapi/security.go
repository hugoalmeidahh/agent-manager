package httpapi

import (
	"net"
	"net/http"
	"strings"
)

// protect barra chamadas vindas de páginas web de terceiros, já que a API não tem autenticação:
// POST/DELETE de outra origem (CSRF) e Host com nome de domínio (DNS rebinding).
// Clientes fora do navegador (curl etc.) não são afetados.
func protect(next http.Handler) http.Handler {
	h := http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localHost(r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "host não permitido"})
			return
		}
		h.ServeHTTP(w, r)
	})
}

// localHost aceita "localhost" ou um IP literal; rebinding exige um nome de domínio.
func localHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(host) != nil
}

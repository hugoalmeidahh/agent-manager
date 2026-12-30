package chat

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "cv_" + hex.EncodeToString(b)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range append(append([]string{}, a...), b...) {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// transcript devolve as últimas mensagens que cabem em ~max caracteres.
func transcript(ms []Message, max int) string {
	var parts []string
	size := 0
	for i := len(ms) - 1; i >= 0; i-- {
		who := "Usuário"
		if ms[i].Role == "assistant" {
			who = "Manager"
		}
		p := fmt.Sprintf("%s: %s", who, truncate(ms[i].Text, 1500))
		if size += len(p); size > max && len(parts) > 0 {
			break
		}
		parts = append([]string{p}, parts...)
	}
	return strings.Join(parts, "\n")
}

func normTopics(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && !seen[t] && len(out) < 6 {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

var stop = map[string]bool{"sobre": true, "para": true, "como": true, "isso": true, "esse": true, "essa": true,
	"você": true, "voce": true, "quero": true, "pode": true, "fazer": true, "preciso": true, "então": true,
	"manager": true, "usuário": true, "com": true, "uma": true, "mais": true, "porque": true, "quando": true}

// keywords: palavras mais frequentes nas mensagens do usuário (fallback quando não há resumo da IA).
func keywords(ms []Message, n int) []string {
	cnt := map[string]int{}
	for _, m := range ms {
		if m.Role != "user" {
			continue
		}
		for _, w := range strings.FieldsFunc(strings.ToLower(m.Text), func(r rune) bool { return !unicode.IsLetter(r) }) {
			if len([]rune(w)) >= 5 && !stop[w] {
				cnt[w]++
			}
		}
	}
	type kv struct {
		k string
		v int
	}
	var l []kv
	for k, v := range cnt {
		l = append(l, kv{k, v})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].v > l[j].v || l[i].v == l[j].v && l[i].k < l[j].k })
	out := []string{}
	for i := 0; i < len(l) && i < n; i++ {
		out = append(out, l[i].k)
	}
	return out
}

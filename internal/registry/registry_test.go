package registry

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	a, err := Parse("---\nname: revisor\ndescription: Revisa\nmodel: opus\ntools: Read, Grep\n---\nSeja crítico.\n")
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "revisor" || a.Description != "Revisa" || a.Model != "opus" || a.Role != "Seja crítico." {
		t.Fatalf("agente inesperado: %+v", a)
	}
	if !reflect.DeepEqual(a.Tools, []string{"Read", "Grep"}) {
		t.Fatalf("tools: %v", a.Tools)
	}
}

func TestParseErros(t *testing.T) {
	for _, src := range []string{
		"sem front matter",
		"---\nname: x\nsem fechar",
		"---\ndescription: sem nome\n---\nx",
		"---\nname: x\nfoo: bar\n---\nx",
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("esperava erro para %q", src)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	w := func(n, s string) { _ = os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644) }
	w("a.md", "---\nname: a\n---\nA")
	w("b.md", "---\nname: b\n---\nB")
	got, err := Load(dir)
	if err != nil || len(got) != 2 || got[0].Name != "a" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	w("c.md", "---\nname: a\n---\nC")
	if _, err := Load(dir); err == nil {
		t.Fatal("esperava erro de nome duplicado")
	}
	if got, err := Load(filepath.Join(dir, "nao-existe")); err != nil || len(got) != 0 {
		t.Fatalf("dir inexistente: %v %v", got, err)
	}
}

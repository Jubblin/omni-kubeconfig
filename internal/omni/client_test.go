package omni

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadErrorHint(t *testing.T) {
	t.Setenv("OMNICONFIG", "")
	interactive = func() bool { return false }
	dir := t.TempDir()

	missing := filepath.Join(dir, "nope", "config")
	_, err := ResolveContext(ClientOptions{Omniconfig: missing})
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{missing, "--omniconfig", "OMNICONFIG", "omnictl config new"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %q", want, err)
		}
	}
	if strings.Contains(strings.ToLower(err.Error()), "service") {
		t.Errorf("unexpected service-account text: %q", err)
	}

	bad := filepath.Join(dir, "bad")
	if werr := os.WriteFile(bad, []byte("contexts: [: {"), 0o600); werr != nil {
		t.Fatal(werr)
	}
	_, err = ResolveContext(ClientOptions{Omniconfig: bad})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "hint:") {
		t.Errorf("unexpected hint: %q", err)
	}
}

func TestPromptConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config")
	var out strings.Builder

	if err := promptConfig(strings.NewReader("https://omni.example.com/\nme@example.com\n"), &out, path); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"https://omni.example.com"`, `"me@example.com"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s in %s", want, b)
		}
	}

	if err := promptConfig(strings.NewReader("a b\n"), &out, path+"2"); err == nil {
		t.Error("expected invalid host error")
	}

	if err := promptConfig(strings.NewReader(""), &out, path+"3"); !errors.Is(err, io.EOF) {
		t.Errorf("want EOF, got %v", err)
	}
}

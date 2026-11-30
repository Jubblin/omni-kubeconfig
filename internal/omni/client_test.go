package omni

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadErrorHint(t *testing.T) {
	t.Setenv("OMNICONFIG", "")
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

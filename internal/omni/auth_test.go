package omni

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/siderolabs/go-api-signature/pkg/pgp"
	"github.com/siderolabs/go-api-signature/pkg/serviceaccount"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func testConfig(t *testing.T) string {
	t.Helper()
	interactive = func() bool { return false }
	path := filepath.Join(t.TempDir(), "config")
	content := "context: prod\ncontexts:\n" +
		"  prod:\n    url: https://prod.example.com\n    auth:\n      siderov1:\n        identity: a@example.com\n" +
		"  other:\n    url: https://other.example.com\n    auth:\n      siderov1:\n        identity: b@example.com\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// setServiceAccount clears both service-account variables, then sets OMNI_SERVICE_ACCOUNT_KEY.
func setServiceAccount(t *testing.T, lifetime time.Duration) string {
	t.Helper()
	key, err := pgp.GenerateKey("sa", "", "sa@example.com", lifetime)
	if err != nil {
		t.Fatal(err)
	}
	value, err := serviceaccount.Encode("sa", key)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(serviceaccount.SideroServiceAccountKeyEnvVar, "")
	if err = os.Unsetenv(serviceaccount.SideroServiceAccountKeyEnvVar); err != nil {
		t.Fatal(err)
	}
	t.Setenv(serviceaccount.OmniServiceAccountKeyEnvVar, value)

	return value
}

func TestResolveContextSelectedAndFlag(t *testing.T) {
	for _, env := range []string{serviceaccount.SideroServiceAccountKeyEnvVar, serviceaccount.OmniServiceAccountKeyEnvVar, endpointEnvVar} {
		t.Setenv(env, "")
		if err := os.Unsetenv(env); err != nil {
			t.Fatal(err)
		}
	}
	path := testConfig(t)

	for flag, want := range map[string]string{"": "https://prod.example.com", "other": "https://other.example.com"} {
		got, err := ResolveContext(ClientOptions{Omniconfig: path, Context: flag})
		if err != nil || got.URL != want {
			t.Errorf("context %q: got %q, %v; want %q", flag, got.URL, err, want)
		}
	}
}

func TestExpiredServiceAccountKey(t *testing.T) {
	value := setServiceAccount(t, time.Second)
	t.Setenv(endpointEnvVar, "http://127.0.0.1:1")
	path := testConfig(t)
	time.Sleep(2 * time.Second)

	var err error
	out := captureStderr(t, func() error {
		err = Authenticate(ClientOptions{Omniconfig: path}, true)

		return nil
	})
	if err == nil {
		t.Fatal("expected error")
	}
	t.Logf("stderr: %serror: %v", out, err)
	for _, want := range []string{"OMNI_SERVICE_ACCOUNT_KEY", "expired or not yet valid", "clock", "unset", "new key"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %q", want, err)
		}
	}
	if strings.Contains(err.Error(), value) || strings.Contains(err.Error(), "omni-kubeconfig auth") {
		t.Errorf("leaked key or auth hint: %q", err)
	}
	if !strings.Contains(out, "--force has no effect") {
		t.Errorf("missing --force notice in %q", out)
	}
}

func TestRejectedServiceAccountKeyHasNoAuthHint(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.UnknownServiceHandler(func(any, grpc.ServerStream) error {
		return status.Error(codes.Unauthenticated, "service account revoked")
	}))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	setServiceAccount(t, time.Hour)
	t.Setenv(endpointEnvVar, "http://"+lis.Addr().String())

	err = Authenticate(ClientOptions{Omniconfig: testConfig(t)}, false)
	if err == nil || !strings.Contains(err.Error(), "service account revoked") {
		t.Fatalf("expected server rejection, got %v", err)
	}
	t.Logf("error: %v", err)
	if strings.Contains(err.Error(), "omni-kubeconfig auth") {
		t.Errorf("unexpected auth hint: %q", err)
	}
}

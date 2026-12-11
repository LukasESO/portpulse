package cli

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckTargetsAndJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "ready")
	}))
	defer server.Close()

	var stdout, stderr strings.Builder
	code := Run([]string{"check", server.URL, "--json", "--timeout", "1s", "--expected-body", "ready"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run() = %d, stderr %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"passed": 1`) ||
		!strings.Contains(stdout.String(), `"success": true`) {
		t.Fatalf("unexpected JSON output: %s", stdout.String())
	}
}

func TestCheckReadsConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "healthy")
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "targets.json")
	content := fmt.Sprintf(`{"targets":[{"name":"api","url":%q,"expected_status":200,"expected_body":"healthy"}]}`, server.URL)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr strings.Builder
	code := Run([]string{"check", "--config", path, "--timeout", "1s"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "api") {
		t.Fatalf("Run() = %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

func TestWaitTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	var stdout, stderr strings.Builder
	code := Run([]string{"wait", "tcp://" + listener.Addr().String(), "--timeout", "1s", "--interval", "10ms"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "READY") {
		t.Fatalf("Run() = %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

func TestInitDoesNotOverwrite(t *testing.T) {
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(original) })

	var stdout, stderr strings.Builder
	if code := Run([]string{"init"}, &stdout, &stderr); code != 0 {
		t.Fatalf("init returned %d: %s", code, stderr.String())
	}
	if code := Run([]string{"init"}, &stdout, &stderr); code == 0 {
		t.Fatal("second init should not overwrite existing config")
	}
}

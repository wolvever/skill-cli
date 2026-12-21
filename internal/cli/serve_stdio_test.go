package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wolvever/skill-cli/internal/capability"
)

func TestServeStdioKeepsProcessingAfterRequestError(t *testing.T) {
	t.Setenv("SKILL_CLI_HOME", t.TempDir())
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":"ready"}`))
	}))
	defer upstream.Close()
	conf := filepath.Join(t.TempDir(), "config.json")
	config := `{"providers":{"test":{"type":"http","url":"` + upstream.URL + `"}}}`
	if err := os.WriteFile(conf, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := NewCommand()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--conf", conf, "serve", "--stdio"})
	cmd.SetIn(strings.NewReader(strings.Join([]string{
		`{"action":"list"}`,
		`{"action":"request","target":"test","method":"GET","path":"/status","unknown":true}`,
		`{"action":"request","target":"test","method":"GET","path":"/status"}`,
	}, "\n")))
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatal(lines)
	}
	for i, line := range lines {
		var reply struct {
			OK   bool            `json:"ok"`
			Code string          `json:"code"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal([]byte(line), &reply); err != nil || reply.OK != (i != 1) {
			t.Fatalf("line %d: %s (%v)", i, line, err)
		}
		if i == 1 && reply.Code != "INVALID_ARGUMENT" {
			t.Fatal(line)
		}
		if i == 2 && !bytes.Contains(reply.Data, []byte(`"result":"ready"`)) {
			t.Fatal(line)
		}
	}
	if count := requests.Load(); count != 1 {
		t.Fatalf("got %d HTTP requests", count)
	}
}

func TestServeStdioStopsAtOversizedInput(t *testing.T) {
	var out bytes.Buffer
	execute := func(context.Context, capability.Request) (any, error) {
		t.Fatal("dispatched after oversized input")
		return nil, nil
	}
	in := strings.NewReader(strings.Repeat("x", 513) + "\n" + `{"action":"list"}`)
	err := serveJSONLines(context.Background(), &options{maxBytes: 512}, in, &out, execute)
	if err == nil || !strings.Contains(err.Error(), "request line exceeds max-bytes") || out.Len() != 0 {
		t.Fatalf("output = %q, error = %v", out.String(), err)
	}
}

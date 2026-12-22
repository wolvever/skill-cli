package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wolvever/skill-cli/internal/capability"
)

const apiSearchGitHubSpec = `{
		"openapi":"3.0.3",
		"info":{"title":"GitHub","version":"1"},
		"servers":[{"url":"https://example.com"}],
		"paths":{"/issues":{
			"post":{"operationId":"createIssue","summary":"Open a bug ticket in a repository","responses":{"201":{"description":"Created"}}},
			"get":{"operationId":"listIssues","summary":"List bug tickets in a repository","responses":{"200":{"description":"OK"}}}
		}}
	}`

func TestCLIAPISearchMatchesOperationAndProvider(t *testing.T) {
	t.Setenv("SKILL_CLI_HOME", t.TempDir())
	linear := `{
		"openapi":"3.0.3",
		"info":{"title":"Linear","version":"1"},
		"servers":[{"url":"https://example.com"}],
		"paths":{"/issues":{
			"post":{"operationId":"createIssue","summary":"Open a bug ticket in a project","responses":{"201":{"description":"Created"}}}
		}}
	}`
	mux := http.NewServeMux()
	mux.HandleFunc("GET /github", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(apiSearchGitHubSpec))
	})
	mux.HandleFunc("GET /linear", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(linear))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	registryRun(t, true, "import", server.URL+"/github")
	registryRun(t, true, "import", server.URL+"/linear")
	server.Close()

	search := func(query string, flags ...string) []string {
		t.Helper()
		out := registryRun(t, true, append([]string{"search", query}, flags...)...)
		var result struct {
			OK   bool                    `json:"ok"`
			Data []capability.Capability `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &result); err != nil || !result.OK {
			t.Fatalf("search response %q: %v", out, err)
		}
		ids := make([]string, len(result.Data))
		for i, item := range result.Data {
			ids[i] = item.ID
		}
		return ids
	}

	for _, tt := range []struct {
		query string
		flags []string
		want  []string
	}{
		{"Open a bug ticket in this GitHub repository", []string{"--match", "api", "--limit", "1"}, []string{"github.createIssue"}},
		{"Show the open bug reports in this GitHub repository", []string{"--match", "api", "--limit", "1"}, []string{"github.listIssues"}},
		{"GitHub.CreateIssue", []string{"--match", "api", "--limit", "1"}, []string{"github.createIssue"}},
		{"Open a bug ticket", []string{"--match", "api", "--provider", "linear", "--limit", "1"}, []string{"linear.createIssue"}},
		{"createIssue", []string{"--match", "substring"}, []string{"github.createIssue", "linear.createIssue"}},
		{"Order a pizza for delivery", []string{"--match", "api"}, []string{}},
	} {
		if got := search(tt.query, tt.flags...); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("search %q %v: got %v, want %v", tt.query, tt.flags, got, tt.want)
		}
	}
	if ranked, legacyDefault := search("bug ticket", "--match", "ranked"), search("bug ticket"); len(ranked) == 0 || !reflect.DeepEqual(ranked, legacyDefault) {
		t.Fatalf("ranked %v differs from default %v", ranked, legacyDefault)
	}
	registryRun(t, false, "search", "github", "--match", "api", "--providers")
	registryRun(t, false, "search", "bug ticket", "--match", "unrecognized")
}

func TestServeStdioAPISearch(t *testing.T) {
	t.Setenv("SKILL_CLI_HOME", t.TempDir())
	var downloads atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		downloads.Add(1)
		_, _ = w.Write([]byte(apiSearchGitHubSpec))
	}))
	defer upstream.Close()
	conf := filepath.Join(t.TempDir(), "config.json")
	config := `{"providers":{"github":{"type":"openapi","spec":"` + upstream.URL + `"}}}`
	if err := os.WriteFile(conf, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := NewCommand()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--conf", conf, "serve", "--stdio", "--catalog-ttl", "1m"})
	cmd.SetIn(strings.NewReader(strings.Join([]string{
		`{"action":"search","query":"Open a bug ticket in this GitHub repository","match":"api","limit":1}`,
		`{"action":"search","query":"Show the open bug reports in this GitHub repository","match":"api","limit":1}`,
		`{"action":"search","query":"github.createIssue","match":"ranked","limit":1}`,
	}, "\n")))
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	want := []string{"github.createIssue", "github.listIssues", "github.createIssue"}
	if len(lines) != len(want) {
		t.Fatalf("got %d replies: %v", len(lines), lines)
	}
	for i, line := range lines {
		var reply struct {
			OK   bool                    `json:"ok"`
			Data []capability.Capability `json:"data"`
		}
		if err := json.Unmarshal([]byte(line), &reply); err != nil || !reply.OK || len(reply.Data) != 1 || reply.Data[0].ID != want[i] {
			t.Fatalf("reply %d: got %s, want %s (%v)", i, line, want[i], err)
		}
	}
	if got := downloads.Load(); got != 1 {
		t.Fatalf("stdio Runtime downloaded the OpenAPI spec %d times, want 1", got)
	}
}

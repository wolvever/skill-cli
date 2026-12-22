package capability

import (
	"context"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

type apiSearchTestProvider struct {
	capabilities []Capability
	discoveries  atomic.Int32
}

func (p *apiSearchTestProvider) Discover(context.Context) ([]Capability, error) {
	p.discoveries.Add(1)
	return p.capabilities, nil
}

func (*apiSearchTestProvider) Invoke(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}

func (*apiSearchTestProvider) Close() error { return nil }

func apiSearchRuntimeResults(t *testing.T, r *Runtime, req Request) []string {
	t.Helper()
	req.Action, req.Match = "search", "api"
	result, err := r.Execute(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return searchIDs(result.([]Capability))
}

func TestAPISearchPrefersQualifiedExactID(t *testing.T) {
	index, err := NewAPISearchIndex([]Capability{
		{ID: "alpha.repo.get_issue", Protocol: "mcp"},
		{ID: "repo.get_issue", Protocol: "mcp"},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := searchIDs(index.Search("REPO.GET_ISSUE", 1)); !reflect.DeepEqual(got, []string{"repo.get_issue"}) {
		t.Fatalf("qualified exact ID was not first: %v", got)
	}
}

func TestRuntimeAPISearchFallsBackWhenMetadataIsMissing(t *testing.T) {
	providers := map[string]ProviderConfig{
		"media": {Type: "mcp", Transport: "http", URL: "https://media.example/mcp"},
	}
	r := New(Config{Providers: providers}, 1<<20)
	defer r.Close()
	r.providers["media"] = &apiSearchTestProvider{capabilities: []Capability{
		{ID: "get_video_status", Description: "Check an ongoing video render", Protocol: "mcp",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"video_id": map[string]any{"type": "string"}}}},
		{ID: "custom_v2", Description: "Lumen percentile and presentation metrics", Protocol: "mcp"},
		{ID: "helper_v3", Description: "Lumen glossary and definitions", Protocol: "mcp"},
	}}

	for _, tc := range []struct {
		query string
		want  string
	}{
		{"lumen percentile", "media.custom_v2"},
		{"lumn", "media.custom_v2"},
		{"check video status with lumen percentile", "media.custom_v2"},
		{"media.custom_v2", "media.custom_v2"},
		{"check ongoing video render status", "media.get_video_status"},
	} {
		if got := apiSearchRuntimeResults(t, r, Request{Query: tc.query, Limit: 5}); !slices.Contains(got, tc.want) {
			t.Errorf("search %q: got %v, want %s in the first five results", tc.query, got, tc.want)
		}
	}
}

func TestRuntimeAPISearchInvalidatesProviderCatalogAndRespectsFilters(t *testing.T) {
	providers := map[string]ProviderConfig{
		"repo": {
			Type: "mcp", Transport: "http", URL: "https://repo.example/mcp",
			Allow:    []string{"create_issue", "list_issues", "get_issue", "search_issues"},
			ReadOnly: []string{"list_issues", "delete_issue"},
		},
		"other": {Type: "mcp", Transport: "http", URL: "https://other.example/mcp"},
	}
	r := NewWithOptions(Config{Providers: providers}, 1<<20, nil, RuntimeOptions{CatalogTTL: time.Minute})
	defer r.Close()
	p := &apiSearchTestProvider{capabilities: []Capability{
		{ID: "create_issue", Description: "Create a bug report", Protocol: "mcp"},
		{ID: "list_issues", Description: "List bug reports", Protocol: "mcp"},
		{ID: "delete_issue", Description: "Delete a bug report", Protocol: "mcp"},
	}}
	other := &apiSearchTestProvider{capabilities: []Capability{
		{ID: "list_issues", Description: "List external bug reports", Protocol: "mcp"},
	}}
	r.providers["repo"] = p
	r.providers["other"] = other

	check := func(req Request, want ...string) {
		t.Helper()
		req.Limit = 1
		if got := apiSearchRuntimeResults(t, r, req); !reflect.DeepEqual(got, want) {
			t.Fatalf("search %+v: got %v, want %v", req, got, want)
		}
	}
	check(Request{Target: "repo", Query: "repo.create_issue"}, "repo.create_issue")
	firstIndex := r.apiSearchCache.index
	check(Request{Target: "repo", Query: "repo.list_issues"}, "repo.list_issues")
	if firstIndex == nil || r.apiSearchCache.index != firstIndex {
		t.Fatal("searches in the same scope did not reuse the API index")
	}
	if got := apiSearchRuntimeResults(t, r, Request{Target: "repo", Query: "repo.delete_issue"}); slices.Contains(got, "repo.delete_issue") {
		t.Fatalf("operation outside the allowlist remained visible: %v", got)
	}
	check(Request{Target: "repo", Query: "list issues", ReadOnly: true}, "repo.list_issues")
	if r.apiSearchCache.index == firstIndex {
		t.Fatal("read-only search reused the unfiltered API index")
	}
	if got := apiSearchRuntimeResults(t, r, Request{Target: "repo", Query: "repo.create_issue", ReadOnly: true}); slices.Contains(got, "repo.create_issue") {
		t.Fatalf("write operation was visible in read-only search: %v", got)
	}
	if p.discoveries.Load() != 1 || other.discoveries.Load() != 0 {
		t.Fatalf("scoped warm searches discovered repo %d times and other %d times", p.discoveries.Load(), other.discoveries.Load())
	}
	check(Request{Query: "other.list_issues"}, "other.list_issues")
	check(Request{Query: "list issues", ReadOnly: true}, "repo.list_issues")
	check(Request{Query: "repo.list_issues"}, "repo.list_issues")
	beforeInvalidation := r.apiSearchCache.index

	p.capabilities = []Capability{{ID: "get_issue", Description: "Fetch a single bug report", Protocol: "mcp"}}
	r.invalidateCatalog("repo")
	check(Request{Query: "repo.get_issue"}, "repo.get_issue")
	if r.apiSearchCache.index == nil || r.apiSearchCache.index == beforeInvalidation {
		t.Fatal("catalog invalidation did not rebuild the API index")
	}
	check(Request{Target: "repo", Query: "repo.get_issue"}, "repo.get_issue")
	if got := apiSearchRuntimeResults(t, r, Request{Target: "repo", Query: "repo.list_issues"}); slices.Contains(got, "repo.list_issues") {
		t.Fatalf("invalidated tool remained visible: %v", got)
	}
	if p.discoveries.Load() != 2 || other.discoveries.Load() != 1 {
		t.Fatalf("invalidation rediscovered repo %d times and other %d times", p.discoveries.Load(), other.discoveries.Load())
	}

	p.capabilities = []Capability{{ID: "search_issues", Description: "Search bug reports by text", Protocol: "mcp"}}
	check(Request{Target: "repo", Query: "repo.search_issues", Refresh: true}, "repo.search_issues")
	if got := apiSearchRuntimeResults(t, r, Request{Query: "repo.get_issue"}); slices.Contains(got, "repo.get_issue") {
		t.Fatalf("refreshed tool remained visible: %v", got)
	}

	beforeExpiry := r.apiSearchCache.index
	entry := r.catalogs["repo"]
	entry.expires = time.Now().Add(-time.Second)
	r.catalogs["repo"] = entry
	p.capabilities = []Capability{{
		ID: "get_issue", Description: "Fetch a single bug report", Protocol: "mcp",
		Annotations: map[string]any{"readOnlyHint": true},
	}}
	check(Request{Query: "repo.get_issue"}, "repo.get_issue")
	if r.apiSearchCache.index == beforeExpiry || p.discoveries.Load() != 4 {
		t.Fatal("expiry did not rediscover the provider and rebuild the index")
	}
	req := Request{Action: "search", Query: "repo.get_issue", Match: "api", Full: true}
	for range 2 {
		data, err := r.Execute(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		hint := data.([]Capability)[0].Annotations.(map[string]any)
		if hint["readOnlyHint"] != true {
			t.Fatalf("mutating a result changed retained annotations: %v", hint)
		}
		hint["readOnlyHint"] = false
	}
}

func TestRuntimeAPISearchDoesNotReusePrivateDiscovery(t *testing.T) {
	providers := map[string]ProviderConfig{
		"private": {
			Type: "mcp", Transport: "http", URL: "https://private.example/mcp",
			Headers: map[string]string{"Authorization": "Bearer ${WORK_TOKEN}"},
		},
	}
	r := NewWithOptions(Config{Providers: providers}, 1<<20, nil, RuntimeOptions{CatalogTTL: time.Minute})
	defer r.Close()
	p := &apiSearchTestProvider{capabilities: []Capability{{ID: "first_tool", Protocol: "mcp"}}}
	r.providers["private"] = p
	if got := apiSearchRuntimeResults(t, r, Request{Query: "private.first_tool"}); !reflect.DeepEqual(got, []string{"private.first_tool"}) {
		t.Fatal(got)
	}
	p.capabilities = []Capability{{ID: "second_tool", Protocol: "mcp"}}
	if got := apiSearchRuntimeResults(t, r, Request{Query: "private.second_tool"}); !reflect.DeepEqual(got, []string{"private.second_tool"}) {
		t.Fatal(got)
	}
	if p.discoveries.Load() != 2 || r.apiSearchCache.index != nil {
		t.Fatal("private catalog was retained in the API index")
	}
}

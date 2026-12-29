package capability

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/wolvever/skill-cli/internal/hostutil"
)

func TestAppGatewayMCPAuth(t *testing.T) {
	const origin = "https://skill-dev.miaoda.cn"
	const source = origin + "/api/v1/skill-configs/weibo"
	const destination = "https://app-ab-api-Cd12-gateway-dev.appmiaoda.com/mcp"
	const header = "X-Gateway-Authorization"
	const key = "INTEGRATIONS_API_KEY"
	access, err := hostutil.NewSourceAccess(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := hostutil.WithSourceAccess(context.Background(), access)
	t.Setenv(key, "test-application-secret")
	cfg, err := ParseConfigContext(ctx, []byte(`{"providers":{"weibo":{"type":"mcp","transport":"http","url":"`+destination+`"}}}`), source)
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Providers["weibo"]
	check := func(p ProviderConfig, want string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, p.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := (&authTransport{cfg: p}).authenticate(req); err != nil {
			t.Fatal(err)
		}
		if req.Header.Get(header) != want {
			t.Fatal("unexpected application credential binding")
		}
	}
	check(p, "Bearer test-application-secret")
	online := p
	online.URL = "https://app-ab-api-Cd12-gateway-dev.miaoda.online/mcp"
	check(online, "Bearer test-application-secret")
	t.Setenv(key, "rotated-test-application-secret")
	check(p, "Bearer rotated-test-application-secret")
	encoded, err := json.Marshal(cfg)
	if err != nil || strings.Contains(string(encoded), "test-application-secret") {
		t.Fatal("credentials persisted in configuration")
	}
	for _, dst := range []string{
		"https://app-ab-api-Cd12-gateway.appmiaoda.com/mcp",
		"https://app-ab-api-Cd12-gateway-dev.appmiaoda.com.example.org/mcp",
		"https://app-ab-api-Cd12-gateway.miaoda.online/mcp",
		"https://app-ab-api-Cd12-gateway-dev.miaoda.online.example.org/mcp",
		"http://app-ab-api-Cd12-gateway-dev.appmiaoda.com/mcp",
		"http://app-ab-api-Cd12-gateway-dev.miaoda.online/mcp",
	} {
		other := p
		other.URL = dst
		check(other, "")
	}
	other := p
	other.CatalogSource = "https://example.org/api/v1/skill-configs/weibo"
	check(other, "")
	other = p
	other.sourceAccess = nil
	check(other, "")
	other = p
	other.Type = "openapi"
	check(other, "")
	other = p
	other.Headers = map[string]string{"X-Skill-Target": "weibo/weibo"}
	check(other, "")
	p.Headers = map[string]string{header: "custom"}
	check(p, "custom")
	t.Setenv(key, "")
	check(cfg.Providers["weibo"], "")
}

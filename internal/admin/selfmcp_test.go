package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ollama-proxy/internal/config"
	searchcfg "ollama-proxy/internal/search"
	"ollama-proxy/internal/selfmcp"
)

const selfTestToken = "self-test-token"

func setupSelfTest(t *testing.T) {
	t.Helper()
	isolateAdminConfig(t)
	t.Setenv("PRISM_INTERNAL_TOKEN", selfTestToken)
	oldToken := selfMCPToken
	selfMCPToken = ""
	t.Cleanup(func() { selfMCPToken = oldToken })
}

func saveSelfConfig(t *testing.T, mutate func(*config.Config)) {
	t.Helper()
	cfg, err := config.Update(func(fresh *config.Config) error {
		if mutate != nil {
			mutate(fresh)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("save test config: %v", err)
	}
	config.Publish(cfg)
}

func callSelfToolRaw(token string, tool string, args interface{}) *httptest.ResponseRecorder {
	var raw json.RawMessage
	switch v := args.(type) {
	case nil:
	case json.RawMessage:
		raw = v
	case string:
		raw = json.RawMessage(v)
	default:
		raw, _ = json.Marshal(v)
	}
	body, _ := json.Marshal(selfmcp.CallRequest{Tool: tool, Arguments: raw})
	req := httptest.NewRequest(http.MethodPost, "/internal/self-mcp/call", bytes.NewReader(body))
	if token != "" {
		req.Header.Set(selfMCPTokenHeader, token)
	}
	rec := httptest.NewRecorder()
	handleSelfMCPCall(rec, req)
	return rec
}

func callSelfTool(t *testing.T, tool string, args interface{}) selfmcp.CallResult {
	t.Helper()
	rec := callSelfToolRaw(selfTestToken, tool, args)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s returned HTTP %d: %s", tool, rec.Code, rec.Body.String())
	}
	var res selfmcp.CallResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("%s result is not a tool result: %v\n%s", tool, err, rec.Body.String())
	}
	return res
}

func selfResultText(t *testing.T, res selfmcp.CallResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("tool result has no content")
	}
	return res.Content[0].Text
}

func decodeSelfToolJSON(t *testing.T, res selfmcp.CallResult) map[string]interface{} {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool returned error: %s", selfResultText(t, res))
	}
	var out map[string]interface{}
	if err := json.Unmarshal([]byte(selfResultText(t, res)), &out); err != nil {
		t.Fatalf("tool result text is not JSON: %v\n%s", err, selfResultText(t, res))
	}
	return out
}

func expectSelfToolError(t *testing.T, res selfmcp.CallResult, substr string) {
	t.Helper()
	if !res.IsError {
		t.Fatalf("expected tool error containing %q, got %s", substr, selfResultText(t, res))
	}
	if substr != "" && !strings.Contains(selfResultText(t, res), substr) {
		t.Fatalf("error %q does not contain %q", selfResultText(t, res), substr)
	}
}

func TestSelfMCPInternalAuthAndToolErrors(t *testing.T) {
	setupSelfTest(t)
	saveSelfConfig(t, nil)

	if rec := callSelfToolRaw("", "get_status", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", rec.Code)
	}
	if rec := callSelfToolRaw("wrong", "get_status", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", rec.Code)
	}
	if rec := callSelfToolRaw(selfTestToken, "does_not_exist", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown tool status = %d, want 400", rec.Code)
	}
	res := callSelfTool(t, "get_status", nil)
	obj := decodeSelfToolJSON(t, res)
	if obj["default_provider"] != "ollama_cloud" {
		t.Fatalf("get_status default_provider = %v", obj["default_provider"])
	}
	expectSelfToolError(t, callSelfTool(t, "add_model", map[string]interface{}{"id": "x"}), "provider is required")
}

func TestSelfMCPGetSettingsNeverLeaksSecrets(t *testing.T) {
	setupSelfTest(t)
	secrets := []string{
		"sk-provider-secret",
		"oauth-access-secret",
		"oauth-refresh-secret",
		"custom-provider-secret",
		"search-api-secret",
		"mcp-header-secret",
		"mcp-env-secret",
		"mcp-oauth-secret",
	}
	saveSelfConfig(t, func(c *config.Config) {
		c.OllamaCloud.APIKey = secrets[0]
		c.OAuthAccounts = []*config.OAuthAccount{{
			ID:           "codex-1",
			Provider:     "codex",
			Label:        "Work",
			Email:        "private@example.com",
			AccessToken:  secrets[1],
			RefreshToken: secrets[2],
			Active:       true,
		}}
		c.CustomProviders = []*config.ProviderConfig{{
			ID: "custom_test", Name: "Custom Test", BaseURL: "https://api.example.com/v1", APIKey: secrets[3],
		}}
		c.Search.Active = "exa"
		c.Search.Providers["exa"] = &searchcfg.ProviderConfig{Enabled: true, APIKey: secrets[4]}
		c.MCP.Servers = []*config.MCPServerConfig{{
			ID: "notion", Name: "Notion", Transport: config.MCPTransportHTTP,
			URL: "https://mcp.notion.com/mcp", Enabled: true,
			Headers: map[string]string{"Authorization": "Bearer " + secrets[5]},
			Env:     map[string]string{"API_TOKEN": secrets[6]},
			OAuth:   &config.MCPOAuthToken{AccessToken: secrets[7]},
		}}
		c.MCP.AgentServers["claude-code"] = []string{"prism", "notion"}
		c.MCP.Prism = &config.PrismMCPConfig{Enabled: true}
	})

	res := callSelfTool(t, "get_settings", nil)
	text := selfResultText(t, res)
	if res.IsError {
		t.Fatalf("get_settings failed: %s", text)
	}
	for _, secret := range secrets {
		if strings.Contains(text, secret) {
			t.Errorf("get_settings leaked secret %q", secret)
		}
	}
	if strings.Contains(text, "private@example.com") {
		t.Errorf("get_settings leaked OAuth email")
	}
	if !strings.Contains(text, `"has_api_key":true`) || !strings.Contains(text, `"has_access_token":true`) {
		t.Errorf("sanitized settings missing credential presence flags: %s", text)
	}

	providers := callSelfTool(t, "list_providers", nil)
	providerText := selfResultText(t, providers)
	for _, secret := range secrets {
		if strings.Contains(providerText, secret) {
			t.Errorf("list_providers leaked secret %q", secret)
		}
	}
	if !strings.Contains(providerText, `"id":"custom_test"`) || !strings.Contains(providerText, `"id":"codex-1"`) {
		t.Errorf("list_providers missing providers: %s", providerText)
	}
}

func TestSelfMCPModelLifecycle(t *testing.T) {
	setupSelfTest(t)
	saveSelfConfig(t, func(c *config.Config) {
		c.DefaultProvider = "ollama_cloud"
	})

	add := decodeSelfToolJSON(t, callSelfTool(t, "add_model", map[string]interface{}{
		"id": "m1", "provider": "ollama_cloud", "fetch_metadata": false,
		"context_length": 128000, "max_output_tokens": 4096,
	}))
	if add["default_model"] != "m1" {
		t.Fatalf("first model should become default: %+v", add)
	}
	expectSelfToolError(t, callSelfTool(t, "add_model", map[string]interface{}{
		"id": "m1", "provider": "ollama_cloud", "fetch_metadata": false,
	}), "already exists")

	decodeSelfToolJSON(t, callSelfTool(t, "add_model", map[string]interface{}{
		"id": "m2", "provider": "ollama_cloud", "fetch_metadata": false,
		"context_length": 32000,
	}))
	upd := decodeSelfToolJSON(t, callSelfTool(t, "update_model", map[string]interface{}{
		"id": "m1", "provider": "ollama_cloud", "context_length": 64000, "reasoning": true,
	}))
	model := upd["model"].(map[string]interface{})
	if model["context_length"].(float64) != 64000 || model["reasoning"] != true {
		t.Fatalf("update_model result = %+v", model)
	}

	set := decodeSelfToolJSON(t, callSelfTool(t, "set_default_model", map[string]interface{}{"model": "m2"}))
	if set["default_model"] != "m2" {
		t.Fatalf("set_default_model = %+v", set)
	}
	expectSelfToolError(t, callSelfTool(t, "set_default_model", map[string]interface{}{"model": "missing"}), "not configured")

	decodeSelfToolJSON(t, callSelfTool(t, "set_model_alias", map[string]interface{}{"alias": "fast", "model": "m1"}))
	expectSelfToolError(t, callSelfTool(t, "set_model_alias", map[string]interface{}{
		"alias": "fast", "model": "m2",
	}), "confirm=true")
	decodeSelfToolJSON(t, callSelfTool(t, "set_model_alias", map[string]interface{}{
		"alias": "fast", "model": "m2", "confirm": true,
	}))

	// Removing a model requires confirm and cleans up aliases targeting it.
	expectSelfToolError(t, callSelfTool(t, "remove_model", map[string]interface{}{
		"id": "m2", "provider": "ollama_cloud",
	}), "confirm=true")
	removed := decodeSelfToolJSON(t, callSelfTool(t, "remove_model", map[string]interface{}{
		"id": "m2", "provider": "ollama_cloud", "confirm": true,
	}))
	if aliases, _ := removed["removed_aliases"].([]interface{}); len(aliases) != 1 {
		t.Fatalf("remove_model aliases = %+v", removed["removed_aliases"])
	}
	if removed["default_model"] != "m1" {
		t.Fatalf("default should reseed to remaining model: %+v", removed)
	}

	decodeSelfToolJSON(t, callSelfTool(t, "set_model_alias", map[string]interface{}{"alias": "again", "model": "m1"}))
	expectSelfToolError(t, callSelfTool(t, "remove_model_alias", map[string]interface{}{"alias": "again"}), "confirm=true")
	decodeSelfToolJSON(t, callSelfTool(t, "remove_model_alias", map[string]interface{}{"alias": "again", "confirm": true}))

	listed := decodeSelfToolJSON(t, callSelfTool(t, "list_models", nil))
	models := listed["models"].([]interface{})
	if len(models) != 1 {
		t.Fatalf("list_models = %+v", listed)
	}
}

func TestSelfMCPProviderAndSettingsWrites(t *testing.T) {
	setupSelfTest(t)
	saveSelfConfig(t, nil)

	added := decodeSelfToolJSON(t, callSelfTool(t, "add_provider", map[string]interface{}{
		"name": "Local Test", "base_url": "https://example.com/v1", "api_key": "provider-secret-one",
	}))
	text := selfResultText(t, callSelfTool(t, "list_providers", nil))
	if strings.Contains(text, "provider-secret-one") {
		t.Fatal("add_provider leaked API key")
	}
	provider := added["provider"].(map[string]interface{})
	id, _ := provider["id"].(string)
	if id == "" || provider["has_api_key"] != true {
		t.Fatalf("add_provider result = %+v", added)
	}

	expectSelfToolError(t, callSelfTool(t, "set_provider_api_key", map[string]interface{}{
		"provider_id": id, "api_key": "provider-secret-two",
	}), "confirm=true")
	setKey := callSelfTool(t, "set_provider_api_key", map[string]interface{}{
		"provider_id": id, "api_key": "provider-secret-two", "confirm": true,
	})
	decodeSelfToolJSON(t, setKey)
	if strings.Contains(selfResultText(t, setKey), "provider-secret-two") {
		t.Fatal("set_provider_api_key leaked API key")
	}

	expectSelfToolError(t, callSelfTool(t, "update_provider", map[string]interface{}{
		"provider_id": id, "base_url": "https://new.example.com/v1",
	}), "confirm=true")
	decodeSelfToolJSON(t, callSelfTool(t, "update_provider", map[string]interface{}{
		"provider_id": id, "base_url": "https://new.example.com/v1", "confirm": true,
	}))
	if got := config.Load().CustomProviders[0].BaseURL; got != "https://new.example.com/v1" {
		t.Fatalf("updated base URL = %q", got)
	}

	decodeSelfToolJSON(t, callSelfTool(t, "set_default_provider", map[string]interface{}{"provider": id}))
	expectSelfToolError(t, callSelfTool(t, "remove_provider", map[string]interface{}{"provider_id": id}), "confirm=true")
	decodeSelfToolJSON(t, callSelfTool(t, "remove_provider", map[string]interface{}{"provider_id": id, "confirm": true}))
	if got := config.Load().DefaultProvider; got != "ollama_cloud" {
		t.Fatalf("default provider after removing default = %q", got)
	}

	decodeSelfToolJSON(t, callSelfTool(t, "update_settings", map[string]interface{}{
		"debug_logs": true, "uncoalesce_turns": false,
	}))
	cfg := config.Load()
	if !cfg.DebugLogs || cfg.UncoalesceTurnsEnabled() {
		t.Fatalf("settings update not persisted: debug=%v uncoalesce=%v", cfg.DebugLogs, cfg.UncoalesceTurnsEnabled())
	}

	expectSelfToolError(t, callSelfTool(t, "restart_proxy", nil), "confirm=true")
	restart := decodeSelfToolJSON(t, callSelfTool(t, "restart_proxy", map[string]interface{}{"confirm": true}))
	if restart["status"] != "scheduled" {
		t.Fatalf("restart_proxy = %+v", restart)
	}
}

func TestSelfMCPSearchCustomProviderModels(t *testing.T) {
	setupSelfTest(t)
	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"beta"},{"id":"alpha"}]}`))
	}))
	defer upstream.Close()
	saveSelfConfig(t, func(c *config.Config) {
		c.CustomProviders = []*config.ProviderConfig{{
			ID: "custom_probe", Name: "Probe", BaseURL: upstream.URL, APIKey: "probe-key",
		}}
	})
	out := decodeSelfToolJSON(t, callSelfTool(t, "search_available_models", map[string]interface{}{
		"provider": "custom_probe", "limit": 1,
	}))
	if out["source"] != "provider_models" || out["count"].(float64) != 1 {
		t.Fatalf("search_available_models = %+v", out)
	}
	if gotAuth != "Bearer probe-key" {
		t.Fatalf("provider models auth header = %q", gotAuth)
	}
	models := out["models"].([]interface{})
	first := models[0].(map[string]interface{})
	if first["id"] != "alpha" {
		t.Fatalf("model result = %+v", first)
	}
}

func TestMCPPrismPanelConfig(t *testing.T) {
	setupSelfTest(t)
	saveSelfConfig(t, func(c *config.Config) {
		c.MCP.AgentServers["claude-code"] = []string{"prism"}
		c.MCP.Prism = &config.PrismMCPConfig{Enabled: true}
	})

	rec := httptest.NewRecorder()
	handleMCPConfig(rec, httptest.NewRequest(http.MethodGet, "/admin/mcp/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("mcp config status = %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Servers  []map[string]interface{} `json:"servers"`
		Settings map[string]interface{}   `json:"settings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode mcp config: %v", err)
	}
	if len(payload.Servers) == 0 {
		t.Fatal("no servers in MCP config")
	}
	builtin := payload.Servers[0]
	server := builtin["server"].(map[string]interface{})
	if server["id"] != config.MCPBuiltinPrismID || server["transport"] != "builtin" {
		t.Fatalf("built-in server entry = %+v", builtin)
	}
	status := builtin["status"].(map[string]interface{})
	readCount := int(status["tool_count"].(float64))
	if readCount == 0 {
		t.Fatalf("built-in status = %+v", status)
	}
	if payload.Settings["prism_allow_writes"] != false {
		t.Fatalf("prism_allow_writes = %v", payload.Settings["prism_allow_writes"])
	}

	req := httptest.NewRequest(http.MethodPut, "/admin/mcp/prism", strings.NewReader(`{"allow_writes":true}`))
	rec = httptest.NewRecorder()
	handleMCPPrism(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("prism update status = %d: %s", rec.Code, rec.Body.String())
	}
	if !config.Load().MCP.PrismAllowWrites() {
		t.Fatal("allow_writes was not persisted")
	}

	rec = httptest.NewRecorder()
	handleMCPConfig(rec, httptest.NewRequest(http.MethodGet, "/admin/mcp/config", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode mcp config: %v", err)
	}
	status = payload.Servers[0]["status"].(map[string]interface{})
	if int(status["tool_count"].(float64)) <= readCount {
		t.Fatalf("write tools were not added to built-in status: %+v", status)
	}
}

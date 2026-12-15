package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ollama-proxy/internal/config"
	"ollama-proxy/internal/selfmcp"
)

type fakeSelfProvider struct {
	lastTool string
	lastArgs json.RawMessage
	calls    int
}

func (f *fakeSelfProvider) Tools(allowWrites bool) []Tool {
	defs := selfmcp.Tools(allowWrites)
	out := make([]Tool, 0, len(defs))
	for _, d := range defs {
		out = append(out, Tool{
			Name:        NamespacedToolName(selfmcp.BuiltinServerID, d.Name),
			Title:       d.Title,
			Description: d.Description,
			InputSchema: d.InputSchema,
		})
	}
	return out
}

func (f *fakeSelfProvider) Call(_ context.Context, _ string, tool string, _ bool, args json.RawMessage) (json.RawMessage, error) {
	f.calls++
	f.lastTool = tool
	f.lastArgs = append([]byte(nil), args...)
	return selfmcp.JSONResult(map[string]interface{}{"called": tool}), nil
}

func toolNamesFromList(t *testing.T, resp rpcResponse) map[string]bool {
	t.Helper()
	obj := resultObject(t, resp)
	rawTools, _ := obj["tools"].([]interface{})
	out := map[string]bool{}
	for _, item := range rawTools {
		m, _ := item.(map[string]interface{})
		if name, _ := m["name"].(string); name != "" {
			out[name] = true
		}
	}
	return out
}

func TestGatewaySelfToolsVisibilityAndGating(t *testing.T) {
	cfg := newTestConfig()
	cfg.MCP.Prism = &config.PrismMCPConfig{Enabled: true}
	cfg.MCP.AgentServers["claude-code"] = []string{"prism"}
	g := newTestGateway(cfg)
	fake := &fakeSelfProvider{}
	g.SetSelfTools(fake)

	rec := postRPC(g, "/mcp/claude-code", "application/json",
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	names := toolNamesFromList(t, decodeRPC(t, rec))
	if !names["mcp_prism_get_status"] {
		t.Fatalf("read tool missing from granted agent: %v", names)
	}
	if names["mcp_prism_add_model"] {
		t.Fatalf("write tool listed while writes are disabled: %v", names)
	}

	// The aggregate endpoint follows the global switch without an agent grant.
	rec = postRPC(g, "/mcp", "application/json",
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	names = toolNamesFromList(t, decodeRPC(t, rec))
	if !names["mcp_prism_get_status"] {
		t.Fatalf("read tool missing from aggregate endpoint: %v", names)
	}

	// An ungranted agent sees neither Prism tools nor any other server.
	rec = postRPC(g, "/mcp/other-agent", "application/json",
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	names = toolNamesFromList(t, decodeRPC(t, rec))
	if len(names) != 0 {
		t.Fatalf("ungranted agent saw tools: %v", names)
	}

	// Writes enabled: write tools appear and calls route to the provider.
	cfg.MCP.Prism.AllowWrites = true
	rec = postRPC(g, "/mcp/claude-code", "application/json",
		`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`)
	names = toolNamesFromList(t, decodeRPC(t, rec))
	if !names["mcp_prism_add_model"] {
		t.Fatalf("write tool missing while writes enabled: %v", names)
	}
	rec = postRPC(g, "/mcp/claude-code", "application/json",
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"mcp_prism_set_default_model","arguments":{"model":"x"}}}`)
	resp := decodeRPC(t, rec)
	if resp.Error != nil {
		t.Fatalf("self tool call failed: %v", resp.Error)
	}
	if fake.lastTool != "set_default_model" || fake.calls != 1 {
		t.Fatalf("provider got tool %q calls %d", fake.lastTool, fake.calls)
	}

	// Writes disabled: the same call is rejected even without listing first.
	cfg.MCP.Prism.AllowWrites = false
	rec = postRPC(g, "/mcp/claude-code", "application/json",
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"mcp_prism_set_default_model","arguments":{"model":"x"}}}`)
	resp = decodeRPC(t, rec)
	if resp.Error == nil || resp.Error.Code != CodeInvalidParams {
		t.Fatalf("write call while disabled returned %+v", resp)
	}

	// Disabling Prism rejects a read call even if the tool name is known.
	cfg.MCP.Prism.Enabled = false
	rec = postRPC(g, "/mcp/claude-code", "application/json",
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"mcp_prism_get_status"}}`)
	resp = decodeRPC(t, rec)
	if resp.Error == nil {
		t.Fatal("read call succeeded while Prism was disabled")
	}
}

func TestPrismSelfToolsForwardingAndLocalStats(t *testing.T) {
	var gotToken, gotPath string
	var gotReq selfmcp.CallRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get(selfMCPTokenHeader)
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(selfmcp.JSONResult(map[string]interface{}{"forwarded": gotReq.Tool}))
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	t.Setenv("PRISM_ADMIN_PORT", u.Port())
	t.Setenv("PRISM_INTERNAL_TOKEN", "test-internal-token")

	p := NewPrismSelfTools()
	raw, err := p.Call(context.Background(), "claude-code", "get_settings", false, json.RawMessage(`{"sections":["general"]}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if gotToken != "test-internal-token" || gotPath != "/internal/self-mcp/call" {
		t.Fatalf("control request token=%q path=%q", gotToken, gotPath)
	}
	if gotReq.Tool != "get_settings" || gotReq.Agent != "claude-code" {
		t.Fatalf("control request = %+v", gotReq)
	}
	var forwarded struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &forwarded); err != nil {
		t.Fatalf("decode forwarded result: %v", err)
	}
	if len(forwarded.Content) != 1 || !strings.Contains(forwarded.Content[0].Text, `"forwarded":"get_settings"`) {
		t.Fatalf("unexpected result: %s", raw)
	}

	// Live stats are answered in the proxy without requiring the control plane.
	t.Setenv("PRISM_INTERNAL_TOKEN", "")
	raw, err = p.Call(context.Background(), "claude-code", "get_live_stats", false, nil)
	if err != nil {
		t.Fatalf("live stats: %v", err)
	}
	var res selfmcp.CallResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("decode live stats result: %v", err)
	}
	if res.IsError {
		t.Fatalf("live stats returned error: %+v", res)
	}

	raw, err = p.Call(context.Background(), "claude-code", "get_status", false, nil)
	if err != nil {
		t.Fatalf("missing control plane: %v", err)
	}
	res = selfmcp.CallResult{}
	_ = json.Unmarshal(raw, &res)
	if !res.IsError {
		t.Fatal("missing control plane should return a tool error")
	}
}

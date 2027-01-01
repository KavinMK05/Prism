package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"ollama-proxy/internal/selfmcp"
	"ollama-proxy/internal/stats"
)

const (
	selfMCPTokenHeader = "X-Prism-Internal-Token"
	selfMCPMaxBody     = 1 << 20
)

// SelfToolProvider supplies Prism's built-in tools to the gateway.
type SelfToolProvider interface {
	Tools(allowWrites bool) []Tool
	Call(ctx context.Context, agent, tool string, allowWrites bool, args json.RawMessage) (json.RawMessage, error)
}

// PrismSelfTools implements SelfToolProvider. Live stats are answered in the
// proxy process; everything else is forwarded to the tray control plane.
type PrismSelfTools struct {
	client *http.Client
}

// NewPrismSelfTools returns a provider that talks to the tray admin server.
func NewPrismSelfTools() *PrismSelfTools {
	return &PrismSelfTools{client: &http.Client{}}
}

func (p *PrismSelfTools) Tools(allowWrites bool) []Tool {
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

func (p *PrismSelfTools) Call(ctx context.Context, agent, tool string, allowWrites bool, args json.RawMessage) (json.RawMessage, error) {
	def, ok := selfmcp.Lookup(tool)
	if !ok {
		return selfmcp.ErrorResult(fmt.Sprintf("unknown Prism tool %q", tool)), nil
	}
	if def.Write && !allowWrites {
		return selfmcp.ErrorResult("Prism write tools are disabled. Enable them in the Prism MCP panel first."), nil
	}
	if tool == "get_live_stats" {
		return selfmcp.JSONResult(stats.Global.GetSnapshot()), nil
	}

	base, token := p.controlPlane()
	if token == "" {
		return selfmcp.ErrorResult("Prism's control plane is unavailable: the proxy was not started by the tray process."), nil
	}
	payload, err := json.Marshal(selfmcp.CallRequest{
		Tool:      tool,
		Agent:     agent,
		Arguments: args,
	})
	if err != nil {
		return selfmcp.ErrorResult("failed to encode Prism tool request"), nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/internal/self-mcp/call", bytes.NewReader(payload))
	if err != nil {
		return selfmcp.ErrorResult("failed to build Prism control request"), nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(selfMCPTokenHeader, token)

	resp, err := p.client.Do(req)
	if err != nil {
		return selfmcp.ErrorResult("Prism control plane is unreachable: " + err.Error()), nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, selfMCPMaxBody))
	if err != nil {
		return selfmcp.ErrorResult("failed to read the Prism control plane response"), nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 400 {
			msg = msg[:400] + "..."
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return selfmcp.ErrorResult(fmt.Sprintf("Prism control plane returned HTTP %d: %s", resp.StatusCode, msg)), nil
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return selfmcp.ErrorResult("Prism control plane returned an empty result"), nil
	}

	if tool == "restart_proxy" {
		var parsed struct {
			IsError bool `json:"isError"`
		}
		if json.Unmarshal(body, &parsed) == nil && !parsed.IsError {
			time.AfterFunc(800*time.Millisecond, func() { p.restartProxy(base, token) })
		}
	}
	return json.RawMessage(body), nil
}

func (p *PrismSelfTools) controlPlane() (base, token string) {
	port := os.Getenv("PRISM_ADMIN_PORT")
	if port == "" {
		port = "8765"
	}
	return "http://127.0.0.1:" + port, os.Getenv("PRISM_INTERNAL_TOKEN")
}

func (p *PrismSelfTools) restartProxy(base, token string) {
	req, err := http.NewRequest(http.MethodPost, base+"/internal/self-mcp/restart", nil)
	if err != nil {
		return
	}
	req.Header.Set(selfMCPTokenHeader, token)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

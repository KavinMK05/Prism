package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"ollama-proxy/internal/agents"
	"ollama-proxy/internal/config"
	"ollama-proxy/internal/desktop"
	"ollama-proxy/internal/platform"
	"ollama-proxy/internal/search"
	"ollama-proxy/internal/selfmcp"
)

const selfMCPTokenHeader = "X-Prism-Internal-Token"

var selfMCPToken string

// ensureSelfMCPToken makes sure the tray and its proxy child share an internal
// control-plane token. The value lives only in the process environment.
func ensureSelfMCPToken() string {
	if token := os.Getenv("PRISM_INTERNAL_TOKEN"); token != "" {
		selfMCPToken = token
		return token
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		selfMCPToken = fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	} else {
		selfMCPToken = hex.EncodeToString(buf)
	}
	_ = os.Setenv("PRISM_INTERNAL_TOKEN", selfMCPToken)
	return selfMCPToken
}

func selfMCPTokenMatches(r *http.Request) bool {
	expected := selfMCPToken
	if expected == "" {
		expected = os.Getenv("PRISM_INTERNAL_TOKEN")
	}
	provided := r.Header.Get(selfMCPTokenHeader)
	if expected == "" || provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func handleSelfMCPCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	if !selfMCPTokenMatches(r) {
		writeJSONError(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req selfmcp.CallRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeJSONError(w, "invalid JSON: "+err.Error(), 400)
		return
	}
	raw, ok := dispatchSelfTool(r.Context(), req.Tool, req.Arguments)
	if !ok {
		writeJSONError(w, "unknown Prism tool", 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func handleSelfMCPRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	if !selfMCPTokenMatches(r) {
		writeJSONError(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	desktop.StopProxyProcess()
	time.Sleep(500 * time.Millisecond)
	desktop.StartProxyProcess()
	time.Sleep(500 * time.Millisecond)
	desktop.UpdateMenu(desktop.IsProxyRunning())
	encodeJSON(w, map[string]interface{}{"status": "ok", "running": desktop.IsProxyRunning()})
}

type selfToolHandler func(context.Context, json.RawMessage) (interface{}, error)

var selfToolHandlers = map[string]selfToolHandler{
	"get_status":              selfToolGetStatus,
	"get_settings":            selfToolGetSettings,
	"list_providers":          selfToolListProviders,
	"list_models":             selfToolListModels,
	"search_available_models": selfToolSearchAvailableModels,
	"get_model_info":          selfToolGetModelInfo,
	"get_live_stats":          selfToolLiveStatsUnavailable,
	"get_stats_history":       selfToolGetStatsHistory,
	"get_stats_filters":       selfToolGetStatsFilters,
	"set_default_model":       selfToolSetDefaultModel,
	"add_model":               selfToolAddModel,
	"update_model":            selfToolUpdateModel,
	"remove_model":            selfToolRemoveModel,
	"set_model_alias":         selfToolSetModelAlias,
	"remove_model_alias":      selfToolRemoveModelAlias,
	"set_default_provider":    selfToolSetDefaultProvider,
	"add_provider":            selfToolAddProvider,
	"update_provider":         selfToolUpdateProvider,
	"set_provider_api_key":    selfToolSetProviderAPIKey,
	"remove_provider":         selfToolRemoveProvider,
	"update_settings":         selfToolUpdateSettings,
	"clear_stats":             selfToolClearStats,
	"restart_proxy":           selfToolRestartProxy,
}

func dispatchSelfTool(ctx context.Context, tool string, args json.RawMessage) (json.RawMessage, bool) {
	handler, ok := selfToolHandlers[tool]
	if !ok {
		return nil, false
	}
	v, err := handler(ctx, args)
	if err != nil {
		return selfmcp.ErrorResult(err.Error()), true
	}
	return selfmcp.JSONResult(v), true
}

func decodeSelfArgs(raw json.RawMessage, v interface{}) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		trimmed = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func requireConfirm(confirm bool, action string) error {
	if !confirm {
		return fmt.Errorf("%s requires confirm=true", action)
	}
	return nil
}

func selfToolGetStatus(_ context.Context, _ json.RawMessage) (interface{}, error) {
	cfg := config.Load()
	remap := config.LoadModelRemapping()
	proxyPort := os.Getenv("PRISM_PORT")
	if proxyPort == "" {
		proxyPort = "11434"
	}
	adminPort := os.Getenv("PRISM_ADMIN_PORT")
	if adminPort == "" {
		adminPort = "8765"
	}
	prismEnabled := cfg.MCP != nil && cfg.MCP.PrismEnabled()
	prismWrites := cfg.MCP != nil && cfg.MCP.PrismAllowWrites()
	return map[string]interface{}{
		"version":          desktop.Version(),
		"proxy_running":    desktop.IsProxyRunning(),
		"proxy_port":       proxyPort,
		"admin_port":       adminPort,
		"default_provider": cfg.DefaultProvider,
		"default_model":    remap.DefaultModel,
		"providers":        len(selfProviderList(cfg)),
		"models":           len(remap.KnownModels),
		"aliases":          len(remap.Aliases),
		"self_mcp": map[string]interface{}{
			"enabled":      prismEnabled,
			"allow_writes": prismWrites,
		},
	}, nil
}

func selfToolGetSettings(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Sections []string `json:"sections"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	valid := map[string]bool{
		"general": true, "providers": true, "search": true, "mcp": true, "agents": true,
	}
	wanted := map[string]bool{}
	if len(args.Sections) == 0 {
		for k := range valid {
			wanted[k] = true
		}
	} else {
		for _, s := range args.Sections {
			s = strings.ToLower(strings.TrimSpace(s))
			if !valid[s] {
				return nil, fmt.Errorf("unknown settings section %q", s)
			}
			wanted[s] = true
		}
	}

	cfg := config.Load()
	out := map[string]interface{}{}
	if wanted["general"] {
		remap := config.LoadModelRemapping()
		out["general"] = map[string]interface{}{
			"default_provider":      cfg.DefaultProvider,
			"default_model":         remap.DefaultModel,
			"debug_logs":            cfg.DebugLogs,
			"uncoalesce_turns":      cfg.UncoalesceTurnsEnabled(),
			"analytics_opt_out":     cfg.AnalyticsOptOut,
			"analytics_notice_seen": cfg.AnalyticsNoticeSeen,
			"searxng_autostart":     cfg.SearXNGAutoStart,
			"autostart":             platform.IsAutoStartEnabled(),
		}
	}
	if wanted["providers"] {
		out["providers"] = selfProviderList(cfg)
	}
	if wanted["search"] {
		out["search"] = search.AdminConfigView(cfg.Search)
	}
	if wanted["mcp"] {
		out["mcp"] = selfMCPSettingsView(cfg)
	}
	if wanted["agents"] {
		out["agents"] = selfAgentsView(cfg)
	}
	return out, nil
}

func selfToolListProviders(_ context.Context, _ json.RawMessage) (interface{}, error) {
	cfg := config.Load()
	return map[string]interface{}{
		"default_provider": cfg.DefaultProvider,
		"providers":        selfProviderList(cfg),
	}, nil
}

func selfProviderList(cfg *config.Config) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, 2+len(cfg.CustomProviders)+len(cfg.OAuthAccounts))
	defaultProvider := cfg.DefaultProvider
	addBuiltin := func(p *config.ProviderConfig, fallbackName string) {
		if p == nil {
			return
		}
		info, _ := cfg.GetProviderByID(p.ID)
		name := p.Name
		if name == "" {
			name = fallbackName
		}
		hasKey := false
		baseURL := p.BaseURL
		if info != nil {
			hasKey = info.APIKey != ""
		}
		out = append(out, map[string]interface{}{
			"id":          p.ID,
			"name":        name,
			"base_url":    baseURL,
			"type":        "builtin",
			"has_api_key": hasKey,
			"is_default":  p.ID == defaultProvider,
		})
	}
	addBuiltin(cfg.OllamaCloud, "Ollama Cloud")
	addBuiltin(cfg.OpenCodeGo, "OpenCode Go")
	for _, p := range cfg.CustomProviders {
		if p == nil {
			continue
		}
		out = append(out, map[string]interface{}{
			"id":          p.ID,
			"name":        p.Name,
			"base_url":    p.BaseURL,
			"type":        "custom",
			"has_api_key": p.APIKey != "",
			"is_default":  p.ID == defaultProvider,
		})
	}
	for _, a := range cfg.OAuthAccounts {
		if a == nil {
			continue
		}
		name := a.Label
		if name == "" {
			name = a.ID
		}
		out = append(out, map[string]interface{}{
			"id":                a.ID,
			"name":              name,
			"type":              "oauth",
			"provider":          a.Provider,
			"active":            a.Active,
			"plan_tier":         a.PlanTier,
			"has_access_token":  a.AccessToken != "",
			"has_refresh_token": a.RefreshToken != "",
			"is_default":        a.ID == defaultProvider,
		})
	}
	return out
}

func selfMCPSettingsView(cfg *config.Config) map[string]interface{} {
	mcpCfg := cfg.MCP
	if mcpCfg == nil {
		mcpCfg = &config.MCPConfig{}
	}
	servers := make([]map[string]interface{}, 0, len(mcpCfg.Servers))
	for _, s := range mcpCfg.Servers {
		if s == nil {
			continue
		}
		servers = append(servers, map[string]interface{}{
			"id":              s.ID,
			"name":            s.Name,
			"enabled":         s.Enabled,
			"transport":       s.Transport,
			"source":          s.Source,
			"auth_mode":       s.AuthMode,
			"tool_allowlist":  s.ToolAllowlist,
			"has_oauth_token": s.OAuth != nil && s.OAuth.AccessToken != "",
		})
	}
	agentsFor := map[string][]string{}
	for agent, ids := range mcpCfg.AgentServers {
		agentsFor[agent] = append([]string(nil), ids...)
	}
	return map[string]interface{}{
		"idle_timeout_sec":       mcpCfg.IdleTimeoutSec,
		"client_id_metadata_url": mcpCfg.ClientIDMetadataURL,
		"auto_connect":           mcpCfg.AutoConnectEnabled(),
		"prism": map[string]interface{}{
			"enabled":      mcpCfg.PrismEnabled(),
			"allow_writes": mcpCfg.PrismAllowWrites(),
		},
		"agent_servers": agentsFor,
		"servers":       servers,
	}
}

func selfAgentsView(cfg *config.Config) map[string]interface{} {
	integrations := map[string]interface{}{}
	if cfg.AgentIntegrations != nil {
		integrations["claude_code_tiers"] = cfg.AgentIntegrations.ClaudeCodeTiers
		integrations["auto_sync"] = cfg.AgentIntegrations.AutoSync
		integrations["auto_sync_migrated"] = cfg.AgentIntegrations.AutoSyncMigrated
	}
	list := make([]map[string]interface{}, 0, len(agents.AllAgentIDs()))
	for _, id := range agents.AllAgentIDs() {
		list = append(list, map[string]interface{}{
			"id":            id,
			"name":          agents.AgentDisplayName(id),
			"installed":     agentInstalledForMCP(id),
			"mcp_supported": agents.AgentMCPSupported(id),
			"mcp_active":    agents.AgentMCPActive(id),
		})
	}
	return map[string]interface{}{
		"integrations": integrations,
		"agents":       list,
	}
}

func selfToolListModels(_ context.Context, _ json.RawMessage) (interface{}, error) {
	remap := config.LoadModelRemapping()
	aliasesByTarget := map[string][]string{}
	for alias, target := range remap.Aliases {
		aliasesByTarget[target] = append(aliasesByTarget[target], alias)
	}
	for target := range aliasesByTarget {
		sort.Strings(aliasesByTarget[target])
	}
	models := make([]map[string]interface{}, 0, len(remap.KnownModels))
	for _, m := range remap.KnownModels {
		routeKey := config.ModelRouteKey(m)
		aliases := append([]string(nil), aliasesByTarget[m.ID]...)
		for _, a := range aliasesByTarget[routeKey] {
			if !containsString(aliases, a) {
				aliases = append(aliases, a)
			}
		}
		sort.Strings(aliases)
		entry := map[string]interface{}{
			"id":                     m.ID,
			"provider":               m.Provider,
			"route_key":              routeKey,
			"api":                    m.API,
			"reasoning":              m.Reasoning,
			"reasoning_effort":       m.ReasoningEffort,
			"reasoning_preservation": m.ReasoningPreservation,
			"context_length":         m.ContextLength,
			"max_output_tokens":      m.MaxOutputTokens,
			"capabilities":           m.Capabilities,
			"is_default":             m.ID == remap.DefaultModel || routeKey == remap.DefaultModel,
			"aliases":                aliases,
		}
		models = append(models, entry)
	}
	return map[string]interface{}{
		"default_model": remap.DefaultModel,
		"aliases":       remap.Aliases,
		"models":        models,
	}, nil
}

func containsString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func selfToolSearchAvailableModels(ctx context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Provider string `json:"provider"`
		Query    string `json:"query"`
		Limit    int    `json:"limit"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	cfg := config.Load()
	provider := strings.TrimSpace(args.Provider)
	if provider == "" {
		provider = cfg.DefaultProvider
	}
	if _, err := cfg.GetProviderByID(provider); err != nil {
		return nil, fmt.Errorf("unknown provider %q", provider)
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	query := strings.TrimSpace(args.Query)

	var (
		results []map[string]string
		source  string
		err     error
	)
	if provider == "ollama_cloud" {
		source = "ollama_cloud"
		results, err = fetchOllamaCloudSearch(query)
	} else if p := findCustomProvider(cfg, provider); p != nil {
		source = "provider_models"
		results, err = probeCustomProviderModels(ctx, provider, p.BaseURL, p.APIKey, query, limit)
	} else {
		source = "models.dev"
		results, err = fetchModelsDevSearch(query, provider)
	}
	if err != nil {
		return nil, err
	}
	if len(results) > limit {
		results = results[:limit]
	}
	for _, r := range results {
		if r != nil {
			r["provider"] = provider
		}
	}
	return map[string]interface{}{
		"provider": provider,
		"source":   source,
		"count":    len(results),
		"models":   results,
	}, nil
}

func findCustomProvider(cfg *config.Config, id string) *config.ProviderConfig {
	for _, p := range cfg.CustomProviders {
		if p != nil && p.ID == id {
			return p
		}
	}
	return nil
}

func probeCustomProviderModels(ctx context.Context, provider, baseURL, apiKey, query string, limit int) ([]map[string]string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("provider %q has no base URL", provider)
	}
	endpoint := base + "/v1/models"
	if strings.HasSuffix(base, "/v1") {
		endpoint = base + "/models"
	}
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid provider models URL: %v", err)
	}
	req.Header.Set("Accept", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to query %s /v1/models: %v", provider, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s model list", provider)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s /v1/models returned status %d", provider, resp.StatusCode)
	}
	type modelItem struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Model string `json:"model"`
	}
	var parsed struct {
		Data   []modelItem `json:"data"`
		Models []modelItem `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("failed to parse %s model list", provider)
	}
	items := parsed.Data
	if len(items) == 0 {
		items = parsed.Models
	}
	q := strings.ToLower(query)
	seen := map[string]bool{}
	results := make([]map[string]string, 0, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = strings.TrimSpace(item.Model)
		}
		if id == "" {
			id = strings.TrimSpace(item.Name)
		}
		if id == "" || seen[id] {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if q != "" && !strings.Contains(strings.ToLower(id), q) && !strings.Contains(strings.ToLower(name), q) {
			continue
		}
		seen[id] = true
		results = append(results, map[string]string{"id": id, "name": name})
	}
	sort.Slice(results, func(i, j int) bool { return results[i]["id"] < results[j]["id"] })
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func selfToolGetModelInfo(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ID)
	if id == "" {
		return nil, fmt.Errorf("id is required")
	}
	cfg := config.Load()
	provider := strings.TrimSpace(args.Provider)
	if provider == "" {
		provider = cfg.DefaultProvider
	}
	if _, err := cfg.GetProviderByID(provider); err != nil {
		return nil, fmt.Errorf("unknown provider %q", provider)
	}
	result, err := FetchModelInfo(id, provider)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return map[string]interface{}{"found": false, "id": id, "provider": provider}, nil
	}
	return map[string]interface{}{
		"found":              true,
		"id":                 result.ID,
		"name":               result.Name,
		"provider_id":        result.ProviderID,
		"provider":           provider,
		"context_length":     result.ContextLength,
		"max_output_tokens":  result.MaxOutputTokens,
		"reasoning":          result.Reasoning,
		"tool_calling":       result.ToolCall,
		"structured_outputs": result.StructuredOutput,
		"vision":             result.Vision,
		"reasoning_effort":   result.ReasoningEffort,
	}, nil
}

func selfToolLiveStatsUnavailable(_ context.Context, _ json.RawMessage) (interface{}, error) {
	return nil, fmt.Errorf("live stats are served by the proxy process")
}

func selfToolGetStatsHistory(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		From     string `json:"from"`
		To       string `json:"to"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Client   string `json:"client"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	payload := statsHistoryPayload(args.From, args.To, args.Provider, args.Model, args.Client)
	delete(payload, "heatmap_tokens")
	return payload, nil
}

func selfToolGetStatsFilters(_ context.Context, _ json.RawMessage) (interface{}, error) {
	return statsFiltersPayload(), nil
}

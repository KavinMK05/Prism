package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"ollama-proxy/internal/agents"
	"ollama-proxy/internal/config"
	"ollama-proxy/internal/db"
	"ollama-proxy/internal/platform"
)

var modelRemapMu sync.Mutex

func normalizeModelRemap(cfg *config.Config, remap *config.ModelRemapping) {
	if remap.KnownModels == nil {
		remap.KnownModels = []config.ModelEntry{}
	}
	if remap.Aliases == nil {
		remap.Aliases = map[string]string{}
	}
	for i := range remap.KnownModels {
		if remap.KnownModels[i].Provider == "" {
			remap.KnownModels[i].Provider = cfg.DefaultProvider
		}
		if remap.KnownModels[i].API != "chat_completions" && remap.KnownModels[i].API != "responses" {
			remap.KnownModels[i].API = ""
		}
		if remap.KnownModels[i].API == "" {
			if cfg.IsCodexProviderID(remap.KnownModels[i].Provider) {
				remap.KnownModels[i].API = "responses"
			} else {
				remap.KnownModels[i].API = "chat_completions"
			}
		}
	}
	remap.DefaultModel = remap.ResolvableDefaultModel()
}

func mutateModelRemap(fn func(cfg *config.Config, remap *config.ModelRemapping) error) (*config.ModelRemapping, error) {
	modelRemapMu.Lock()
	defer modelRemapMu.Unlock()
	cfg := config.Load()
	remap := config.LoadModelRemapping()
	if err := fn(cfg, remap); err != nil {
		return nil, err
	}
	normalizeModelRemap(cfg, remap)
	if err := config.SaveModelRemapping(remap); err != nil {
		return nil, fmt.Errorf("save failed: %v", err)
	}
	reloadProxyModelRemap()
	syncAgentsAfterModelChange()
	return remap, nil
}

func syncAgentsAfterModelChange() {
	port := agents.ProxyPortFromEnv()
	agents.SyncCodexDesktop(port)
	agents.SyncAgents(port)
}

func publishConfigAndReload(cfg *config.Config) {
	if cfg != nil {
		// Publish swaps the tray's live config without firing the restart hook;
		// the proxy is hot-reloaded through the reload endpoint instead.
		config.Publish(cfg)
	}
	reloadProxyModelRemap()
}

func findModelIndex(remap *config.ModelRemapping, id, provider string) int {
	for i := range remap.KnownModels {
		m := remap.KnownModels[i]
		if m.ID == id && m.Provider == provider {
			return i
		}
	}
	return -1
}

func findModelTarget(remap *config.ModelRemapping, target string) int {
	for i := range remap.KnownModels {
		m := remap.KnownModels[i]
		if target == m.ID || target == config.ModelRouteKey(m) {
			return i
		}
	}
	return -1
}

func selfModelView(m config.ModelEntry, defaultModel string) map[string]interface{} {
	routeKey := config.ModelRouteKey(m)
	return map[string]interface{}{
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
		"is_default":             m.ID == defaultModel || routeKey == defaultModel,
	}
}

func cloneCapabilities(c *config.ModelCapabilities) *config.ModelCapabilities {
	if c == nil {
		return nil
	}
	cp := *c
	return &cp
}

func validateModelAPI(api string) error {
	if api == "" || api == "chat_completions" || api == "responses" {
		return nil
	}
	return fmt.Errorf("api must be \"chat_completions\" or \"responses\"")
}

func validateReasoningPreservation(v string) error {
	switch v {
	case "", "always", "never":
		return nil
	default:
		return fmt.Errorf("reasoning_preservation must be \"always\", \"never\", or empty")
	}
}

func selfToolSetDefaultModel(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Model string `json:"model"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	target := strings.TrimSpace(args.Model)
	if target == "" {
		return nil, fmt.Errorf("model is required")
	}
	remap, err := mutateModelRemap(func(cfg *config.Config, remap *config.ModelRemapping) error {
		if findModelTarget(remap, target) < 0 {
			return fmt.Errorf("model %q is not configured; use list_models or add_model first", target)
		}
		remap.DefaultModel = target
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":        "ok",
		"default_model": remap.DefaultModel,
	}, nil
}

func selfToolAddModel(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		ID                    string                    `json:"id"`
		Provider              string                    `json:"provider"`
		API                   string                    `json:"api"`
		ContextLength         int                       `json:"context_length"`
		MaxOutputTokens       int                       `json:"max_output_tokens"`
		Reasoning             *bool                     `json:"reasoning"`
		ReasoningEffort       []string                  `json:"reasoning_effort"`
		ReasoningPreservation string                    `json:"reasoning_preservation"`
		Capabilities          *config.ModelCapabilities `json:"capabilities"`
		FetchMetadata         *bool                     `json:"fetch_metadata"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ID)
	provider := strings.TrimSpace(args.Provider)
	if id == "" {
		return nil, fmt.Errorf("id is required")
	}
	if provider == "" {
		return nil, fmt.Errorf("provider is required")
	}
	if err := validateModelAPI(args.API); err != nil {
		return nil, err
	}
	if err := validateReasoningPreservation(args.ReasoningPreservation); err != nil {
		return nil, err
	}
	cfg := config.Load()
	if _, err := cfg.GetProviderByID(provider); err != nil {
		return nil, fmt.Errorf("unknown provider %q", provider)
	}

	entry := config.ModelEntry{
		ID:                    id,
		Provider:              provider,
		API:                   args.API,
		ContextLength:         args.ContextLength,
		MaxOutputTokens:       args.MaxOutputTokens,
		ReasoningEffort:       append([]string(nil), args.ReasoningEffort...),
		ReasoningPreservation: args.ReasoningPreservation,
		Capabilities:          cloneCapabilities(args.Capabilities),
	}
	if args.Reasoning != nil {
		entry.Reasoning = *args.Reasoning
	}

	fetchMetadata := args.FetchMetadata == nil || *args.FetchMetadata
	needMetadata := args.ContextLength == 0 || args.MaxOutputTokens == 0 ||
		args.Reasoning == nil || args.ReasoningEffort == nil || args.Capabilities == nil
	warning := ""
	if fetchMetadata && needMetadata {
		info, err := FetchModelInfo(id, provider)
		if err != nil {
			warning = "metadata lookup failed: " + err.Error()
		} else if info != nil {
			if args.ContextLength == 0 {
				entry.ContextLength = info.ContextLength
			}
			if args.MaxOutputTokens == 0 {
				entry.MaxOutputTokens = info.MaxOutputTokens
			}
			if args.Reasoning == nil {
				entry.Reasoning = info.Reasoning
			}
			if args.ReasoningEffort == nil && len(info.ReasoningEffort) > 0 {
				entry.ReasoningEffort = append([]string(nil), info.ReasoningEffort...)
			}
			if args.Capabilities == nil {
				entry.Capabilities = &config.ModelCapabilities{
					ToolCalling:       info.ToolCall,
					StructuredOutputs: info.StructuredOutput,
					Vision:            info.Vision,
				}
			}
		}
	}

	remap, err := mutateModelRemap(func(cfg *config.Config, remap *config.ModelRemapping) error {
		if _, err := cfg.GetProviderByID(provider); err != nil {
			return fmt.Errorf("unknown provider %q", provider)
		}
		if findModelIndex(remap, id, provider) >= 0 {
			return fmt.Errorf("model %s already exists for provider %s", id, provider)
		}
		remap.KnownModels = append(remap.KnownModels, entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	idx := findModelIndex(remap, id, provider)
	out := map[string]interface{}{
		"status":        "ok",
		"model":         selfModelView(remap.KnownModels[idx], remap.DefaultModel),
		"default_model": remap.DefaultModel,
	}
	if warning != "" {
		out["metadata_warning"] = warning
	}
	return out, nil
}

func selfToolUpdateModel(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		ID                    string                    `json:"id"`
		Provider              string                    `json:"provider"`
		API                   *string                   `json:"api"`
		ContextLength         *int                      `json:"context_length"`
		MaxOutputTokens       *int                      `json:"max_output_tokens"`
		Reasoning             *bool                     `json:"reasoning"`
		ReasoningEffort       *[]string                 `json:"reasoning_effort"`
		ReasoningPreservation *string                   `json:"reasoning_preservation"`
		Capabilities          *config.ModelCapabilities `json:"capabilities"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ID)
	provider := strings.TrimSpace(args.Provider)
	if id == "" || provider == "" {
		return nil, fmt.Errorf("id and provider are required")
	}
	if args.API != nil {
		if err := validateModelAPI(*args.API); err != nil {
			return nil, err
		}
	}
	if args.ReasoningPreservation != nil {
		if err := validateReasoningPreservation(*args.ReasoningPreservation); err != nil {
			return nil, err
		}
	}
	if args.ContextLength != nil && *args.ContextLength < 0 {
		return nil, fmt.Errorf("context_length cannot be negative")
	}
	if args.MaxOutputTokens != nil && *args.MaxOutputTokens < 0 {
		return nil, fmt.Errorf("max_output_tokens cannot be negative")
	}
	if args.API == nil && args.ContextLength == nil && args.MaxOutputTokens == nil &&
		args.Reasoning == nil && args.ReasoningEffort == nil &&
		args.ReasoningPreservation == nil && args.Capabilities == nil {
		return nil, fmt.Errorf("no fields to update")
	}
	remap, err := mutateModelRemap(func(_ *config.Config, remap *config.ModelRemapping) error {
		idx := findModelIndex(remap, id, provider)
		if idx < 0 {
			return fmt.Errorf("model %s is not configured for provider %s", id, provider)
		}
		m := &remap.KnownModels[idx]
		if args.API != nil {
			m.API = *args.API
		}
		if args.ContextLength != nil {
			m.ContextLength = *args.ContextLength
		}
		if args.MaxOutputTokens != nil {
			m.MaxOutputTokens = *args.MaxOutputTokens
		}
		if args.Reasoning != nil {
			m.Reasoning = *args.Reasoning
		}
		if args.ReasoningEffort != nil {
			m.ReasoningEffort = append([]string(nil), (*args.ReasoningEffort)...)
		}
		if args.ReasoningPreservation != nil {
			m.ReasoningPreservation = *args.ReasoningPreservation
		}
		if args.Capabilities != nil {
			m.Capabilities = cloneCapabilities(args.Capabilities)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	idx := findModelIndex(remap, id, provider)
	return map[string]interface{}{
		"status":        "ok",
		"model":         selfModelView(remap.KnownModels[idx], remap.DefaultModel),
		"default_model": remap.DefaultModel,
	}, nil
}

func selfToolRemoveModel(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
		Confirm  bool   `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ID)
	provider := strings.TrimSpace(args.Provider)
	if id == "" || provider == "" {
		return nil, fmt.Errorf("id and provider are required")
	}
	if err := requireConfirm(args.Confirm, "remove_model"); err != nil {
		return nil, err
	}
	removedAliases := []string{}
	remap, err := mutateModelRemap(func(_ *config.Config, remap *config.ModelRemapping) error {
		idx := findModelIndex(remap, id, provider)
		if idx < 0 {
			return fmt.Errorf("model %s is not configured for provider %s", id, provider)
		}
		entry := remap.KnownModels[idx]
		remap.KnownModels = append(remap.KnownModels[:idx], remap.KnownModels[idx+1:]...)
		routeKey := config.ModelRouteKey(entry)
		for alias, target := range remap.Aliases {
			if target == entry.ID || target == routeKey {
				delete(remap.Aliases, alias)
				removedAliases = append(removedAliases, alias)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":          "ok",
		"removed_model":   id,
		"provider":        provider,
		"removed_aliases": removedAliases,
		"default_model":   remap.DefaultModel,
	}, nil
}

func selfToolSetModelAlias(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Alias   string `json:"alias"`
		Model   string `json:"model"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	alias := strings.TrimSpace(args.Alias)
	target := strings.TrimSpace(args.Model)
	if alias == "" || target == "" {
		return nil, fmt.Errorf("alias and model are required")
	}
	remap, err := mutateModelRemap(func(cfg *config.Config, remap *config.ModelRemapping) error {
		if findModelTarget(remap, target) < 0 {
			return fmt.Errorf("model %q is not configured", target)
		}
		if existing, ok := remap.Aliases[alias]; ok && existing != target {
			if err := requireConfirm(args.Confirm, "overwriting alias "+alias); err != nil {
				return err
			}
		}
		remap.Aliases[alias] = target
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":  "ok",
		"alias":   alias,
		"target":  remap.Aliases[alias],
		"aliases": remap.Aliases,
	}, nil
}

func selfToolRemoveModelAlias(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Alias   string `json:"alias"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	alias := strings.TrimSpace(args.Alias)
	if alias == "" {
		return nil, fmt.Errorf("alias is required")
	}
	if err := requireConfirm(args.Confirm, "remove_model_alias"); err != nil {
		return nil, err
	}
	remap, err := mutateModelRemap(func(_ *config.Config, remap *config.ModelRemapping) error {
		if _, ok := remap.Aliases[alias]; !ok {
			return fmt.Errorf("alias %q does not exist", alias)
		}
		delete(remap.Aliases, alias)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":  "ok",
		"aliases": remap.Aliases,
	}, nil
}

func selfToolSetDefaultProvider(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Provider string `json:"provider"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	provider := strings.TrimSpace(args.Provider)
	if provider == "" {
		return nil, fmt.Errorf("provider is required")
	}
	cfg, err := config.Update(func(fresh *config.Config) error {
		if _, err := fresh.GetProviderByID(provider); err != nil {
			return fmt.Errorf("unknown provider %q", provider)
		}
		fresh.DefaultProvider = provider
		for _, a := range fresh.OAuthAccounts {
			if a != nil {
				a.Active = a.ID == provider
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	publishConfigAndReload(cfg)
	return map[string]interface{}{
		"status":           "ok",
		"default_provider": cfg.DefaultProvider,
	}, nil
}

func selfToolAddProvider(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Name    string `json:"name"`
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Name)
	baseURL := strings.TrimSpace(args.BaseURL)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if baseURL == "" {
		return nil, fmt.Errorf("base_url is required")
	}
	if err := config.ValidateBaseURL(baseURL); err != nil {
		return nil, fmt.Errorf("invalid base_url: %v", err)
	}
	var id string
	cfg, err := config.Update(func(fresh *config.Config) error {
		id = config.GenerateProviderID(name)
		fresh.CustomProviders = append(fresh.CustomProviders, &config.ProviderConfig{
			ID:      id,
			Name:    name,
			BaseURL: baseURL,
			APIKey:  args.APIKey,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	publishConfigAndReload(cfg)
	return map[string]interface{}{
		"status":   "ok",
		"provider": selfProviderByID(cfg, id),
	}, nil
}

func selfProviderByID(cfg *config.Config, id string) map[string]interface{} {
	for _, p := range selfProviderList(cfg) {
		if p["id"] == id {
			return p
		}
	}
	return nil
}

func selfProviderTarget(cfg *config.Config, id string) (*config.ProviderConfig, string, error) {
	for _, a := range cfg.OAuthAccounts {
		if a != nil && a.ID == id {
			return nil, "oauth", fmt.Errorf("OAuth accounts cannot be changed through Prism self tools")
		}
	}
	switch id {
	case "ollama_cloud":
		return cfg.OllamaCloud, "builtin", nil
	case "opencode_go":
		return cfg.OpenCodeGo, "builtin", nil
	}
	if p := findCustomProvider(cfg, id); p != nil {
		return p, "custom", nil
	}
	return nil, "", fmt.Errorf("unknown provider %q", id)
}

func selfToolUpdateProvider(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		ProviderID string `json:"provider_id"`
		Name       string `json:"name"`
		BaseURL    string `json:"base_url"`
		Confirm    bool   `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ProviderID)
	if id == "" {
		return nil, fmt.Errorf("provider_id is required")
	}
	if strings.TrimSpace(args.Name) == "" && strings.TrimSpace(args.BaseURL) == "" {
		return nil, fmt.Errorf("no fields to update")
	}
	cfg, err := config.Update(func(fresh *config.Config) error {
		p, _, err := selfProviderTarget(fresh, id)
		if err != nil {
			return err
		}
		if name := strings.TrimSpace(args.Name); name != "" {
			p.Name = name
		}
		if rawURL := strings.TrimSpace(args.BaseURL); rawURL != "" {
			if err := config.ValidateBaseURL(rawURL); err != nil {
				return fmt.Errorf("invalid base_url: %v", err)
			}
			if p.BaseURL != rawURL {
				if err := requireConfirm(args.Confirm, "changing a provider base URL"); err != nil {
					return err
				}
				p.BaseURL = rawURL
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	publishConfigAndReload(cfg)
	return map[string]interface{}{
		"status":   "ok",
		"provider": selfProviderByID(cfg, id),
	}, nil
}

func selfToolSetProviderAPIKey(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		ProviderID string `json:"provider_id"`
		APIKey     string `json:"api_key"`
		Confirm    bool   `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ProviderID)
	if id == "" {
		return nil, fmt.Errorf("provider_id is required")
	}
	key := strings.TrimSpace(args.APIKey)
	if key == "" {
		return nil, fmt.Errorf("api_key is required")
	}
	if err := requireConfirm(args.Confirm, "set_provider_api_key"); err != nil {
		return nil, err
	}
	cfg, err := config.Update(func(fresh *config.Config) error {
		p, _, err := selfProviderTarget(fresh, id)
		if err != nil {
			return err
		}
		p.APIKey = key
		return nil
	})
	if err != nil {
		return nil, err
	}
	publishConfigAndReload(cfg)
	return map[string]interface{}{
		"status":      "ok",
		"provider":    selfProviderByID(cfg, id),
		"api_key_set": true,
	}, nil
}

func selfToolRemoveProvider(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		ProviderID string `json:"provider_id"`
		Confirm    bool   `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ProviderID)
	if id == "" {
		return nil, fmt.Errorf("provider_id is required")
	}
	if err := requireConfirm(args.Confirm, "remove_provider"); err != nil {
		return nil, err
	}
	cfg, err := config.Update(func(fresh *config.Config) error {
		if _, kind, err := selfProviderTarget(fresh, id); err != nil {
			return err
		} else if kind != "custom" {
			return fmt.Errorf("only custom providers can be removed through Prism self tools")
		}
		kept := make([]*config.ProviderConfig, 0, len(fresh.CustomProviders))
		for _, p := range fresh.CustomProviders {
			if p != nil && p.ID == id {
				continue
			}
			kept = append(kept, p)
		}
		fresh.CustomProviders = kept
		if fresh.DefaultProvider == id {
			fresh.DefaultProvider = "ollama_cloud"
			for _, a := range fresh.OAuthAccounts {
				if a != nil {
					a.Active = false
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := removeProviderModels(map[string]struct{}{id: {}}); err != nil {
		return nil, fmt.Errorf("provider removed but model cleanup failed: %v", err)
	}
	publishConfigAndReload(cfg)
	return map[string]interface{}{
		"status":           "ok",
		"removed_provider": id,
	}, nil
}

func selfToolUpdateSettings(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		DebugLogs       *bool `json:"debug_logs"`
		UncoalesceTurns *bool `json:"uncoalesce_turns"`
		Autostart       *bool `json:"autostart"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	if args.DebugLogs == nil && args.UncoalesceTurns == nil && args.Autostart == nil {
		return nil, fmt.Errorf("no settings provided")
	}
	if args.Autostart != nil {
		if err := platform.SetAutoStart(*args.Autostart); err != nil {
			return nil, fmt.Errorf("failed to update autostart: %v", err)
		}
	}
	cfgChanged := args.DebugLogs != nil || args.UncoalesceTurns != nil
	var cfg *config.Config
	if cfgChanged {
		var err error
		cfg, err = config.Update(func(fresh *config.Config) error {
			if args.DebugLogs != nil {
				fresh.DebugLogs = *args.DebugLogs
			}
			if args.UncoalesceTurns != nil {
				v := *args.UncoalesceTurns
				fresh.UncoalesceTurns = &v
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		publishConfigAndReload(cfg)
	} else {
		cfg = config.Load()
	}
	return map[string]interface{}{
		"status":           "ok",
		"debug_logs":       cfg.DebugLogs,
		"uncoalesce_turns": cfg.UncoalesceTurnsEnabled(),
		"autostart":        platform.IsAutoStartEnabled(),
	}, nil
}

func selfToolClearStats(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	if err := requireConfirm(args.Confirm, "clear_stats"); err != nil {
		return nil, err
	}
	if err := db.ClearAllStats(); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":  "ok",
		"cleared": true,
		"note":    "Persisted history was cleared; in-memory live counters reset on the next proxy restart.",
	}, nil
}

func selfToolRestartProxy(_ context.Context, raw json.RawMessage) (interface{}, error) {
	var args struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeSelfArgs(raw, &args); err != nil {
		return nil, err
	}
	if err := requireConfirm(args.Confirm, "restart_proxy"); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":  "scheduled",
		"message": "The proxy will restart after this response is delivered. Reconnect if the MCP session drops.",
	}, nil
}

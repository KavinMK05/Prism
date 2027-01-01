// Package selfmcp defines the built-in Prism MCP tool surface shared by the
// proxy gateway and the tray control plane. Tool names here are unqualified;
// the gateway exposes them as mcp_prism_<name>.
package selfmcp

import (
	"encoding/json"
	"fmt"
)

// BuiltinServerID is the reserved server id for Prism's own tools.
const BuiltinServerID = "prism"

// ToolDef describes one Prism self-MCP tool.
type ToolDef struct {
	Name        string
	Title       string
	Description string
	InputSchema map[string]interface{}
	Write       bool
}

// Content is one content block in an MCP tool result.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// CallResult is the MCP tools/call result shape returned by Prism tools.
type CallResult struct {
	Content           []Content              `json:"content"`
	IsError           bool                   `json:"isError,omitempty"`
	StructuredContent map[string]interface{} `json:"structuredContent,omitempty"`
}

// CallRequest is the payload the proxy sends to the tray control endpoint.
type CallRequest struct {
	Tool      string          `json:"tool"`
	Agent     string          `json:"agent,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

var toolDefs = []ToolDef{
	{
		Name:        "get_status",
		Title:       "Get Prism status",
		Description: "Return Prism version, proxy state, default provider/model, and self-MCP enablement.",
		InputSchema: objectSchema(nil, nil),
	},
	{
		Name:        "get_settings",
		Title:       "Get Prism settings",
		Description: "Return sanitized Prism settings. API keys, OAuth tokens, and MCP credentials are never included.",
		InputSchema: objectSchema(map[string]interface{}{
			"sections": map[string]interface{}{
				"type":        "array",
				"description": "Optional sections to include: general, providers, search, mcp, agents. Defaults to all.",
				"items": map[string]interface{}{
					"type": "string",
					"enum": []string{"general", "providers", "search", "mcp", "agents"},
				},
			},
		}, nil),
	},
	{
		Name:        "list_providers",
		Title:       "List providers",
		Description: "List configured providers and OAuth accounts without exposing credentials.",
		InputSchema: objectSchema(nil, nil),
	},
	{
		Name:        "list_models",
		Title:       "List configured models",
		Description: "List configured models, provider-qualified routes, aliases, capabilities, and the default model.",
		InputSchema: objectSchema(nil, nil),
	},
	{
		Name:        "search_available_models",
		Title:       "Search available models",
		Description: "Find models a provider offers. Ollama Cloud uses its live catalog, models.dev supplies other providers, and custom OpenAI-compatible providers are queried through /v1/models.",
		InputSchema: objectSchema(map[string]interface{}{
			"provider": map[string]interface{}{
				"type":        "string",
				"description": "Provider id to search. Defaults to the configured default provider.",
			},
			"query": map[string]interface{}{
				"type":        "string",
				"description": "Optional substring filter for model ids or names.",
			},
			"limit": map[string]interface{}{
				"type":        "integer",
				"minimum":     1,
				"maximum":     50,
				"description": "Maximum results to return (default 20).",
			},
		}, nil),
	},
	{
		Name:        "get_model_info",
		Title:       "Get model metadata",
		Description: "Fetch context length, capabilities, and reasoning metadata for a model before adding it.",
		InputSchema: objectSchema(map[string]interface{}{
			"id": map[string]interface{}{
				"type":        "string",
				"description": "Model id as the provider names it.",
			},
			"provider": map[string]interface{}{
				"type":        "string",
				"description": "Provider id scoping the lookup. Defaults to the configured default provider.",
			},
		}, []string{"id"}),
	},
	{
		Name:        "get_live_stats",
		Title:       "Get live stats",
		Description: "Return the current in-memory proxy statistics snapshot, including active request state and recent requests.",
		InputSchema: objectSchema(nil, nil),
	},
	{
		Name:        "get_stats_history",
		Title:       "Get historical stats",
		Description: "Return historical token and request statistics from Prism's SQLite database, optionally filtered by date, provider, model, or client.",
		InputSchema: objectSchema(map[string]interface{}{
			"from": map[string]interface{}{
				"type":        "string",
				"description": "Inclusive start date (YYYY-MM-DD) or datetime (YYYY-MM-DDTHH:MM). Defaults to 7 days ago.",
			},
			"to": map[string]interface{}{
				"type":        "string",
				"description": "End date or datetime. Defaults to now.",
			},
			"provider": map[string]interface{}{"type": "string"},
			"model":    map[string]interface{}{"type": "string"},
			"client":   map[string]interface{}{"type": "string"},
		}, nil),
	},
	{
		Name:        "get_stats_filters",
		Title:       "Get stats filters",
		Description: "List distinct models, providers, and clients usable as historical stats filters.",
		InputSchema: objectSchema(nil, nil),
	},
	{
		Name:        "set_default_model",
		Title:       "Set default model",
		Description: "Set the default model to an existing configured model id or provider-qualified route, then reload the proxy and sync agents.",
		InputSchema: objectSchema(map[string]interface{}{
			"model": map[string]interface{}{
				"type":        "string",
				"description": "Existing model id or provider-qualified route key.",
			},
		}, []string{"model"}),
		Write: true,
	},
	{
		Name:        "add_model",
		Title:       "Add model",
		Description: "Add a model to Prism's configured models. Omitted metadata is filled from provider discovery when available. Saves and syncs agents.",
		InputSchema: modelSchema([]string{"id", "provider"}, true),
		Write:       true,
	},
	{
		Name:        "update_model",
		Title:       "Update model",
		Description: "Update metadata, API mode, or reasoning fields for an existing configured model.",
		InputSchema: modelSchema([]string{"id", "provider"}, false),
		Write:       true,
	},
	{
		Name:        "remove_model",
		Title:       "Remove model",
		Description: "Remove a configured model and its aliases. Requires confirm=true.",
		InputSchema: objectSchema(map[string]interface{}{
			"id":       map[string]interface{}{"type": "string"},
			"provider": map[string]interface{}{"type": "string"},
			"confirm":  confirmSchema(),
		}, []string{"id", "provider", "confirm"}),
		Write: true,
	},
	{
		Name:        "set_model_alias",
		Title:       "Set model alias",
		Description: "Map an alias to an existing model id or provider-qualified route. Overwriting a different existing alias requires confirm=true.",
		InputSchema: objectSchema(map[string]interface{}{
			"alias":   map[string]interface{}{"type": "string"},
			"model":   map[string]interface{}{"type": "string"},
			"confirm": confirmSchema(),
		}, []string{"alias", "model"}),
		Write: true,
	},
	{
		Name:        "remove_model_alias",
		Title:       "Remove model alias",
		Description: "Remove a model alias. Requires confirm=true.",
		InputSchema: objectSchema(map[string]interface{}{
			"alias":   map[string]interface{}{"type": "string"},
			"confirm": confirmSchema(),
		}, []string{"alias", "confirm"}),
		Write: true,
	},
	{
		Name:        "set_default_provider",
		Title:       "Set default provider",
		Description: "Set Prism's default provider to an existing configured provider or OAuth account id.",
		InputSchema: objectSchema(map[string]interface{}{
			"provider": map[string]interface{}{"type": "string"},
		}, []string{"provider"}),
		Write: true,
	},
	{
		Name:        "add_provider",
		Title:       "Add custom provider",
		Description: "Add a custom OpenAI-compatible provider. The API key is write-only and is never returned.",
		InputSchema: objectSchema(map[string]interface{}{
			"name":     map[string]interface{}{"type": "string"},
			"base_url": map[string]interface{}{"type": "string"},
			"api_key":  map[string]interface{}{"type": "string", "description": "Write-only API key. Never returned in responses."},
		}, []string{"name", "base_url"}),
		Write: true,
	},
	{
		Name:        "update_provider",
		Title:       "Update provider",
		Description: "Update a built-in or custom provider's name or base URL. Changing the base URL requires confirm=true.",
		InputSchema: objectSchema(map[string]interface{}{
			"provider_id": map[string]interface{}{"type": "string"},
			"name":        map[string]interface{}{"type": "string"},
			"base_url":    map[string]interface{}{"type": "string"},
			"confirm":     confirmSchema(),
		}, []string{"provider_id"}),
		Write: true,
	},
	{
		Name:        "set_provider_api_key",
		Title:       "Set provider API key",
		Description: "Set or replace a built-in or custom provider's API key. Write-only; requires confirm=true.",
		InputSchema: objectSchema(map[string]interface{}{
			"provider_id": map[string]interface{}{"type": "string"},
			"api_key":     map[string]interface{}{"type": "string", "description": "Write-only API key. Never returned in responses."},
			"confirm":     confirmSchema(),
		}, []string{"provider_id", "api_key", "confirm"}),
		Write: true,
	},
	{
		Name:        "remove_provider",
		Title:       "Remove custom provider",
		Description: "Remove a custom provider and its configured models and aliases. Requires confirm=true. Built-in and OAuth providers cannot be removed here.",
		InputSchema: objectSchema(map[string]interface{}{
			"provider_id": map[string]interface{}{"type": "string"},
			"confirm":     confirmSchema(),
		}, []string{"provider_id", "confirm"}),
		Write: true,
	},
	{
		Name:        "update_settings",
		Title:       "Update general settings",
		Description: "Update an allowlisted general Prism setting. Supported fields: debug_logs, uncoalesce_turns, autostart.",
		InputSchema: objectSchema(map[string]interface{}{
			"debug_logs":       map[string]interface{}{"type": "boolean"},
			"uncoalesce_turns": map[string]interface{}{"type": "boolean"},
			"autostart":        map[string]interface{}{"type": "boolean"},
		}, nil),
		Write: true,
	},
	{
		Name:        "clear_stats",
		Title:       "Clear historical stats",
		Description: "Clear Prism's persisted request history. Requires confirm=true.",
		InputSchema: objectSchema(map[string]interface{}{
			"confirm": confirmSchema(),
		}, []string{"confirm"}),
		Write: true,
	},
	{
		Name:        "restart_proxy",
		Title:       "Restart proxy",
		Description: "Restart Prism's proxy process after this response is returned. Requires confirm=true.",
		InputSchema: objectSchema(map[string]interface{}{
			"confirm": confirmSchema(),
		}, []string{"confirm"}),
		Write: true,
	},
}

func confirmSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":        "boolean",
		"description": "Must be true to perform this destructive or sensitive action.",
	}
}

func modelSchema(required []string, includeFetch bool) map[string]interface{} {
	props := map[string]interface{}{
		"id":       map[string]interface{}{"type": "string", "description": "Model id sent to the upstream provider."},
		"provider": map[string]interface{}{"type": "string", "description": "Provider id that serves this model."},
		"api": map[string]interface{}{
			"type":        "string",
			"enum":        []string{"chat_completions", "responses"},
			"description": "Upstream API mode. Defaults from the provider when omitted.",
		},
		"context_length":    map[string]interface{}{"type": "integer", "minimum": 0},
		"max_output_tokens": map[string]interface{}{"type": "integer", "minimum": 0},
		"reasoning":         map[string]interface{}{"type": "boolean"},
		"reasoning_effort":  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
		"reasoning_preservation": map[string]interface{}{
			"type":        "string",
			"enum":        []string{"always", "never"},
			"description": "Override reasoning-history replay behavior.",
		},
		"capabilities": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"tool_calling":       map[string]interface{}{"type": "boolean"},
				"structured_outputs": map[string]interface{}{"type": "boolean"},
				"vision":             map[string]interface{}{"type": "boolean"},
			},
			"additionalProperties": false,
		},
	}
	if includeFetch {
		props["fetch_metadata"] = map[string]interface{}{
			"type":        "boolean",
			"description": "Fill omitted metadata from provider discovery (default true).",
		}
	}
	return objectSchema(props, required)
}

func objectSchema(properties map[string]interface{}, required []string) map[string]interface{} {
	if properties == nil {
		properties = map[string]interface{}{}
	}
	s := map[string]interface{}{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// AllTools returns every self-MCP tool definition.
func AllTools() []ToolDef {
	out := make([]ToolDef, len(toolDefs))
	copy(out, toolDefs)
	return out
}

// Tools returns the tools available for the given write permission.
func Tools(allowWrites bool) []ToolDef {
	out := make([]ToolDef, 0, len(toolDefs))
	for _, t := range toolDefs {
		if t.Write && !allowWrites {
			continue
		}
		out = append(out, t)
	}
	return out
}

// Lookup returns the definition for an unqualified tool name.
func Lookup(name string) (ToolDef, bool) {
	for _, t := range toolDefs {
		if t.Name == name {
			return t, true
		}
	}
	return ToolDef{}, false
}

// JSONResult encodes v as a successful MCP text result.
func JSONResult(v interface{}) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to encode result: %v", err))
	}
	return rawResult(CallResult{
		Content: []Content{{Type: "text", Text: string(data)}},
	})
}

// ErrorResult encodes a tool-level error result.
func ErrorResult(message string) json.RawMessage {
	return rawResult(CallResult{
		Content: []Content{{Type: "text", Text: message}},
		IsError: true,
	})
}

func rawResult(r CallResult) json.RawMessage {
	data, err := json.Marshal(r)
	if err != nil {
		return json.RawMessage(`{"content":[{"type":"text","text":"failed to encode tool result"}],"isError":true}`)
	}
	return data
}

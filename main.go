package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"ollama-proxy/internal/admin"
	"ollama-proxy/internal/agents"
	"ollama-proxy/internal/config"
	"ollama-proxy/internal/db"
	"ollama-proxy/internal/desktop"
	"ollama-proxy/internal/mcp"
	"ollama-proxy/internal/platform"
	"ollama-proxy/internal/proxy"
	"ollama-proxy/internal/search"
	"ollama-proxy/internal/stats"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--serve" {
		runProxyServer()
		return
	}

	cleanup, err := platform.AcquireInstanceLock()
	if err != nil {
		log.Println(err)
		return
	}

	desktop.SetVersion(version)
	desktop.SetAdminServerStarter(func(cfg *config.Config, port string) { admin.StartAdminServer(adminFS, cfg, port) })

	desktop.CleanupOldBinary()

	iconData, err := platform.LoadIconData()
	if err != nil {
		log.Fatalf("Failed to load icon: %v", err)
	}
	desktop.RunTray(iconData, cleanup)
}

func runProxyServer() {
	// Open log file directly instead of relying on stderr redirection
	logDir := platform.LogDir()
	os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, "proxy.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		log.SetOutput(logFile)
	}

	// Init persistent stats DB
	if err := db.Init(); err != nil {
		log.Printf("[DB] failed to init: %v", err)
	} else {
		defer db.Close()
	}

	if err := agents.InitializeAutoSync(); err != nil {
		log.Printf("[Agents] Failed to initialize auto-sync: %v", err)
	}
	cfg := config.Load()
	// This process is a child of the tray process and owns its own copy of the
	// config: publish it so packages that read config.Current (the MCP
	// gateway's server list, usage polling) see the servers instead of nil.
	// Publish, not SetCurrent: the change hook restarts *this* process.
	config.Publish(cfg)
	proxyAPIKey := "prism"

	port := os.Getenv("PRISM_PORT")
	if port == "" {
		port = "11434"
	}

	host := os.Getenv("PRISM_HOST")
	if host == "" {
		host = "127.0.0.1"
	}

	modelRemap := config.LoadModelRemapping()

	// Sync Codex Desktop config if installed
	agents.SyncCodexDesktop(agents.ParseIntOr(port, 11434))

	// Sync other agent integrations (Claude Code, Factory Droid, OpenCode) if installed
	agents.SyncAgents(agents.ParseIntOr(port, 11434))

	// Start the MCP gateway: upstream MCP servers (lazy-started, idle-reaped)
	// re-exposed to agents behind one Prism-authenticated endpoint.
	mcpManager := mcp.NewManager(config.Current)
	mcpManager.Start()
	defer mcpManager.Stop()
	// An agent's first call to an OAuth-marked upstream can start the sign-in:
	// the flow runs here, in the process that owns the upstream connections.
	mcpManager.SetAutoAuthorize(mcpManager.AutoAuthorize)
	mcpGateway := mcp.NewGateway(mcpManager, config.Current)
	mcpGateway.SetSelfTools(mcp.NewPrismSelfTools())
	agents.SyncAllAgentMCP(agents.ParseIntOr(port, 11434))

	router := proxy.NewRouter(cfg, modelRemap)
	search.Global.Reload(cfg.Search)

	if !strings.HasPrefix(host, "127.0.0.1") && !strings.HasPrefix(host, "localhost") && !strings.HasPrefix(host, "::1") {
		log.Printf("WARNING: Proxy is listening on %s which is accessible from the network. Consider using 127.0.0.1 for local-only access.", host)
	}

	adminPort := os.Getenv("PRISM_ADMIN_PORT")
	if adminPort == "" {
		adminPort = "8765"
	}
	// Start the admin UI server in the tray process
	// (not in the --serve proxy process)
	mux := http.NewServeMux()

	// Internal endpoint to hot-reload model remapping and config without restarting
	mux.HandleFunc("/__reload_model_remap__", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", 405)
			return
		}
		cfg := config.Load()
		config.Publish(cfg)
		router.ReloadModelRemapping()
		router.ReloadConfig()
		search.Global.Reload(cfg.Search)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/", loggingMiddleware(handleRoot))
	mux.HandleFunc("/v1/messages", loggingMiddleware(authMiddleware(proxyAPIKey, router.HandleMessages)))
	mux.HandleFunc("/v1/messages/count_tokens", loggingMiddleware(authMiddleware(proxyAPIKey, handleCountTokens)))
	mux.HandleFunc("/health", loggingMiddleware(handleHealth))
	mux.HandleFunc("/mcp", loggingMiddleware(authMiddleware(proxyAPIKey, mcpGateway.ServeHTTP)))
	mux.HandleFunc("/mcp/", loggingMiddleware(authMiddleware(proxyAPIKey, mcpGateway.ServeHTTP)))
	mux.HandleFunc("/v1/chat/completions", loggingMiddleware(openaiAuthMiddleware(proxyAPIKey, router.HandleOpenAIChatCompletions)))
	mux.HandleFunc("/v1/responses", loggingMiddleware(openaiAuthMiddleware(proxyAPIKey, router.HandleResponsesAPI)))
	// /v1/models is intentionally unauthenticated: unlike the inference
	// endpoints there is no upstream spend behind it, and OpenAI-compatible
	// local servers (Ollama, LM Studio, llama.cpp, vLLM) all expose it openly.
	// Clients written against those send no key, so requiring one here only
	// produced spurious 401s when discovering models.
	mux.HandleFunc("/v1/models", loggingMiddleware(router.HandleModels))

	// Model info endpoint - looks up a model on models.dev, or on Ollama's own
	// endpoints when provider=ollama_cloud. Pass ?provider= to scope the lookup
	// (the admin UI's /admin/model-info is the scoped variant).
	mux.HandleFunc("/api/model-info", loggingMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", 405)
			return
		}
		modelID := r.URL.Query().Get("id")
		if modelID == "" {
			http.Error(w, "missing id parameter", 400)
			return
		}
		result, err := admin.FetchModelInfo(modelID, r.URL.Query().Get("provider"))
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		admin.WriteModelsDevResult(w, result)
	}))

	// Stats endpoint (proxied from admin UI)
	mux.HandleFunc("/v1/stats", loggingMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		data, err := stats.StatsToJSON()
		if err != nil {
			http.Error(w, "failed to serialize stats", 500)
			return
		}
		w.Write(data)
	}))

	// Start background TPS snapshot writer
	go startTPSSnapshotLoop()

	// Bind both loopback addresses for the default local-only setup. On some
	// systems localhost resolves to ::1 first, while 127.0.0.1 is IPv4-only;
	// listening on just one of them makes the other URL unexpectedly fail.
	addresses := []string{net.JoinHostPort(host, port)}
	localOnly := host == "127.0.0.1" || host == "localhost" || host == "::1"
	if localOnly && host != "::1" {
		addresses = []string{net.JoinHostPort("127.0.0.1", port), net.JoinHostPort("::1", port)}
	}

	log.Printf("Prism starting on %s (default provider: %s)", strings.Join(addresses, ", "), cfg.DefaultProvider)

	server := &http.Server{Handler: mux}
	listeners := make([]net.Listener, 0, len(addresses))
	for _, address := range addresses {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			// Keep the IPv4 endpoint usable if IPv6 loopback is unavailable.
			// For custom/non-local hosts, a bind failure is still fatal below.
			if localOnly && len(listeners) > 0 {
				log.Printf("Prism: could not listen on %s: %v", address, err)
				continue
			}
			for _, openListener := range listeners {
				openListener.Close()
			}
			log.Fatalf("Server failed to listen on %s: %v", address, err)
		}
		listeners = append(listeners, listener)
		go func(l net.Listener) {
			if err := server.Serve(l); err != nil && err != http.ErrServerClosed {
				log.Printf("Server failed: %v", err)
			}
		}(listener)
	}

	if len(listeners) == 0 {
		log.Fatal("Server failed: no listening sockets available")
	}
	for _, address := range addresses {
		log.Printf("Prism proxy listening on http://%s", address)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.Println("Shutting down...")
	server.Close()
}

func startTPSSnapshotLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		snapshot := stats.Global.GetSnapshot()
		if snapshot.RequestActive && snapshot.LiveTokensPerSec > 0 {
			if err := db.RecordTPS(snapshot.CurrentModel, snapshot.CurrentProvider, snapshot.CurrentClient, snapshot.LiveTokensPerSec); err != nil {
				log.Printf("[DB] TPS snapshot error: %v", err)
			}
		}
	}
}

func handleCountTokens(w http.ResponseWriter, r *http.Request) {
	proxy.WriteAnthropicError(w, 404, "not_found_error", "Token counting is not supported")
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(fmt.Sprintf(`{"status":"ok","service":"prism","version":"%s"}`, version)))
}

func loggingMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ua := r.UserAgent()
		xClient := r.Header.Get("X-Client-Name")
		xTitle := r.Header.Get("X-Title")
		referer := r.Header.Get("Referer")
		origin := r.Header.Get("Origin")
		if ua != "" || xClient != "" || xTitle != "" || referer != "" || origin != "" {
			log.Printf("<- %s %s %s | UA=%q X-Client-Name=%q X-Title=%q Referer=%q Origin=%q",
				r.Method, r.URL.Path, r.RemoteAddr, ua, xClient, xTitle, referer, origin)
		} else {
			log.Printf("<- %s %s %s", r.Method, r.URL.Path, r.RemoteAddr)
		}
		next(w, r)
	}
}

const maxRequestBody = 50 << 20

func authMiddleware(proxyAPIKey string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)

		if proxyAPIKey != "" {
			clientKey := r.Header.Get("x-api-key")
			if clientKey == "" {
				clientKey = r.Header.Get("Authorization")
				clientKey = strings.TrimPrefix(clientKey, "Bearer ")
				clientKey = strings.TrimPrefix(clientKey, "bearer ")
			}
			if clientKey != proxyAPIKey {
				proxy.WriteAnthropicError(w, 401, "authentication_error", "Invalid or missing API key")
				return
			}
		}
		next(w, r)
	}
}

func openaiAuthMiddleware(proxyAPIKey string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)

		if proxyAPIKey != "" {
			clientKey := r.Header.Get("x-api-key")
			if clientKey == "" {
				clientKey = r.Header.Get("Authorization")
				clientKey = strings.TrimPrefix(clientKey, "Bearer ")
				clientKey = strings.TrimPrefix(clientKey, "bearer ")
			}
			if clientKey != proxyAPIKey {
				proxy.WriteOpenAIError(w, 401, "authentication_error", "Invalid or missing API key")
				return
			}
		}
		next(w, r)
	}
}

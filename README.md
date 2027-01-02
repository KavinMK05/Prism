<div align="center">

<img src="./icon.png" alt="Prism" width="120" />

# Prism

### One binary. Every agent. Every provider. Free unlimited search. Zero dependencies. Runs on Windows & macOS.

Prism is a one-stop agentic coding setup — point any AI coding agent (Claude Code, Codex Desktop, Factory Droid, OpenCode, ZCode, and more) at a single local endpoint and reach any provider through any protocol. It routes to Ollama Cloud, OpenCode Go, custom OpenAI-compatible providers, and your Codex (OpenAI) OAuth account, translating between Anthropic Messages, OpenAI Chat Completions, OpenAI Responses, and Ollama APIs in real time. Built in: a managed local SearXNG metasearch engine giving your agents free unlimited web search with no API keys, no rate limits, and no Cloudflare blocks. Native system tray, web admin UI, model auto-discovery from models.dev, and full SSE streaming. Zero config.

[![License](https://img.shields.io/badge/license-MIT-green)](https://github.com/KavinMK05/Prism/blob/main/LICENSE)
[![Release](https://img.shields.io/github/v/release/KavinMK05/Prism?logo=github)](https://github.com/KavinMK05/Prism/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/KavinMK05/Prism/release.yml?branch=main&label=build&logo=github-actions)](https://github.com/KavinMK05/Prism/actions/workflows/release.yml)
[![GitHub stars](https://img.shields.io/github/stars/KavinMK05/Prism?style=flat&logo=github)](https://github.com/KavinMK05/Prism/stargazers)
[![Go Report Card](https://goreportcard.com/badge/github.com/KavinMK05/Prism)](https://goreportcard.com/report/github.com/KavinMK05/Prism)
[![Open Source](https://img.shields.io/badge/open-source-blue)](https://opensource.org/)

![Prism screenshot](./preview.jpg)

![Admin UI screenshot](./admin-ui-screenshot.png)

</div>

---

## Why Prism?

Prism is the only thing standing between your agents and the messy reality of LLM infrastructure. Three pillars:

- **Any agent, any provider, any protocol.** One local endpoint; Prism routes to Ollama Cloud, OpenCode Go, custom providers, or your Codex OAuth account and translates Anthropic Messages / OpenAI Chat / OpenAI Responses / Ollama on the fly.
- **Free unlimited search, no API restrictions.** A managed local SearXNG instance gives every agent web search with no API keys, no per-request billing, no rate limits, no Cloudflare blocks.
- **One-click agent setup.** Prism auto-detects installed agents and writes the right config files — environment variables, provider blocks, model catalogs — so they just work.

**One proxy. Every agent. Every protocol. No Python.**

| | Prism | LiteLLM |
|---|---|---|
| **Binary size** | ~5 MB | ~200 MB (Python + deps) |
| **Memory** | ~5–10 MB | ~200–500 MB |
| **Startup** | < 100 ms | ~2–5 s |
| **Runtime deps** | None | Python 3.9+, pip packages |
| **Anthropic API** | ✅ | ✅ |
| **OpenAI Chat API** | ✅ | ✅ |
| **OpenAI Responses API** | ✅ | ❌ |
| **Ollama Native API** | ✅ | ✅ |
| **Streaming (SSE)** | ✅ | ✅ |
| **Model remapping** | ✅ | ✅ |
| **Tool calling** | ✅ | ✅ |
| **Thinking/reasoning** | ✅ | ⚠️ partial |
| **Per-model reasoning toggle** | ✅ | ❌ |
| **Reasoning effort validation** | ✅ | ❌ |
| **Image support** | ✅ | ✅ |
| **Structured outputs** | ✅ | ⚠️ partial |
| **Per-model capabilities** | ✅ Tools / Vision / Struct | ❌ |
| **Auto model config (models.dev)** | ✅ Zero-config | ❌ |
| **Provider-per-model routing** | ✅ | ❌ |
| **Claude Code integration** | ✅ One-click | ❌ |
| **Codex Desktop & CLI integration** | ✅ One-click | ❌ |
| **Factory Droid integration** | ✅ One-click | ❌ |
| **OpenCode integration** | ✅ One-click | ❌ |
| **ZCode integration** | ✅ One-click | ❌ |
| **Prime Agent integration** | ✅ One-click | ❌ |
| **Empryo integration** | ✅ One-click | ❌ |
| **DeepSeek Harness integration** | ✅ One-click | ❌ |
| **Web admin UI** | ✅ | ❌ |
| **Free unlimited web search** | ✅ Managed SearXNG | ❌ |
| **Windows native** | ✅ System tray + admin UI | ❌ Requires Python |
| **macOS native** | ✅ System tray + admin UI | ❌ Requires Python |

## How it works

```
  Your agents                              Cloud providers
  ─────────                               ────────────────

  Claude Code ─────┐
  (Anthropic API)  │                       ┌──────────────┐
                   │    ┌───────────┐       │  Ollama Cloud │
  Codex Desktop ───┼───→│   Prism   │──────→│  /v1/chat/... │
  (Responses API)  │    │  :11434   │       └──────────────┘
                   │    └───────────┘       ┌──────────────┐
  Factory Droid ───┤         │              │  OpenCode Go  │
  (Chat Completions)│         │              │  /v1/chat/... │
                   │         │              └──────────────┘
  OpenCode ────────┤         │              ┌──────────────┐
  (Chat Completions)│         ├──────────────→│  Custom       │
                   │         │              │  /v1/chat/... │
  ZCode ───────────┤         │              └──────────────┘
  (Chat Completions)│         │
  Continue ────────┤
  (OpenAI API)     │              ┌────────────────────┐
                   │              │  Codex (via OAuth) │── Sign in with OpenAI
  OpenAI SDK ──────┘              │  /backend-api/...  │   account — no API key
  (Responses API)                 └────────────────────┘   needed

                            ┌────────────────────┐
                            │  Admin UI          │
                            │  :8765             │
                            └────────────────────┘
                            ┌────────────────────┐
                            │  SearXNG Search    │
                            │  :8888             │
                            └────────────────────┘
```

Prism is the single local endpoint your agents talk to. It accepts requests in **four protocol formats** — **Anthropic Messages** (`/v1/messages`), **OpenAI Chat Completions** (`/v1/chat/completions`), **OpenAI Responses** (`/v1/responses`), and **Ollama Native** (`/api/chat`) — translates them to whatever your upstream provider speaks, and translates responses back. For Codex (OpenAI) accounts, Prism routes directly to the ChatGPT backend API, including Chat Completions ↔ Responses API translation so any agent can use your OAuth account regardless of its protocol. Streaming works seamlessly in all directions.

For integrated agents, Prism writes the right config files — environment variables, provider blocks, and model catalogs — after you choose **Setup**. Existing active integrations keep their historical automatic sync behavior, while new installs start with agent setup off until you opt in.

## Free search

Prism bundles a managed local [SearXNG](https://github.com/searxng/searxng) metasearch engine — free unlimited web search with no API keys, no rate limits, and no Cloudflare blocks, running entirely on your machine. It aggregates Google, Bing, DuckDuckGo, and dozens of other engines locally, so there's no per-request billing and no API key to obtain.

### Use it from any agent

The endpoint `http://127.0.0.1:8888/search?q=<query>&format=json` returns JSON results any agent or script can consume:

```bash
curl "http://127.0.0.1:8888/search?q=latest%20go%20release&format=json"
```

Prism runs and manages the SearXNG instance; pointing an agent's web-search tool at it is a one-time config in that agent (Prism does not auto-write the SearXNG URL into agent configs). Point any agent's "web search" / "fetch" tool at the endpoint above and it just works.

### Automatic interception

Agents that send Anthropic's typed `web_search` server tool (ZCode after the `kind:"anthropic"` switch, Claude Code's WebSearch) don't need the SearXNG URL at all: Prism rewrites the typed tool into a function call, runs the search itself through the configured provider, and streams back the `server_tool_use` + `web_search_tool_result` blocks the client expects. This runs on every upstream except Codex OAuth accounts and per-model `API: responses` routes — both the Ollama-native surface and the OpenAI-compatible one (Ollama Cloud over `/v1/chat/completions`, OpenCode Go, custom providers) go through the same loop. Codex Desktop / Grok Build get the equivalent treatment on the Responses API path.

### Zero-setup install

First Start bootstraps an isolated Python venv and `pip install`s SearXNG (~80 MB, a minute or two). If no system Python ≥3.11 is on PATH, Prism downloads a [python-build-standalone](https://github.com/astral-sh/python-build-standalone) interpreter (≥3.11) first — so SearXNG runs on machines with no Python installed at all. The generated `settings.yml` enables JSON output and turns the bot limiter **off**, so no Valkey/Redis is required for local single-user use.

See the [SearXNG control surface](#searxng-control-surface) section below for the full control surface (system tray menu, admin UI settings card, file locations, `settings.yml` details).

## Quick start

### 1. Run Prism

**Windows:**

Download `Prism-0.9.1-Windows-x64.msi` (or `Prism-Windows-x64.msi` — every release publishes both names, see [Release artifacts](#release-artifacts)) from the [latest release](https://github.com/KavinMK05/Prism/releases/latest) and run it. Prism installs for the current user only — no admin prompt — adds a Start Menu shortcut and starts automatically when the install finishes. Updates are applied by Windows Installer, from inside the app.

Prefer a single file? The portable `prism.exe` in the same release runs as-is. It updates itself in place, so keep it somewhere writable.

```powershell
./prism.exe        # the same file is also published as prism-0.9.1.exe
```

**macOS:**
```bash
open Prism.app
# or from the DMG: drag Prism.app to /Applications, then open it
```

**Linux (Arch / Omarchy):**

```bash
yay -S prism-proxy-bin
```

The system package installs the binary, launcher icon and desktop entry. Updates come from the package manager (`yay -Syu`), not from inside the app — a package-owned install disables its own updater and shows the command in the tray and admin UI instead, so pacman's file database stays consistent. Prefer a single self-updating file? Use the AppImage or the release tarball; those update themselves in place. The tray icon needs a StatusNotifier host, which Omarchy's Waybar provides with its `tray` module.

That's it. Prism starts on `http://127.0.0.1:11434` and a system tray icon appears. A web admin UI is available at `http://127.0.0.1:8765/admin`.

#### Uninstalling on Windows

Use **Settings → Apps → Installed apps → Prism → Uninstall** (or **Add or remove programs**). This removes the program files and the Start Menu shortcut.

Your data is kept: `%APPDATA%\prism` holds the config, stats database, logs and the managed SearXNG install, and is deliberately left alone so reinstalling restores your setup. Delete that folder to remove everything.

If you had turned on **Start at Login** (admin UI → **Proxy** tab) *before* installing, the installer takes over that logon entry and removes it again on uninstall. A value you turn on *after* installing belongs to the app and is left behind — Windows ignores it once the executable is gone. To clear it, delete the `Prism` value under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, or disable the entry in **Task Manager → Startup apps**.

### 2. Start free search (optional)

Open the admin UI **SearXNG** tab (or use the system tray **SearXNG** menu) and click **Start**. The first start downloads and installs SearXNG (~80 MB, a minute or two) — no Python install required on your machine. Once running, your agents can query `http://127.0.0.1:8888/search?q=<query>&format=json` for free unlimited web search.

### 3. Configure your provider

Open the admin UI from the system tray (right-click → **Open Settings**) or navigate to `http://127.0.0.1:8765/admin`. In the **Provider** tab:

1. Select your upstream provider (Ollama Cloud, OpenCode Go, a custom provider, or a Codex OAuth account)
2. For API-key providers, enter your API key
3. For Codex, click **Add Codex Account** to sign in with your OpenAI account
4. Prism auto-restarts with the new config

You can also configure via the config file — `%APPDATA%\prism\config.json` on Windows or `~/Library/Application Support/prism/config.json` on macOS — see [Providers](#providers) below.

### 4. Add your models

In the **Models** tab, just type a model name and Prism auto-fetches all the details — context length, max output tokens, reasoning support, tool calling, vision, structured outputs, and reasoning effort levels. Metadata comes from [models.dev](https://models.dev), except for **Ollama Cloud**, which reports its own catalog via `/api/tags` + `/api/show` so the context length matches the deployed model. No manual configuration needed. Select your provider, search for the model, and click to auto-fill everything.

### 5. Connect your agents

Go to the **Agents** tab in the admin UI. Prism auto-detects which agents are installed and shows their status. Click **Setup** next to any agent to configure it with one click. See [Agent integrations](#agent-integrations) for details on each agent.

<details>
<summary><strong>Setting up with Claude Desktop</strong></summary>

Edit your Claude Desktop config:

```json
{
  "inferenceProvider": "gateway",
  "inferenceGatewayBaseUrl": "http://127.0.0.1:11434",
  "inferenceGatewayApiKey": "prism",
  "inferenceModels": [
    { "name": "glm-5.1:cloud" },
    { "name": "deepseek-v4-pro:cloud", "supports1m": true }
  ]
}
```

</details>

<details>
<summary><strong>Setting up with Claude Code</strong></summary>

Prism integrates with Claude Code by setting environment variables and per-tier model mappings in `~/.claude/settings.json`. You can choose which Prism model fills each tier (opus, sonnet, haiku, subagent).

**One-click setup:** Go to the **Agents** tab in the admin UI, select your tier models, and click **Setup**. Prism backs up your existing config and writes the right environment variables.

**Manual setup:** Edit `~/.claude/settings.json`:

```json
{
  "env": {
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:11434",
    "ANTHROPIC_AUTH_TOKEN": "prism",
    "ANTHROPIC_API_KEY": ""
  }
}
```

</details>

<details>
<summary><strong>Setting up with Codex Desktop & CLI</strong></summary>

Prism integrates with Codex Desktop and Codex CLI's native model selector. When enabled, all your Prism models appear directly in the model picker — no need to manually configure each model.

**One-click setup:** Go to the **Agents** tab in the admin UI and click **Setup** under "Codex Desktop Integration".

**How it works:** Prism writes a managed provider block to `~/.codex/config.toml` and generates a model catalog JSON file. Codex Desktop/CLI reads these on launch and populates its model picker with your Prism models. Requests flow through Prism's Responses API endpoint, which translates them to your configured upstream provider.

**Automatic sync:** After Setup, Prism auto-syncs the catalog on every startup and when models change, so new models added to your remapping are picked up automatically.

**To disable:** Click **Disable** in the Agents tab. This removes Prism's managed blocks and keeps Codex disabled until you click Setup again.

</details>

<details>
<summary><strong>Setting up with Factory Droid</strong></summary>

Prism adds your models as `[Prism]` custom entries in `~/.factory/settings.json`. Codex OAuth models are routed through `/v1/responses`, all others through `/v1/chat/completions`.

**One-click setup:** Go to the **Agents** tab in the admin UI and click **Setup** under "Factory Droid". Prism backs up your existing config and injects all your Prism models.

**To disable:** Click **Disable** to remove all Prism-tagged entries. The integration stays disabled until you click Setup again.

</details>

<details>
<summary><strong>Setting up with OpenCode</strong></summary>

Prism registers `prism` (chat-completions models via `/v1/chat/completions`) and, when any Responses-API models exist, `prism-responses` (for them via `/v1/responses`) in `~/.config/opencode/opencode.json`. The first available Prism model is set as the default.

**One-click setup:** Go to the **Agents** tab in the admin UI and click **Setup** under "OpenCode". Prism backs up your existing config and writes the provider blocks.

**To disable:** Click **Disable** to remove the Prism providers and default model references. The integration stays disabled until you click Setup again.

</details>

<details>
<summary><strong>Setting up with ZCode</strong></summary>

Prism writes a provider block to `~/.zcode/v2/config.json` with your Prism base URL and API key. Each model entry includes context/output limits, modalities, and optional reasoning configuration.

**One-click setup:** Go to the **Agents** tab in the admin UI and click **Setup** under "ZCode". Prism backs up your existing config and writes the provider block.

**To disable:** Click **Disable** to remove the Prism provider. The integration stays disabled until you click Setup again.

</details>

<details>
<summary><strong>Setting up with Grok Build</strong></summary>

Prism writes a `[model.prism-*]` block per Prism model into `~/.grok/config.toml` with your Prism base URL and API key. Codex OAuth models use `api_backend = "responses"` (routed through `/v1/responses`); all others use `api_backend = "chat_completions"` (routed through `/v1/chat/completions`). The first Prism model is set as `[models] default` only when you have no existing `[models]` section.

**One-click setup:** Go to the **Agents** tab in the admin UI and click **Setup** under "Grok Build". Prism backs up your existing config and writes the model entries.

**To disable:** Click **Disable** to remove the Prism model entries. The integration stays disabled until you click Setup again.

</details>

<details>
<summary><strong>Setting up with Empryo</strong></summary>

Prism registers a `prism` custom provider in Empryo's global config — `%LOCALAPPDATA%\Empryo\config.json` on Windows, `~/.empryo/config.json` on macOS and Linux — pointing at `http://127.0.0.1:11434/v1` and listing every Prism model with its context and output limits. Model ids in Empryo are `prism/<provider>/<model>`. Empryo's custom providers declare one OpenAI-format base URL, so Responses-API and Codex models are listed alongside the rest — Prism translates Chat Completions to the Responses API for them.

> On Windows, Empryo does **not** read `~/.empryo/config.json` as its global config. That path only works as a per-project `.empryo/config.json`, which Empryo ignores unless it is started from that exact directory and the directory is trusted — a provider written there never reaches the model picker.

Empryo never stores credentials in config files (it uses the system keychain, DPAPI on Windows, or a protected secrets file on Linux), so Prism cannot write the proxy token for you. Store it once:

```bash
empryo --set-key prism prism
```

**One-click setup:** Go to the **Agents** tab in the admin UI and click **Setup** under "Empryo". Prism backs up your existing config and writes the provider block.

**MCP tools:** In the admin UI's **MCP** tab, open **Agent access** and click **Install** on the Empryo row. Prism writes a `prism` entry into Empryo's `mcpServers` (in the same config file, leaving your own servers and the provider block untouched) pointing at `http://127.0.0.1:11434/mcp/empryo`. That entry authenticates with Prism's own token in an `Authorization` header, so it does not need the `empryo --set-key` step above. Empryo reads `mcpServers` at startup — restart it, or run `/mcp` in it, before the tools appear. Its tools are then named `mcp__prism__<tool>`.

**To disable:** Click **Disable** to remove the Prism provider, and **Remove** on the Empryo row in the MCP tab to drop the MCP entry. The integration stays disabled until you click Setup again.

</details>

<details>
<summary><strong>Setting up with Continue / other OpenAI clients</strong></summary>
> ⚠️ **Cursor requires a Pro subscription.** Cursor does not allow custom models or custom OpenAI-compatible providers on its free tier — it locks free users to its hosted models and ignores custom base URLs. To use Cursor with Prism, you need a Cursor Pro subscription (which unlocks the "custom OpenAI-compatible" provider option). For a no-subscription alternative, use Continue or any OpenAI-SDK client against `http://127.0.0.1:11434/v1`.

Point your client to `http://127.0.0.1:11434/v1` with any API key. Prism accepts OpenAI Chat Completions requests and translates them to the configured upstream provider.

</details>

<details>
<summary><strong>Setting up with OpenAI SDK (Responses API)</strong></summary>

Set the base URL to `http://127.0.0.1:11434/v1`. Prism accepts OpenAI Responses API requests at `/v1/responses` and translates them to the configured upstream provider — including streaming, tool calls, and reasoning.

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://127.0.0.1:11434/v1",
    api_key="prism"
)

response = client.responses.create(
    model="glm-5.1:cloud",
    input="Hello!",
    stream=True
)
```

</details>

## Agent integrations

Prism includes built-in, one-click integrations for popular AI coding agents. Each integration auto-detects whether the agent is installed, writes the right config files after Setup, and keeps enabled integrations in sync when your models change.

| Agent | What it does | Config location |
|---|---|---|
| **Claude Code** | Sets `ANTHROPIC_BASE_URL` + per-tier model mappings | `~/.claude/settings.json` |
| **Codex Desktop & CLI** | Injects models into native model picker | `~/.codex/config.toml` + catalog JSON |
| **Factory Droid** | Adds `[Prism]` custom models with smart routing | `~/.factory/settings.json` |
| **OpenCode** | Registers `prism` (+ `prism-responses` when needed) providers | `~/.config/opencode/opencode.json` |
| **ZCode** | Registers `prism` provider with model list | `~/.zcode/v2/config.json` |
| **Grok Build** | Adds `[model.prism-*]` entries with smart routing | `~/.grok/config.toml` |
| **Empryo** | Registers a `prism` custom provider with model list and limits. Empryo keeps keys in the system keychain, so run `empryo --set-key prism prism` once after Setup. The MCP tab's **Agent access** also writes a `prism` MCP entry (restart Empryo to pick it up) | `%LOCALAPPDATA%\Empryo\config.json` (Windows), `~/.empryo/config.json` (macOS/Linux) |
| **Hermes** | Registers `prism` (+ `prism-responses` when Responses-API models are configured) providers with model list and context windows. Your default model is left untouched. The MCP tab's **Agent access** also writes a `prism` MCP entry | `%LOCALAPPDATA%\hermes\config.yaml` (Windows), `~/.hermes/config.yaml` (macOS/Linux) |
| **DeepSeek Harness** | Registers `prism` (+ `prism-responses` when Responses-API models are configured) provider routes with model list and context windows in DSH's `settings.yaml`. One write covers every profile (web and desktop), and your default model is left untouched. The MCP tab's **Agent access** also writes a `prism` MCP entry into the home-level `cordis.patch.yml` | `$DSH_HOME/settings.yaml`, `$DSH_HOME/cordis.patch.yml` (default `~/.dsh`) |

**How it works:**

1. **Auto-detection** — Prism checks if each agent's config file or binary exists on disk. The Agents tab shows which agents are installed and active.
2. **One-click setup** — Click **Setup** to back up the agent's existing config and write Prism's configuration. Setup also enables that integration's future automatic sync.
3. **Auto-sync** — Existing active integrations are migrated as enabled. New installs remain off until Setup; after Setup, the integration syncs on startup and whenever you add or remove models.
4. **Disable** — Click **Disable** to remove Prism's configuration and persist the choice. It will not return until you click Setup again.
5. **Smart routing** — Codex OAuth models are routed through `/v1/responses`, all others through `/v1/chat/completions`. Each agent gets the right endpoint for its protocol.

## System tray

When launched without arguments, Prism runs as a system tray application with these options:

| Menu item | Action |
|---|---|
| **Start / Stop / Restart Proxy** | Control the proxy server process |
| **SearXNG: Running / Stopped** | Live status of the managed SearXNG instance |
| **Start / Stop / Restart SearXNG** | Control the managed SearXNG metasearch instance |
| **Open Settings** | Open the web admin UI in your browser |
| **Open Folder** | Open the proxy directory in Explorer / Finder |
| **Edit Model Config** | Open `model_remapping.json` in Notepad / TextEdit |
| **Show Logs** | Open a live log viewer console |
| **Check for Updates** | Check for newer versions of Prism |
| **Quit** | Stop proxy and SearXNG, then exit |

## Admin Web UI

Prism includes a built-in web admin interface for managing everything without editing config files by hand.

**URL:** `http://127.0.0.1:8765/admin` (configurable via `PRISM_ADMIN_PORT`)

The admin UI provides:

| Tab | Features |
|---|---|
| **Provider** | Select default provider, set API keys, add/edit/remove custom providers |
| **OAuth** | Manage Codex (OpenAI) accounts — sign in, view session/weekly usage percentages, activate, or remove accounts |
| **Models** | Edit model remapping — default model, known models with per-model provider, reasoning toggle, capabilities (tools/vision/struct), context length, max output tokens, reasoning effort levels, and aliases. **Auto-fill** — type a model name, search, and click to populate all fields automatically (models.dev; Ollama Cloud from `/api/tags` + `/api/show`), with the model's models.dev pricing (input/output/cache-read per 1M tokens) shown in the Add Model drawer. |
| **Agents** | One-click setup/restore for Claude Code, Codex Desktop, Factory Droid, OpenCode, ZCode, Empryo, Hermes and DeepSeek Harness. Claude Code includes per-tier model selectors (opus, sonnet, haiku, subagent). |
| **Stats** | Live and historical performance dashboard (see below) |
| **Cost** | Estimated spend per model from stored token usage priced with [models.dev](https://models.dev) rates, including prompt-cache discounts, context-size tiers, and per-provider/client breakdowns |
| **Proxy** | Start, stop, and restart the proxy; view status; toggle auto-start at login |
| **SearXNG** | Managed local metasearch — **free unlimited web search with no API keys or rate limits**. Start, stop, and restart the managed SearXNG metasearch instance; toggle auto-start on Prism launch; structured editor for the user-tunable subset of `settings.yml` (server / search / UI). First Start bootstraps an isolated Python venv and installs SearXNG (~80 MB); if no system Python ≥3.11 is found, Prism downloads a [python-build-standalone](https://github.com/astral-sh/python-build-standalone) interpreter (≥3.11) first. |
| **Logs** | Live tail of the last 200 log lines |

Changes are saved immediately and the proxy auto-restarts when needed.

### Stats Dashboard

The **Stats** tab surfaces every metric about your proxy usage:

| Section | What it shows |
|---|---|
| **Filter bar** | Filter by provider, model, **client origin**, or date range; refresh button to reload all data |
| **Tokens Per Day** | Stacked bar chart (input + output) with a total headline — persists across restarts via SQLite |
| **Tokens Per Month** | Filled line chart showing monthly aggregate totals |
| **Live TPS** | Real-time tokens/sec hero value with a live sparkline chart (120-point rolling window, updated every second) |
| **Session Totals** | Running counts: total requests, input tokens, output tokens, and average TPS |
| **Client Breakdown** | Per-client usage stats showing requests, total tokens, and a distribution pie chart — identifies tools like Claude Code, Cursor, Continue, Copilot, Factory Droid, and more automatically by User-Agent |
| **TPS History** | Table (model, provider, avg/max TPS) paired with a multi-line chart of 5-minute bucket averages over time |
| **By Model** | Per-model breakdown of requests, token counts, and average TPS |
| **Recent Requests** | Timestamped log of the last 50 requests with model, client, token counts, TPS, and duration |
| **Data Management** | One-click **Clear All Stats** button to wipe all persisted history |

All request data and TPS snapshots are persisted to the stats database (`%APPDATA%\prism\stats.db` on Windows, `~/Library/Application Support/prism/stats.db` on macOS — SQLite, WAL mode) so the dashboard survives proxy restarts and page refreshes. Charts are rendered with Chart.js and automatically adapt to light/dark theme.

### Cost Dashboard

The **Cost** tab under Analytics estimates spend from the same persisted request rows:

| Section | What it shows |
|---|---|
| **Summary cards** | Estimated total cost, input (non-cached) cost, cache-read cost, output cost, and cache savings, with request count, average cost per request, and cache hit rate |
| **Cost charts** | Stacked input/cache/output bars per day (or adaptive 5/30/60-minute buckets for ranges of 24 hours or less) plus a monthly cost line |
| **Cost by Model** | Per-model requests, tokens (input / cached / output), cost breakdown, effective per-1M rates, and how each model was priced (`Priced as …`, `Estimated using …`, free tier, local, or unpriced) |
| **Cost by Client** | Per-client request counts, total cost, and share of spend |
| **Pricing Source** | Shows when the models.dev snapshot was fetched and lets you force a refresh |

Pricing comes from models.dev (`https://models.dev/api.json`, cached in memory for an hour). Cached input tokens are billed at each model's `cache_read` rate when published (falling back to the regular input rate), and context-size tiers such as `context_over_200k` apply per request based on input token count. Models marked free (`:free` / `-free` or a $0 catalog listing) are tracked as free requests (`free_requests` / `free_cost`) while being estimated at the provider's own paid sibling or the most popular paid rate for the underlying model across models.dev, falling back to $0 only when no paid reference exists. Costs are computed at query time with current rates, so historical rows are estimates rather than invoice records. Codex OAuth usage is shown at equivalent OpenAI API rates; local/self-hosted providers cost $0.

### Client detection

Prism automatically identifies which tool is making each request by inspecting the `User-Agent` header. Detected clients include:

**Claude Code, Cursor, Continue, GitHub Copilot, Aider, OpenCode, Windsurf, Trae, Factory Droid, Supermaven, Empryo, Hermes, DeepSeek Harness, and Claude Desktop.**

You can override detection by setting the `X-Client-Name` header on your requests — the value is used directly in stats, so you can tag requests with custom names like `"my-script"` or `"ci-pipeline"`.

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `PRISM_PORT` | `11434` | Port for the proxy server |
| `PRISM_HOST` | `127.0.0.1` | Host to bind (use `0.0.0.0` for network access) |
| `PRISM_ADMIN_PORT` | `8765` | Port for the admin web UI |
| `OLLAMA_API_KEY` | — | API key for Ollama Cloud (fallback if not in config) |
| `OPENCODE_GO_API_KEY` | — | API key for OpenCode Go (fallback if not in config) |

## Providers

Prism supports multiple upstream providers, configured via the admin UI or the config file (`%APPDATA%\prism\config.json` on Windows, `~/Library/Application Support/prism/config.json` on macOS):

| Provider | Config key | Upstream format | Endpoint |
|---|---|---|---|
| **Ollama Cloud** | `ollama_cloud` | OpenAI | `/v1/chat/completions` |
| **OpenCode Go** | `opencode_go` | OpenAI | `/v1/chat/completions` |
| **Custom providers** | `custom_providers[]` | OpenAI | `/v1/chat/completions` |
| **Codex (via OAuth)** | `oauth_accounts[]` | OpenAI | `chatgpt.com/backend-api/codex/responses` |

### Provider-per-model routing

Each model in your remapping is assigned to a specific provider. When a request arrives, Prism resolves the model, looks up its assigned provider, and routes the request to that upstream — even if other models go to different providers. This means you can mix models from Ollama Cloud, OpenCode Go, custom providers, and OAuth accounts in a single session.

- The `default_provider` field in config is used only as a fallback when a model has no explicit provider assignment.
- Provider routing is handled by the **ProviderRouter**, which resolves the provider per-request based on the requested model name.
- Models from different providers can coexist — set each model's provider when adding it to **Known Models**.

### Custom providers

You can add multiple custom providers (e.g. OpenRouter, Groq, Together AI) — each with its own name, base URL, and API key. Add, edit, or delete them from the admin UI **Provider** tab. Custom providers are assigned unique IDs like `custom_myprovider_abc123`.

### Codex OAuth accounts

Prism supports signing in with your OpenAI account via OAuth (no API key needed). Click **Add Codex Account** in the admin UI **OAuth** tab or system tray, and your browser will open for authentication. Once connected, Prism uses your account token automatically, including token refresh and usage tracking.

Codex requests route directly to `chatgpt.com/backend-api/codex/responses` — not through `api.openai.com` — which avoids Cloudflare restrictions on bearer tokens. Prism also extracts the `chatgpt-account-id` from your JWT token automatically, so you don't need to configure it manually.

Switch providers from the system tray, admin UI, or by changing the `default_provider` field — no restart required when using the tray/UI.

<details>
<summary><strong>Full config example</strong></summary>

```json
{
  "default_provider": "ollama_cloud",
  "ollama_cloud": {
    "id": "ollama_cloud",
    "name": "Ollama Cloud",
    "base_url": "https://ollama.com",
    "api_key": ""
  },
  "opencode_go": {
    "id": "opencode_go",
    "name": "OpenCode Go",
    "base_url": "https://opencode.ai/zen/go",
    "api_key": ""
  },
  "custom_providers": [
    {
      "id": "custom_openrouter_abc123",
      "name": "OpenRouter",
      "base_url": "https://openrouter.ai/api/v1",
      "api_key": ""
    }
  ],
  "oauth_accounts": [
    {
      "id": "codex_user_abc123",
      "provider": "codex",
      "label": "Codex",
      "email": "user@example.com",
      "access_token": "...",
      "refresh_token": "...",
      "expires_at": 1234567890,
      "plan_tier": "plus",
      "active": true
    }
  ],
  "agent_integrations": {
    "claude_code_tiers": {
      "opus": "deepseek-v4-pro:cloud",
      "sonnet": "deepseek-v4-flash:cloud",
      "haiku": "glm-5.1:cloud",
      "subagent": "deepseek-v4-flash:cloud"
    }
  }
}
```

API keys in the config file take priority. If empty, Prism falls back to these environment variables:

| Variable | Used for |
|---|---|
| `OLLAMA_API_KEY` | Ollama Cloud |
| `OPENCODE_GO_API_KEY` | OpenCode Go |

</details>

## Model remapping

Prism can remap model names on the fly — useful when clients send model names that don't exist on your upstream provider.

Configured via the admin UI (**Models** tab) or the model remapping file (`%APPDATA%\prism\model_remapping.json` on Windows, `~/Library/Application Support/prism/model_remapping.json` on macOS).

### Auto model configuration

Instead of manually filling in context lengths, token limits, and capabilities, just type a model name in the **Models** tab and click **Search**. Prism auto-fills:

- Context length
- Max output tokens
- Reasoning toggle and allowed effort levels
- Tool calling, structured output, and vision capabilities

Metadata comes from [models.dev](https://models.dev) for every provider except **Ollama Cloud**, which is read from Ollama itself: `GET /api/tags` lists the models the cloud currently serves (so retired models never appear) and `POST /api/show` supplies the context length, vision/tool/thinking capabilities, and thinking effort levels of the deployed model. models.dev is still consulted for the display name, max output tokens, and structured-output support, which `/api/show` does not report. **Ollama's own values win** where the two disagree: `nemotron-3-nano:30b` reports a 262144-token context in `/api/show` while models.dev still lists 1048576.

The search is scoped to your selected provider so you get accurate results. No manual configuration needed — search, select, and you're done.

### Default model

When an unknown model is requested, Prism falls back to this model. Select it from the dropdown in the admin UI or set `default_model`.

### Known models

Known models are rich entries — not just strings — with per-model provider assignment, reasoning toggle, capabilities, and token limits. Each entry includes:

| Field | Type | Description |
|---|---|---|
| `id` | string | Model identifier (e.g. `deepseek-v4-flash:cloud`) |
| `provider` | string | Provider to route this model to (e.g. `ollama_cloud`, `opencode_go`, a custom provider ID, or an OAuth account ID) |
| `reasoning` | bool | Whether this model supports thinking/reasoning |
| `reasoning_effort` | string[] | Allowed reasoning effort levels (`low`, `medium`, `high`, `max`) |
| `context_length` | int | Maximum context window in tokens |
| `max_output_tokens` | int | Maximum output tokens |
| `capabilities.tool_calling` | bool | Supports tool/function calling |
| `capabilities.structured_outputs` | bool | Supports structured/JSON output |
| `capabilities.vision` | bool | Supports image input |

Models matching a known entry pass through without remapping. A model that doesn't match any entry falls back to the default model.

### Reasoning toggle & effort validation

Prism validates `reasoning_effort` against each model's capabilities:

- **Non-reasoning models**: `reasoning_effort` is automatically stripped from requests.
- **Reasoning models**: Invalid effort values are normalized to the model's first allowed effort (e.g. `"invalid"` → `"medium"`), with a warning logged.
- **Unknown models**: `reasoning_effort` is stripped for safety.
- **Responses API normalization**: `enabled` / `on` / `true` → `medium`; `disabled` / `off` / `false` / `none` → omitted.
- **Anthropic → OpenAI translation**: Anthropic `thinking` is mapped to `reasoning_effort=medium`.

### Model aliases

Map incoming model names to different upstream models.

| Feature | What it does |
|---|---|
| **Aliases** | Map model names (e.g. `claude-3-5-haiku` → `deepseek-v4-flash:cloud`) |
| **Default model** | Fallback when a requested model isn't recognized |
| **Known models** | Rich entries with per-model provider, reasoning, and capabilities |
| **Auto config** | Search and auto-fill all fields (models.dev; Ollama Cloud from its own `/api/tags` + `/api/show`) |

<details>
<summary><strong>Full remapping example</strong></summary>

```json
{
  "default_model": "glm-5.1:cloud",
  "known_models": [
    {
      "id": "glm-5.1:cloud",
      "provider": "ollama_cloud",
      "reasoning": true,
      "reasoning_effort": ["low", "medium", "high"],
      "context_length": 128000,
      "max_output_tokens": 16384,
      "capabilities": {
        "tool_calling": true,
        "structured_outputs": true,
        "vision": true
      }
    },
    {
      "id": "deepseek-v4-flash:cloud",
      "provider": "ollama_cloud",
      "reasoning": true,
      "reasoning_effort": ["low", "medium", "high"],
      "context_length": 128000,
      "max_output_tokens": 16384,
      "capabilities": {
        "tool_calling": true,
        "structured_outputs": true
      }
    },
    {
      "id": "opencode/deepseek-v4-flash",
      "provider": "opencode_go",
      "reasoning": true,
      "reasoning_effort": ["low", "medium", "high"],
      "context_length": 128000,
      "max_output_tokens": 16384,
      "capabilities": {
        "tool_calling": true,
        "structured_outputs": true
      }
    },
    {
      "id": "deepseek-v4-pro:cloud",
      "provider": "ollama_cloud",
      "reasoning": true,
      "reasoning_effort": ["low", "medium", "high", "max"],
      "context_length": 128000,
      "max_output_tokens": 16384,
      "capabilities": {
        "tool_calling": true,
        "structured_outputs": true
      }
    }
  ],
  "aliases": {
    "claude-3-5-haiku": "deepseek-v4-flash:cloud",
    "claude-3-5-haiku-20241022": "deepseek-v4-flash:cloud",
    "claude-3-haiku-20240307": "deepseek-v4-flash:cloud",
    "claude-haiku-3-5-20241022": "deepseek-v4-flash:cloud"
  }
}
```

</details>

## API endpoints

| Method | Path | Auth | Description |
|---|---|---|---|
| `POST` | `/v1/messages` | `x-api-key` header | Anthropic Messages API |
| `POST` | `/v1/chat/completions` | `Authorization: Bearer <key>` | OpenAI Chat Completions API |
| `POST` | `/v1/responses` | `Authorization: Bearer <key>` | OpenAI Responses API |
| `GET` | `/v1/models` | None | List available models |
| `GET` | `/health` | None | Health check |
| `GET` | `/api/model-info` | None | Look up model details (models.dev; `?provider=ollama_cloud` reads Ollama's `/api/show`) |
| `GET` | `/admin/model-info` | None | Look up model details, scoped to a provider (Ollama Cloud reads Ollama's `/api/show`) |
| `GET` | `/admin/model-search` | None | Search models for a provider (Ollama Cloud searches `/api/tags`) |
| `GET` | `/admin/cost` | None | Estimated model costs from persisted usage + models.dev pricing (`?from&to&provider&model&client&refresh=1`) |
| `POST` | `/v1/messages/count_tokens` | `x-api-key` header | Returns 404 (not supported upstream) |

## Translation support

Prism handles the full protocol translation surface between all API formats — this is what makes any-agent-to-any-provider routing work:

<details>
<summary><strong>Anthropic ↔ Ollama</strong></summary>

**Request mapping:**

| Anthropic | Ollama | Notes |
|---|---|---|
| `messages` | `messages` | Content blocks → string or array |
| `system` | `messages[].role=system` | Injected as first message |
| `max_tokens` | `options.num_predict` | |
| `temperature` / `top_p` / `top_k` | `options.*` | |
| `tools` | `tools` | Schema translation |
| `thinking` | `think` | |
| `stop_sequences` | `options.stop` | |
| `images` (base64) | `images` | Image content blocks → image array |

**Response mapping:**

| Ollama | Anthropic | Notes |
|---|---|---|
| `message.content` | `content[0].text` | Wrapped in content block array |
| `message.tool_calls` | `content[].tool_use` | |
| `message.thinking` | `content[].thinking` | |
| `done_reason: stop` | `stop_reason: end_turn` | |
| `done_reason: length` | `stop_reason: max_tokens` | |
| `done_reason: tool_call` | `stop_reason: tool_use` | |

</details>

<details>
<summary><strong>Anthropic ↔ OpenAI</strong></summary>

**Request mapping:**

| Anthropic | OpenAI | Notes |
|---|---|---|
| `messages` | `messages` | Content blocks → OpenAI format |
| `system` | `messages[].role=system` | |
| `max_tokens` | `max_tokens` | |
| `tools` | `tools` | Schema translation |
| `thinking` | `reasoning_content` | |
| `images` (base64) | `image_url` (data URI) | Image content blocks → OpenAI image parts |

**Response mapping:**

| OpenAI | Anthropic | Notes |
|---|---|---|
| `choices[0].message.content` | `content[0].text` | |
| `choices[0].message.tool_calls` | `content[].tool_use` | |
| `choices[0].message.reasoning_content` | `content[].thinking` | |
| `finish_reason: stop` | `stop_reason: end_turn` | |
| `finish_reason: length` | `stop_reason: max_tokens` | |
| `finish_reason: tool_calls` | `stop_reason: tool_use` | |

</details>

<details>
<summary><strong>OpenAI inbound → Ollama</strong></summary>

When an OpenAI client talks to Prism with an Ollama upstream, Prism translates the full OpenAI Chat Completions request/response format to/from Ollama native format — including streaming, tool calls, reasoning content, and images.

| OpenAI | Ollama | Notes |
|---|---|---|
| `reasoning_effort` | `think` | Any non-"off" value enables thinking |
| `image_url` (data URI) | `images` | Base64 data extracted from data URI |
| `response_format` | — | Passed through when supported |

</details>

<details>
<summary><strong>OpenAI inbound → OpenAI (pass-through)</strong></summary>

When both the client and upstream speak OpenAI format, Prism applies model remapping and forwards the request with minimal modification. Streaming is passed through as-is.

</details>

<details>
<summary><strong>Responses API ↔ Ollama / OpenAI</strong></summary>

Prism translates the OpenAI Responses API (`/v1/responses`) to the upstream format, whether Ollama or OpenAI:

| Responses API | Chat Completions / Ollama | Notes |
|---|---|---|
| `input` (string) | `messages[].role=user` | Simple string input → user message |
| `input` (array of items) | `messages[]` | `message`, `function_call`, `function_call_output`, `custom_tool_call_output` items mapped |
| `instructions` | `messages[].role=system` | System prompt |
| `tools` (function type) | `tools` | `type: function` tools forwarded as-is |
| `tools` (built-in type) | `tools` | Codex built-in tools (apply_patch, local_shell, web_search, etc.) rewrapped as function tools with preserved type mapping |
| `reasoning` | `reasoning_effort` / `think` | Reasoning config → thinking mode |
| `text.format` | `response_format` / `format` | Structured output / JSON schema |
| `max_output_tokens` | `max_tokens` / `options.num_predict` | |
| `temperature` / `top_p` | `temperature` / `top_p` | |

**Response mapping (OpenAI upstream → Responses API):**

| Chat Completions | Responses API | Notes |
|---|---|---|
| `message.content` | `output[].message.content[].output_text` | Text content → output parts |
| `message.reasoning_content` | `output[].reasoning` | Reasoning → reasoning item |
| `message.tool_calls` | `output[].function_call` or `output[].custom_tool_call` | Tool calls mapped back to correct output type |
| `finish_reason: stop` | `status: completed` | |
| `finish_reason: length` | `status: incomplete` | |

**Built-in tool type preservation:** Prism maps Codex built-in tools (apply_patch, local_shell, web_search, computer_use) to function tools for the upstream model, preserving the original type so responses translate back correctly — e.g., `apply_patch` → `custom_tool_call` with `input` field instead of `arguments`.

**Streaming:** Full Responses API streaming event sequence is emitted — `response.created`, `response.output_item.added`, `response.output_text.delta`, `response.output_text.done`, `response.content_part.added/done`, `response.output_item.done`, `response.function_call_arguments.delta/done`, `response.custom_tool_call_input.done`, and `response.completed`.

</details>

<details>
<summary><strong>Codex OAuth direct passthrough</strong></summary>

For Codex (OpenAI) OAuth accounts, Prism routes Responses API requests directly to `chatgpt.com/backend-api/codex/responses` — bypassing `api.openai.com` entirely. This avoids Cloudflare restrictions on bearer tokens and provides native Codex tool support.

For Chat Completions clients (like Factory Droid, OpenCode) that need to reach Codex, Prism translates Chat Completions → Responses API format before forwarding to the Codex backend, so any agent can use your OAuth account regardless of its protocol.

Prism automatically extracts the `chatgpt-account-id` from your JWT token and includes it as a header, so no manual configuration is needed.

</details>

## Streaming

All routing paths support real-time SSE streaming with correct event translation:

| Inbound | Upstream | Streaming |
|---|---|---|
| Anthropic | Ollama | ✅ Newline-delimited JSON → Anthropic SSE |
| Anthropic | OpenAI | ✅ OpenAI SSE → Anthropic SSE |
| OpenAI Chat | Ollama | ✅ Newline-delimited JSON → OpenAI SSE |
| OpenAI Chat | OpenAI | ✅ Pass-through with model remapping |
| OpenAI Chat | Codex (OAuth) | ✅ Chat Completions → Codex Responses SSE |
| OpenAI Responses | Ollama | ✅ Newline-delimited JSON → Responses API SSE events |
| OpenAI Responses | OpenAI | ✅ OpenAI SSE → Responses API SSE events |
| OpenAI Responses | Codex (OAuth) | ✅ Direct passthrough to Codex backend |

Thinking/reasoning blocks, tool calls, and images are fully supported in all streaming paths.

## Auto-start at Login

Prism can start automatically when you log in. Toggle this from the admin UI (**Proxy** tab → **Start at Login**).

**Windows:** Uses the Windows Registry (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`) to launch the Prism executable at login. No admin rights required. Prism rewrites the value at startup whenever it points at a different copy of the binary, so replacing a dev checkout or a portable copy with an MSI install does not leave the old copy starting at login (and both fighting over the proxy port). The installer also adopts an existing entry and removes it on uninstall, provided it was already there when you installed (see [Uninstalling on Windows](#uninstalling-on-windows)).

**macOS:** Uses a LaunchAgent plist (`~/Library/LaunchAgents/com.prism.plist`) to launch Prism at login.

## SearXNG control surface

Prism manages the local SearXNG metasearch instance (introduced in [Free search](#free-search)) from the system tray and the admin UI. It runs as a separate process from the proxy (default `http://127.0.0.1:8888/`); the proxy port (`11434`) is unchanged.

**First Start** bootstraps an isolated Python venv and `pip install`s SearXNG (~80 MB, a minute or two). SearXNG requires Python ≥3.11 (it imports the stdlib `tomllib` module). If no system Python ≥3.11 is found on PATH, Prism downloads a matching [python-build-standalone](https://github.com/astral-sh/python-build-standalone) interpreter (≥3.11) first — so SearXNG runs on machines with no Python installed at all. On Windows, Prism also applies an idempotent patch that makes SearXNG's unconditional `pwd` import conditional, so the webapp launches cleanly.

The generated `settings.yml` inherits SearXNG's full engine set (`use_default_settings`), enables JSON output, and turns the bot limiter **off** — so no Valkey/Redis is required for local single-user use.

| Control | Where |
|---|---|
| Start / Stop / Restart | System tray **SearXNG** menu, or admin UI **SearXNG** tab |
| Auto-start on Prism launch | Admin UI **SearXNG** tab (only triggers if SearXNG is already installed — the first-time download never runs automatically) |
| Structured settings (server / search / UI) | Admin UI **SearXNG** tab → **Settings** card; changes require a Restart to take effect |
| Advanced settings (engines, outgoing, redis) | Edit `settings.yml` directly |

Everything lives under Prism's config dir — `%APPDATA%\prism\searxng\` on Windows, `~/Library/Application Support/prism/searxng/` on macOS (venv, source tree, and `settings.yml`). Deleting that directory or uninstalling Prism removes it completely.

## Limitations

The following features are not supported by upstream providers and are handled gracefully:

- **Anthropic**: `count_tokens`, `tool_choice`, `metadata`, prompt caching, batches, PDF, URL images
- **OpenAI Chat inbound**: `/v1/models` returns a static list from config (not proxied), `parallel_tool_calls`, `logprobs`, `seed`, `user`
- **OpenAI Responses inbound**: `previous_response_id` (conversation continuity), `store`, and built-in tools other than web search (file search, code interpreter). Web search is intercepted and answered locally via the configured search provider.

## Release artifacts

Every release publishes each artifact twice — once under a name that carries its version, and once under the unversioned name releases used before Prism started version-stamping builds:

| Artifact | Version-stamped name | Also published as |
| --- | --- | --- |
| Windows installer | `Prism-0.9.1-Windows-x64.msi` | `Prism-Windows-x64.msi` |
| Windows portable | `prism-0.9.1.exe` | `prism.exe` |
| macOS disk image | `Prism-0.9.1-macOS.dmg` | `Prism-macOS.dmg` |
| macOS auto-update archive | `Prism-0.9.1-macOS.tar.gz` | `Prism-macOS.tar.gz` |
| Linux auto-update archive | `Prism-0.9.1-Linux.tar.gz` | `Prism-Linux.tar.gz` |
| Linux AppImage | `Prism-0.9.1-Linux-x86_64.AppImage` | `Prism-Linux-x86_64.AppImage` |

The two names are byte-identical copies of the same file. The plain names are still published because the in-app updater in versions released before version stamping looks its download up by exact file name — dropping them would leave those installs unable to update themselves. Current versions accept **either** name, so updating from inside the app works no matter which one you downloaded. The plain names will be removed in a later release, once no install that needs them is still updating.

The archives still contain a plain `Prism.app` / `prism` binary: Prism unpacks them over the installed path, so only the archive name carries the version. The portable `prism-0.9.1.exe` and the AppImage replace themselves in place when you update from inside the app, so the name on disk describes what you downloaded, not necessarily what is currently running.

## Building from source

**Windows:**
```powershell
./build.ps1                                  # frontend + prism.exe
./installer/windows/build-msi.ps1            # optional: MSI for prism.exe (Prism-<version>-Windows-x64.msi)
```

Or by hand:
```powershell
go-winres make; go build -ldflags="-H windowsgui" -o prism.exe .
```

The `-H windowsgui` flag hides the console window and enables system tray integration.

The MSI is authored with the [WiX toolset](https://wixtoolset.org/) (v6+, installed as a .NET tool), needs a numeric version, and defaults to a per-user install under `%LOCALAPPDATA%\Programs\Prism`; the package is marked UAC compliant, so neither installing nor updating needs elevation. `-Version` defaults to the newest git tag and `-Output` to `Prism-<version>-Windows-x64.msi`, matching the release asset names. Whatever the build output is called, the installed executable stays `prism.exe` (the package pins `File/@Name`), so shortcuts, auto-start and single-instance locking are unaffected. `build-msi.ps1 -Scope perMachine` produces a machine-wide package instead — that variant needs an elevated `msiexec` to install and upgrade, so it is for manual installs only until the updater learns to elevate.

To run in console mode (for debugging), build without the flag:
```powershell
go build -o prism.exe .
./prism.exe --serve
```

**macOS:**
```bash
CGO_ENABLED=1 go build -ldflags="-X main.version=dev" -o prism .
# Or use the build script to create a signed .app bundle and DMG:
./scripts/build-darwin.sh
```

**Linux:**
```bash
CGO_ENABLED=0 go build -ldflags="-X main.version=dev" -o prism .
```

The AUR package is in `packaging/aur/prism-proxy-bin` (`PKGBUILD` plus the generated `.SRCINFO`); `packaging/aur/README.md` covers the per-release bump, the local build check and publishing to the AUR.

## Verification

**Windows (PowerShell):**
```powershell
# 1. Start Prism
./prism.exe

# 2. Test Anthropic endpoint
Invoke-RestMethod -Uri "http://127.0.0.1:11434/v1/messages" -Method POST `
  -ContentType "application/json" `
  -Headers @{"x-api-key"="prism"} `
  -Body '{"model":"glm-5.1:cloud","max_tokens":50,"messages":[{"role":"user","content":"hi"}]}'

# 3. Test OpenAI Chat Completions endpoint
Invoke-RestMethod -Uri "http://127.0.0.1:11434/v1/chat/completions" -Method POST `
  -ContentType "application/json" `
  -Headers @{"Authorization"="Bearer prism"} `
  -Body '{"model":"glm-5.1:cloud","max_tokens":50,"messages":[{"role":"user","content":"hi"}]}'

# 4. Test OpenAI Responses API endpoint
Invoke-RestMethod -Uri "http://127.0.0.1:11434/v1/responses" -Method POST `
  -ContentType "application/json" `
  -Headers @{"Authorization"="Bearer prism"} `
  -Body '{"model":"glm-5.1:cloud","input":"hi"}'

# 5. Test model listing
Invoke-RestMethod -Uri "http://127.0.0.1:11434/v1/models" -Headers @{"Authorization"="Bearer prism"}

# 6. Test admin UI
Invoke-RestMethod -Uri "http://127.0.0.1:8765/admin/status"
```

**macOS / Linux (bash):**
```bash
# 1. Start Prism
open Prism.app

# 2. Test Anthropic endpoint
curl -s http://127.0.0.1:11434/v1/messages \
  -H "x-api-key: prism" \
  -H "Content-Type: application/json" \
  -d '{"model":"glm-5.1:cloud","max_tokens":50,"messages":[{"role":"user","content":"hi"}]}'

# 3. Test OpenAI Chat Completions endpoint
curl -s http://127.0.0.1:11434/v1/chat/completions \
  -H "Authorization: Bearer prism" \
  -H "Content-Type: application/json" \
  -d '{"model":"glm-5.1:cloud","max_tokens":50,"messages":[{"role":"user","content":"hi"}]}'

# 4. Test OpenAI Responses API endpoint
curl -s http://127.0.0.1:11434/v1/responses \
  -H "Authorization: Bearer prism" \
  -H "Content-Type: application/json" \
  -d '{"model":"glm-5.1:cloud","input":"hi"}'

# 5. Test model listing
curl -s http://127.0.0.1:11434/v1/models -H "Authorization: Bearer prism"

# 6. Test admin UI
curl -s http://127.0.0.1:8765/admin/status
```

---

### Acknowledgments

The **Codex Desktop & CLI integration** (native model selector support) was inspired by and reverse-engineered from [codex-shim](https://github.com/sybil-solutions/codex-shim) by [Sybil Solutions](https://github.com/sybil-solutions). Their work on the Responses API translation layer, `custom_model_catalog.json` format, `config.toml` managed blocks, and the ASAR patch for the model picker provided the blueprint for Prism's Codex support. If you need a standalone Python-based shim with additional features (Cursor passthrough, ChatGPT passthrough, auto-router, web picker UI), check out their project.

---

<div align="center">

*Prism — connect any agent. route any model. stream any protocol.*

</div>

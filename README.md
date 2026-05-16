# public-apis-agent

A Go agent that answers questions about **public APIs** using each API's official documentation as the only source of truth. Built on [Google ADK for Go](https://pkg.go.dev/google.golang.org/adk) with Gemini as the LLM. User-facing responses are in **pt-BR**; code, identifiers, and internal comments are English.

- Module path: `github.com/AmandaIsrael/public-apis-agent`
- Go toolchain: **1.26.1**

## Quick start

```bash
cp .env.example .env
# edit .env and set GOOGLE_API_KEY=...

make adk        # console REPL
make adk-web    # ADK dev WebUI + REST API on :8080
```

### Configuration

`GOOGLE_API_KEY` is the only required environment variable. Everything else has defaults in `internal/config/config.go`:

| Var | Default | Purpose |
|---|---|---|
| `GOOGLE_API_KEY` | _(required)_ | Gemini API key |
| `GEMINI_MODEL` | `gemini-2.5-flash-lite` | Model id used for all agents |
| `REGISTRY_PATH` | `data/apis.json` | Path to the public-APIs catalog |
| `FETCH_TIMEOUT` | `15s` | Per-request HTTP timeout for `fetch_doc` |
| `PORT` | `8080` | HTTP port (ADK WebUI / REST API) |
| `READ_TIMEOUT` | `10s` | HTTP server read timeout |
| `WRITE_TIMEOUT` | `60s` | HTTP server write timeout |
| `SHUTDOWN_GRACE` | `10s` | Graceful shutdown window |
| `LOG_LEVEL` | `info` | slog level |
| `APP_NAME` | `public-apis-agent` | Identifier used in logs |

Durations accept any `time.ParseDuration` form (`15s`, `1m30s`, etc.).

## Common commands

| Command | What it does |
|---|---|
| `make adk` | Run the agent as a console REPL via ADK's universal launcher. |
| `make adk-web` | Boot ADK dev WebUI + REST API on `:8080`. Fastest way to exercise the agent end-to-end. |
| `make test` | Run all unit tests (`go test ./...`). |
| `make lint` | `go vet ./...` plus a `gofmt -l .` check. |
| `make build` | Build binaries under `bin/`. |
| `make docker-up` / `docker-down` | Bring the API up/down via `docker-compose`. |
| `make clean` | Remove `bin/`. |

Run a single test:

```bash
go test ./internal/usecase/guardrails -run TestCitationAfterModel -v
```

**Container quirk**: the ADK launcher needs subcommands at runtime (`web webui api`). The Dockerfile's `CMD` already passes them — do not remove them or the container will exit at boot with "no active sublaunchers found".

## Architecture

### Agent tree

```
api_orchestrator (root, LLM)
├── list_apis            (function tool)        — enumerate registry entries
├── select_api           (function tool)        — persist current_api_id in session state
├── search_apis_agent    (agenttool → LLM)      — retrieves doc snippets
│       └── fetch_doc    (function tool)        — HTTP GET inside doc_base_url + HTML→text
└── summary_agent        (agenttool → LLM)      — turns snippets into a didactic pt-BR answer
```

The root prompt enforces: to answer any question about the selected API, the orchestrator **must** call `search_apis_agent` and then `summary_agent` within the same turn — never one without the other, never out of order.

### Layering

```
cmd/adk/main.go                 — ADK launcher entry point (console + webui)
internal/config/                — env-driven Config
internal/usecase/apiregistry/   — in-memory catalog loaded from data/apis.json + URLAllowed
internal/usecase/sessionkeys/   — typed state-key constants shared across tools/guardrails
internal/usecase/agent/         — root_agent, search_apis_agent, summary_agent
internal/usecase/tool/          — list_apis, select_api, fetch_doc (functiontool.New)
internal/usecase/guardrails/    — BeforeAgent / BeforeTool / AfterTool / AfterModel callbacks
data/apis.json                  — static API registry
```

`internal/usecase` is the application core. `internal/config` is the only outer ring. There is no controller/HTTP layer in code — ADK's launcher supplies the WebUI/REST surface.

### Guardrails (deterministic, code-level)

These complement the prompt-level rules. All session-state keys live in `internal/usecase/sessionkeys`, typed as `Key` so misspellings fail at compile time.

| Callback | Hook point | Behavior |
|---|---|---|
| `NewResetTurnBeforeAgent` | BeforeAgent (root) | Clears per-turn flags at the start of every user turn. |
| `NewMarkSearchInvokedBeforeTool` | BeforeTool (root) | Flips `SearchInvoked = true` whenever the root delegates to `search_apis_agent`. |
| `NewMaxFetchesBeforeTool` | BeforeTool (search agent) | Refuses the `fetch_doc` call once the per-turn counter hits `MaxFetchesPerTurn` (3). |
| `NewRecordFetchedURLAfterTool` | AfterTool (search agent) | Appends each `fetch_doc` URL to `FetchedURLs` and increments `FetchCount`. |
| `NewURLAllowlistAfterModel` | AfterModel (root) | Rejects final replies citing URLs outside the selected API's `doc_base_url`. Uses `apiregistry.URLAllowed` (host-exact + path-boundary), not a string prefix. |
| `NewCitationAfterModel` | AfterModel (root) | When the search sub-agent was invoked this turn, the final reply must cite at least one fetched URL (normalized: trailing-slash and host casing are folded). Otherwise the model output is replaced with a fixed pt-BR fallback. |

### Per-turn state contract

A "turn" = one root-agent invocation. The reset callback wipes `FetchedURLs`, `SearchInvoked`, and `FetchCount` so citation, URL-allowlist, and max-fetches enforcement is local to the current user message. `CurrentAPI` / `CurrentAPIID` persist across turns (set by `select_api`).

## Registered APIs

The agent currently ships with the following public APIs in `data/apis.json`. Use `list_apis` in the chat to enumerate them at runtime.

| `id` | Name | `doc_base_url` | Seed topics |
|---|---|---|---|
| `conta_azul` | Conta Azul | https://developers.contaazul.com | `introduction`, `auth`, `endpoints` |
| `mercado_livre` | Mercado Livre | https://developers.mercadolivre.com.br | `guia_produtos` |
| `tray` | Tray | https://developers.tray.com.br | `como_integrar` |
| `hotmart` | Hotmart | https://developers.hotmart.com/docs/pt-BR | `introduction` |

Seed topics are starting points — the agent can follow links inside `doc_base_url` via `fetch_doc(url=...)` to drill into related pages.

## Adding a new public API

1. Append an entry to `data/apis.json` with a stable `id`, the canonical `doc_base_url`, and the set of `topics` you want to surface to the LLM.
2. Verify the doc site renders meaningful text under `<main>`/`<article>` (single-page-app sites with client-side rendering will return empty content from `fetch_doc`).
3. No Go changes required unless the new API needs custom fetch logic (auth, JSON-only docs, etc.) — in which case extend `fetch_doc` rather than forking it.

Example entry:

```json
{
  "id": "conta_azul",
  "name": "Conta Azul",
  "description": "API pública do Conta Azul...",
  "doc_base_url": "https://developers.contaazul.com",
  "topics": {
    "introduction": "https://developers.contaazul.com/introduction",
    "auth": "https://developers.contaazul.com/auth",
    "endpoints": "https://developers.contaazul.com/aboutapis"
  }
}
```

## Conventions

- **Tool definitions** use `functiontool.New` with typed args/result structs and `jsonschema:"…"` field tags — these tags surface to the LLM as the parameter docs. Keep them concrete and example-rich.
- **Agent instructions** are templated with `{state_key?}` interpolation by ADK (e.g. `{current_api?}`). The `?` suffix makes the substitution optional.
- **Logging**: `slog.WarnContext(ctx, …)` from guardrail callbacks; never panic from a callback.
- **HTML scraping** in `fetch_doc` transcodes to UTF-8 via `Content-Type`, prefers `<main>`/`<article>` content, strips `<script>`/`<style>`/`<noscript>`, collapses whitespace, and truncates at `maxContentChars` (16000). The result reports `truncated`.

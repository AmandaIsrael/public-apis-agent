package guardrails

import (
	"fmt"
	"log/slog"

	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/session"
	"google.golang.org/adk/tool"
)

// SearchAPIsAgentName is the canonical name shared by the search sub-agent
// (passed to llmagent.New) and the tool produced by agenttool.New(searchAgent).
// ADK uses an agent's Name as its tool name, so both packages reference this
// constant to keep them in lockstep.
const SearchAPIsAgentName = "search_apis_agent"

// FetchDocToolName matches the tool registered in fetch_api_doc.go.
const FetchDocToolName = "fetch_doc"

// MaxFetchesPerTurn is the cap enforced by NewMaxFetchesBeforeTool: an initial
// fetch plus up to two follow-ups, matching the search agent's prompt rule.
const MaxFetchesPerTurn = 3

// NewMarkSearchInvokedBeforeTool registers on the ROOT agent. When the LLM
// decides to call the search_apis_agent agenttool, we flip a per-turn flag so
// the citation guardrail (NewCitationAfterModel) knows to enforce grounding.
// Returning nil args delegates to the normal tool execution.
func NewMarkSearchInvokedBeforeTool() llmagent.BeforeToolCallback {
	return func(ctx tool.Context, t tool.Tool, args map[string]any) (map[string]any, error) {
		if err := markSearchInvokedFor(ctx.State(), t.Name()); err != nil {
			slog.WarnContext(ctx, "guardrail.mark_search: failed to set state", "error", err)
		}
		return nil, nil
	}
}

// NewMaxFetchesBeforeTool registers on the SEARCH agent. It refuses the
// fetch_doc call when the per-turn counter has already hit MaxFetchesPerTurn,
// enforcing the "at most 2 follow-up fetches" rule that lived only in the
// search agent's prompt. Returning a non-nil error short-circuits the tool
// execution and surfaces the message to the LLM, which then composes a graceful
// reply (or hands back to the orchestrator).
func NewMaxFetchesBeforeTool() llmagent.BeforeToolCallback {
	return func(ctx tool.Context, t tool.Tool, args map[string]any) (map[string]any, error) {
		err := checkMaxFetchesFor(ctx.State(), t.Name())
		if err != nil {
			slog.WarnContext(ctx, "guardrail.max_fetches: blocked", "error", err)
		}
		return nil, err
	}
}

// NewRecordFetchedURLAfterTool registers on the SEARCH agent. After every
// fetch_doc call, we extract the resulting URL and append it to the per-turn
// list consumed by NewCitationAfterModel and (optionally) used to debug
// allowlist violations. Returning nil leaves the tool result untouched.
func NewRecordFetchedURLAfterTool() llmagent.AfterToolCallback {
	return func(ctx tool.Context, t tool.Tool, args, result map[string]any, toolErr error) (map[string]any, error) {
		if err := recordFetchedURLFor(ctx.State(), t.Name(), result, toolErr); err != nil {
			slog.WarnContext(ctx, "guardrail.record_url: failed to append", "error", err)
		}
		return nil, nil
	}
}

// markSearchInvokedFor flips the per-turn SearchInvoked flag iff toolName
// matches the search agent. Returns a non-nil error only when the underlying
// session.State write fails.
func markSearchInvokedFor(st session.State, toolName string) error {
	if toolName != SearchAPIsAgentName {
		return nil
	}
	return setSearchInvoked(st)
}

// checkMaxFetchesFor returns a non-nil error when toolName == FetchDocToolName
// and the per-turn counter has already reached MaxFetchesPerTurn. The error
// short-circuits the tool execution and surfaces a message to the LLM.
func checkMaxFetchesFor(st session.State, toolName string) error {
	if toolName != FetchDocToolName {
		return nil
	}
	if count := getFetchCount(st); count >= MaxFetchesPerTurn {
		return fmt.Errorf("fetch_doc budget exhausted (1 initial + %d follow-ups already used) — return the snippets you already have", MaxFetchesPerTurn-1)
	}
	return nil
}

// recordFetchedURLFor appends the "url" field of a successful fetch_doc result
// to the per-turn list. No-ops on tool errors, non-fetch tools, or missing/
// non-string url fields. Returns the session.State error if the append fails.
func recordFetchedURLFor(st session.State, toolName string, result map[string]any, toolErr error) error {
	if toolErr != nil || toolName != FetchDocToolName {
		return nil
	}
	raw, ok := result["url"]
	if !ok {
		return nil
	}
	url, ok := raw.(string)
	if !ok || url == "" {
		return nil
	}
	return appendFetchedURL(st, url)
}

package guardrails

import (
	"log/slog"

	"google.golang.org/adk/agent"
	"google.golang.org/genai"
)

// NewResetTurnBeforeAgent builds a BeforeAgentCallback that clears the
// per-turn guardrail state at the start of each root-agent invocation.
// Returning nil keeps the agent's normal flow.
func NewResetTurnBeforeAgent() agent.BeforeAgentCallback {
	return func(ctx agent.CallbackContext) (*genai.Content, error) {
		if err := resetTurn(ctx.State()); err != nil {
			slog.WarnContext(ctx, "guardrail.reset_turn: failed to reset state", "error", err)
		}
		return nil, nil
	}
}

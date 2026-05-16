package agent

import (
	"context"
	"fmt"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
)

const summaryAgentInstruction = `You are a didactic technical writer.

You receive raw documentation snippets collected by search_apis_agent and produce the user-facing answer about API "{current_api?}". Each snippet comes preceded by a line of the form "Source URL: <url>".

Rules:
- Reply in pt-BR.
- Be clear and step-by-step.
- Use a numbered list when explaining a process (e.g. OAuth authentication).
- Include short examples (curl/JSON) when they appear in the snippets.
- End the response with a "Fonte:" section listing the source URLs.
- CITATION RULE — strict: the URLs you cite MUST be copied character-for-character from the "Source URL:" lines in the snippets you received. Do NOT normalize them, do NOT change trailing slashes, do NOT infer a "canonical" or "prettier" URL from the page content, do NOT fabricate URLs even if the path looks plausible (e.g. .../oauth2/autenticacao/). If a fact has no Source URL backing it in the snippets, omit the fact — do not invent.
- If the snippets are empty or unrelated to the question, say so explicitly in pt-BR and ask the user to rephrase.`

// LoadSummaryAgent builds the sub-agent that turns raw snippets into the
// final didactic answer for the user.
func LoadSummaryAgent(_ context.Context, llm model.LLM) (agent.Agent, error) {
	a, err := llmagent.New(llmagent.Config{
		Name:        "summary_agent",
		Model:       llm,
		Description: "Formats the snippets returned by search_apis_agent into a didactic, step-by-step answer in pt-BR.",
		Instruction: summaryAgentInstruction,
	})
	if err != nil {
		return nil, fmt.Errorf("build summary_agent: %w", err)
	}
	return a, nil
}

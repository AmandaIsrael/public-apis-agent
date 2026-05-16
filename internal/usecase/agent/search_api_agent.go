package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/guardrails"
	localtool "github.com/AmandaIsrael/public-apis-agent/internal/usecase/tool"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/tool"
)

const searchAPIsAgentInstruction = `You are a researcher of the official documentation of API "{current_api?}".

Your job: collect documentation snippets relevant to the user's question by calling fetch_doc.

Strategy:
1. If the question maps to a known topic (e.g. "auth", "endpoints", "introduction"), call fetch_doc with that topic.
2. If the returned page references other URLs inside the same doc_base_url that look more specific to the question, call fetch_doc with that url. At most 2 follow-up fetches.
3. If "{current_api?}" is empty, return an error asking the user to call select_api first.

Output format — REQUIRED, no exceptions:
For every fetch_doc call that succeeded, emit one block in this exact shape (preserve line breaks):

Source URL: <copy the "url" field from fetch_doc verbatim — do not normalize, do not add or remove trailing slashes, do not infer a "canonical" URL from the content>
Snippet:
<the "content" field from fetch_doc, possibly trimmed to the parts relevant to the question>

Never invent content. Never invent URLs. Only emit URLs that fetch_doc actually returned in this turn. If fetch_doc returned zero successful results, say so explicitly instead of fabricating snippets.`

// LoadSearchAPIsAgent builds the sub-agent that performs agentic web
// retrieval over the currently selected API documentation. fetchTimeout sets
// the per-request HTTP timeout used by fetch_doc; pass <=0 for the default.
func LoadSearchAPIsAgent(_ context.Context, llm model.LLM, reg *apiregistry.Registry, fetchTimeout time.Duration) (agent.Agent, error) {
	fetchTool, err := localtool.NewFetchDocTool(reg, localtool.NewDefaultFetchClient(fetchTimeout))
	if err != nil {
		return nil, fmt.Errorf("fetch_doc tool: %w", err)
	}
	a, err := llmagent.New(llmagent.Config{
		Name:        guardrails.SearchAPIsAgentName,
		Model:       llm,
		Description: "Fetches snippets from the official documentation of the currently selected API.",
		Instruction: searchAPIsAgentInstruction,
		Tools:       []tool.Tool{fetchTool},
		BeforeToolCallbacks: []llmagent.BeforeToolCallback{
			guardrails.NewMaxFetchesBeforeTool(),
		},
		AfterToolCallbacks: []llmagent.AfterToolCallback{
			guardrails.NewRecordFetchedURLAfterTool(),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("build search_apis_agent: %w", err)
	}
	return a, nil
}

package guardrails

import (
	"log/slog"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

const citationRejectionMessage = "Não consegui fundamentar a resposta na documentação oficial. Tente reformular a pergunta — por exemplo: 'qual é o processo de autenticação?'. Você também pode pedir 'liste as APIs disponíveis' ou trocar a API atual."

// NewCitationAfterModel builds an AfterModelCallback that enforces citation
// grounding: when the search sub-agent was invoked during this turn, the
// final assistant text must cite at least one URL that fetch_doc actually
// returned. Otherwise the model output is replaced with a fixed pt-BR
// fallback. When the search sub-agent was NOT invoked (capability question,
// list_apis, select_api confirmation), the callback is a no-op.
func NewCitationAfterModel() llmagent.AfterModelCallback {
	return func(ctx agent.CallbackContext, resp *model.LLMResponse, llmErr error) (*model.LLMResponse, error) {
		if llmErr != nil || resp == nil || resp.Content == nil {
			return nil, nil
		}
		if hasFunctionCall(resp.Content) {
			return nil, nil
		}
		if !getSearchInvoked(ctx.State()) {
			return nil, nil
		}
		text := concatTextParts(resp.Content)
		if text == "" {
			return nil, nil
		}

		fetched := getFetchedURLs(ctx.State())
		if citesAny(text, fetched) {
			return nil, nil
		}
		slog.WarnContext(ctx, "guardrail.citation: response cites no fetched URL",
			"fetched_urls", fetched,
			"cited_urls", extractURLs(text))
		return &model.LLMResponse{
			Content: genai.NewContentFromText(citationRejectionMessage, genai.RoleModel),
		}, nil
	}
}

// citesAny reports whether text contains at least one URL present in fetched.
// Comparison is normalized: trailing slash on the path is dropped and the host
// is case-folded. Empty fetched always returns false — we required search to
// have been invoked, so the absence of fetched URLs means nothing to cite.
func citesAny(text string, fetched []string) bool {
	if len(fetched) == 0 {
		return false
	}
	set := make(map[string]struct{}, len(fetched))
	for _, u := range fetched {
		set[normalizeURL(u)] = struct{}{}
	}
	for _, u := range extractURLs(text) {
		if _, ok := set[normalizeURL(u)]; ok {
			return true
		}
	}
	return false
}

package guardrails

import (
	"log/slog"
	"net/url"
	"regexp"
	"strings"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/sessionkeys"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

const (
	urlRejectionMessage = "Detectei uma referência fora da documentação oficial da API selecionada. Por favor, refaça a pergunta — só consigo responder com base nas URLs cadastradas para essa API."
)

var urlRegex = regexp.MustCompile(`https?://[^\s,<>"']+`)

// extractURLs returns all http(s) URLs found in text, with trailing
// punctuation trimmed. Trailing parens and brackets are stripped only when
// they are unbalanced with respect to openers inside the captured URL — so
// "(https://x.io/page)" yields "https://x.io/page" but
// "https://x.io/Foo_(bar)" is preserved intact.
func extractURLs(text string) []string {
	raw := urlRegex.FindAllString(text, -1)
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, u := range raw {
		if trimmed := trimURLPunctuation(u); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// trimURLPunctuation strips trailing characters that almost certainly belong
// to the surrounding prose rather than the URL: sentence terminators and
// closing parens/brackets that don't have a matching opener inside the URL.
func trimURLPunctuation(u string) string {
	for len(u) > 0 {
		last := u[len(u)-1]
		switch last {
		case '.', ',', ';', ':', '!', '?':
			u = u[:len(u)-1]
		case ')':
			if strings.Count(u, ")") > strings.Count(u, "(") {
				u = u[:len(u)-1]
				continue
			}
			return u
		case ']':
			if strings.Count(u, "]") > strings.Count(u, "[") {
				u = u[:len(u)-1]
				continue
			}
			return u
		default:
			return u
		}
	}
	return u
}

// normalizeURL returns a canonical form of u so that two URLs that differ only
// in cosmetic ways (host casing, trailing slash on path, scheme casing) compare
// equal. Returns the input unchanged when it cannot be parsed.
func normalizeURL(u string) string {
	parsed, err := url.Parse(strings.TrimSpace(u))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return u
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	if len(parsed.Path) > 1 {
		parsed.Path = strings.TrimRight(parsed.Path, "/")
	}
	return parsed.String()
}

// NewURLAllowlistAfterModel builds an AfterModelCallback that rejects model
// responses citing URLs outside the doc_base_url of the currently selected
// API. When the response contains function-call parts (an intermediate
// orchestration step), the callback is a no-op. When no API has been selected
// yet, the callback is also a no-op (the prompt rules ask the user to select).
func NewURLAllowlistAfterModel(reg *apiregistry.Registry) llmagent.AfterModelCallback {
	return func(ctx agent.CallbackContext, resp *model.LLMResponse, llmErr error) (*model.LLMResponse, error) {
		if llmErr != nil || resp == nil || resp.Content == nil {
			return nil, nil
		}
		if hasFunctionCall(resp.Content) {
			return nil, nil
		}
		text := concatTextParts(resp.Content)
		if text == "" {
			return nil, nil
		}

		idAny, err := ctx.State().Get(sessionkeys.CurrentAPIID.String())
		if err != nil || idAny == nil {
			return nil, nil
		}
		id, _ := idAny.(string)
		entry, ok := reg.Get(id)
		if !ok {
			return nil, nil
		}

		if offending, found := findOffendingURL(text, entry); found {
			slog.WarnContext(ctx, "guardrail.url_allowlist: rejected response",
				"api_id", id, "offending_url", offending)
			return &model.LLMResponse{
				Content: genai.NewContentFromText(urlRejectionMessage, genai.RoleModel),
			}, nil
		}
		return nil, nil
	}
}

// findOffendingURL scans text for URLs and returns the first one that is
// outside entry.DocBaseURL. found=true means an offending URL was located;
// found=false means every URL passed (or none existed).
func findOffendingURL(text string, entry apiregistry.APIEntry) (string, bool) {
	for _, u := range extractURLs(text) {
		if !apiregistry.URLAllowed(entry, u) {
			return u, true
		}
	}
	return "", false
}

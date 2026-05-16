package tool

import (
	"strings"
	"unicode"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
)

// ListAPIsArgs is intentionally empty: the tool returns the full registry.
type ListAPIsArgs struct{}

// APISummary is a per-entry view returned by list_apis. The struct tags drive
// what the LLM sees in the tool schema; the values are populated by
// buildListResult.
type APISummary struct {
	ID          string   `json:"id"           jsonschema:"Stable identifier of the API; pass to select_api."`
	Name        string   `json:"name"         jsonschema:"Human readable name of the API."`
	Description string   `json:"description"  jsonschema:"Short description of what this API exposes."`
	DocBaseURL  string   `json:"doc_base_url" jsonschema:"Canonical base URL of the API's official documentation. Use this to ground follow-up phrasing (e.g. 'I'll consult the docs at <doc_base_url>'); fetch_doc enforces this as the allowlist for the selected API."`
	Topics      []string `json:"topics"       jsonschema:"Documentation topics available for this API (e.g. auth, endpoints)."`
}

// ListAPIsResult is what the LLM receives from list_apis. FormattedMessage is a
// ready-to-emit pt-BR rendering of the catalog so the orchestrator can echo it
// verbatim — keeping presentation logic out of the prompt.
type ListAPIsResult struct {
	APIs             []APISummary `json:"apis"`
	FormattedMessage string       `json:"formatted_message"`
}

// NewListAPIsTool builds the list_apis tool backed by the given registry.
func NewListAPIsTool(reg *apiregistry.Registry) (tool.Tool, error) {
	handler := func(_ tool.Context, _ ListAPIsArgs) (ListAPIsResult, error) {
		return buildListResult(reg), nil
	}
	return functiontool.New(functiontool.Config{
		Name:        "list_apis",
		Description: "Lists all public APIs the agent can answer questions about. Call this when the user asks which APIs are supported or has not selected one yet. Echo formatted_message verbatim back to the user.",
	}, handler)
}

// buildListResult is the pure logic behind the list_apis tool: it reads the
// registry, projects each entry into APISummary, and renders a pt-BR bullet
// list the orchestrator is instructed to echo verbatim.
func buildListResult(reg *apiregistry.Registry) ListAPIsResult {
	entries := reg.List()
	out := ListAPIsResult{APIs: make([]APISummary, 0, len(entries))}
	for _, e := range entries {
		out.APIs = append(out.APIs, APISummary{
			ID:          e.ID,
			Name:        e.Name,
			Description: e.Description,
			DocBaseURL:  e.DocBaseURL,
			Topics:      apiregistry.TopicKeys(e),
		})
	}
	out.FormattedMessage = renderCatalogMessage(out.APIs)
	return out
}

// renderCatalogMessage produces the pt-BR bullet list the orchestrator should
// emit when the user asks which APIs are supported. Lives next to the data so
// formatting drift between prompt and code is caught at compile time.
func renderCatalogMessage(apis []APISummary) string {
	if len(apis) == 0 {
		return "Nenhuma API pública está cadastrada no momento."
	}
	var b strings.Builder
	b.WriteString("Estas são as APIs públicas que conheço:\n\n")
	for _, a := range apis {
		b.WriteString("- **")
		b.WriteString(a.Name)
		b.WriteString("** (`")
		b.WriteString(a.ID)
		b.WriteString("`) — ")
		b.WriteString(firstSentence(a.Description))
		if len(a.Topics) > 0 {
			b.WriteString(" Tópicos disponíveis: ")
			b.WriteString(strings.Join(a.Topics, ", "))
			b.WriteByte('.')
		}
		b.WriteByte('\n')
	}
	b.WriteString("\nQual delas você quer usar? Posso selecioná-la pra você.")
	return b.String()
}

// firstSentence returns the first sentence of s, falling back to s itself
// when no terminator is found. A terminator counts only when it sits at
// end-of-string OR is followed by whitespace AND the next non-whitespace rune
// is uppercase — so periods inside URLs (.com/auth), abbreviations like "e.g."
// or "i.e.", and Portuguese mid-sentence abbreviations don't truncate the
// description prematurely. The trade-off: descriptions whose second sentence
// starts with a lowercase letter won't split, but that's unusual prose and a
// safer default than chopping at "e.g.".
func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	runes := []rune(s)
	for i, c := range runes {
		if c != '.' && c != '!' && c != '?' {
			continue
		}
		if i == len(runes)-1 {
			return s
		}
		if !unicode.IsSpace(runes[i+1]) {
			continue
		}
		next := nextNonSpaceRune(runes[i+1:])
		if next == 0 || unicode.IsUpper(next) {
			return strings.TrimSpace(string(runes[:i+1]))
		}
	}
	return s
}

// nextNonSpaceRune returns the first non-whitespace rune in rs, or 0 when rs
// contains only whitespace.
func nextNonSpaceRune(rs []rune) rune {
	for _, r := range rs {
		if !unicode.IsSpace(r) {
			return r
		}
	}
	return 0
}

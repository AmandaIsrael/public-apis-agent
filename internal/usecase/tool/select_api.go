package tool

import (
	"fmt"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/sessionkeys"
	"google.golang.org/adk/session"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
)

type SelectAPIArgs struct {
	APIID string `json:"api_id" jsonschema:"ID of the API to select. Must match one of the IDs returned by list_apis."`
}

type SelectAPIResult struct {
	APIID   string `json:"api_id"`
	Name    string `json:"name"`
	Message string `json:"message"`
}

// NewSelectAPITool builds the select_api tool. On success it persists the
// chosen API into the session state under sessionkeys.CurrentAPI / CurrentAPIID.
func NewSelectAPITool(reg *apiregistry.Registry) (tool.Tool, error) {
	handler := func(tctx tool.Context, args SelectAPIArgs) (SelectAPIResult, error) {
		entry, err := resolveSelectedEntry(reg, args.APIID)
		if err != nil {
			return SelectAPIResult{}, err
		}
		if err := applySelectedAPIToState(tctx.State(), entry); err != nil {
			return SelectAPIResult{}, err
		}
		return SelectAPIResult{
			APIID:   entry.ID,
			Name:    entry.Name,
			Message: fmt.Sprintf("API %q selected. You can now ask questions about it.", entry.Name),
		}, nil
	}
	return functiontool.New(functiontool.Config{
		Name:        "select_api",
		Description: "Selects which public API the user wants to ask about. Persists the choice in session state so subsequent agents (search_apis_agent, summary_agent) operate on the right docs.",
	}, handler)
}

// resolveSelectedEntry returns the registry entry for apiID, or a descriptive
// error suitable to send back to the LLM (instructs it to call list_apis).
func resolveSelectedEntry(reg *apiregistry.Registry, apiID string) (apiregistry.APIEntry, error) {
	entry, ok := reg.Get(apiID)
	if !ok {
		return apiregistry.APIEntry{}, fmt.Errorf("unknown api_id %q: call list_apis to see supported APIs", apiID)
	}
	return entry, nil
}

// applySelectedAPIToState writes the selected entry into the session-state
// keys consumed by downstream agents and the fetch_doc tool. Wraps state errors
// with the key name so the failure is debuggable.
func applySelectedAPIToState(st session.State, entry apiregistry.APIEntry) error {
	if err := st.Set(sessionkeys.CurrentAPI.String(), entry.Name); err != nil {
		return fmt.Errorf("set %s: %w", sessionkeys.CurrentAPI, err)
	}
	if err := st.Set(sessionkeys.CurrentAPIID.String(), entry.ID); err != nil {
		return fmt.Errorf("set %s: %w", sessionkeys.CurrentAPIID, err)
	}
	return nil
}

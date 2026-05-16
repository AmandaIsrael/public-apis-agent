// Package guardrails contains deterministic, code-level guardrails plugged
// into the ADK agent tree as callbacks. They complement the prompt-level
// rules in the agent Instruction strings.
package guardrails

import (
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/sessionkeys"
	"google.golang.org/adk/session"
)

// resetTurn clears the per-turn guardrail state. Called at the start of every
// root-agent invocation by NewResetTurnBeforeAgent.
func resetTurn(st session.State) error {
	if err := st.Set(sessionkeys.FetchedURLs.String(), []string{}); err != nil {
		return err
	}
	if err := st.Set(sessionkeys.SearchInvoked.String(), false); err != nil {
		return err
	}
	return st.Set(sessionkeys.FetchCount.String(), 0)
}

// appendFetchedURL appends url to the per-turn list of fetched URLs and
// increments the per-turn fetch counter consumed by the max-fetches guard.
func appendFetchedURL(st session.State, url string) error {
	cur := getFetchedURLs(st)
	cur = append(cur, url)
	if err := st.Set(sessionkeys.FetchedURLs.String(), cur); err != nil {
		return err
	}
	return st.Set(sessionkeys.FetchCount.String(), getFetchCount(st)+1)
}

// getFetchedURLs returns the per-turn fetched URLs, or an empty slice when
// the key is unset or holds an unexpected type. The []any branch keeps the
// guardrail alive across session-state JSON round-trips that erase concrete
// slice types.
func getFetchedURLs(st session.State) []string {
	v, err := st.Get(sessionkeys.FetchedURLs.String())
	if err != nil || v == nil {
		return nil
	}
	switch s := v.(type) {
	case []string:
		return s
	case []any:
		out := make([]string, 0, len(s))
		for _, x := range s {
			if str, ok := x.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return nil
}

// getSearchInvoked returns whether the search sub-agent was invoked this turn.
func getSearchInvoked(st session.State) bool {
	v, err := st.Get(sessionkeys.SearchInvoked.String())
	if err != nil || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

// setSearchInvoked marks that the search sub-agent was invoked this turn.
func setSearchInvoked(st session.State) error {
	return st.Set(sessionkeys.SearchInvoked.String(), true)
}

// getFetchCount returns the number of fetch_doc calls already made in the
// current turn. Defaults to 0 when the key is unset or non-numeric.
func getFetchCount(st session.State) int {
	v, err := st.Get(sessionkeys.FetchCount.String())
	if err != nil || v == nil {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

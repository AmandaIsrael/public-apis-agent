// Package sessionkeys holds every key written to or read from the ADK session
// state by this service. Centralizing the constants here makes the data shared
// across the orchestrator, sub-agents, tools, and guardrails machine-checkable:
// any drift in the spelling fails at compile time instead of leaking into a
// silently broken guardrail.
package sessionkeys

// Key is a typed alias for state map keys. Using a named string makes "passed
// the wrong key" a compile error rather than a runtime no-op.
type Key string

// String returns the underlying key as a plain string, matching the signature
// the ADK session.State methods expect.
func (k Key) String() string { return string(k) }

// Cross-turn keys — survive across user turns until the user picks a different
// API or the session ends.
const (
	// CurrentAPI holds the human-readable name of the selected API; used by
	// agent instruction templates via {current_api?}.
	CurrentAPI Key = "current_api"
	// CurrentAPIID holds the registry id of the selected API; used by
	// fetch_doc and by guardrails to look up the entry.
	CurrentAPIID Key = "current_api_id"
)

// Per-turn keys — reset by the root agent's BeforeAgent callback at the start
// of every user turn.
const (
	// FetchedURLs is the list of URLs successfully returned by fetch_doc
	// during the current turn (type: []string). Citation guardrail uses it
	// to verify the model's reply is grounded in real fetches.
	FetchedURLs Key = "guardrail_fetched_urls"
	// SearchInvoked is true once the orchestrator delegated to the search
	// sub-agent during the current turn (type: bool). Citation guardrail
	// uses it to know when to enforce grounding.
	SearchInvoked Key = "guardrail_search_invoked"
	// FetchCount is the number of successful fetch_doc calls made during
	// the current turn (type: int). Used to enforce the at-most-2-follow-up
	// rule via a BeforeTool guard on the search agent.
	FetchCount Key = "guardrail_fetch_count"
)

package guardrails

import (
	"errors"
	"iter"
	"testing"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/sessionkeys"
	"google.golang.org/adk/session"
)

// fakeState is a minimal in-memory implementation of session.State used
// across all guardrail unit tests.
type fakeState struct {
	m map[string]any
}

func newFakeState() *fakeState { return &fakeState{m: map[string]any{}} }

func (f *fakeState) Get(k string) (any, error) {
	v, ok := f.m[k]
	if !ok {
		return nil, errors.New("not found")
	}
	return v, nil
}

func (f *fakeState) Set(k string, v any) error {
	f.m[k] = v
	return nil
}

func (f *fakeState) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for k, v := range f.m {
			if !yield(k, v) {
				return
			}
		}
	}
}

var _ session.State = (*fakeState)(nil)

func TestResetTurn_ClearsState(t *testing.T) {
	st := newFakeState()
	_ = st.Set(sessionkeys.FetchedURLs.String(), []string{"https://x"})
	_ = st.Set(sessionkeys.SearchInvoked.String(), true)

	if err := resetTurn(st); err != nil {
		t.Fatalf("resetTurn: %v", err)
	}
	if got := getFetchedURLs(st); len(got) != 0 {
		t.Fatalf("expected empty fetched URLs, got %v", got)
	}
	if getSearchInvoked(st) {
		t.Fatalf("expected search_invoked=false after reset")
	}
}

func TestAppendFetchedURL_Accumulates(t *testing.T) {
	st := newFakeState()
	_ = appendFetchedURL(st, "https://docs.example.com/a")
	_ = appendFetchedURL(st, "https://docs.example.com/b")
	got := getFetchedURLs(st)
	if len(got) != 2 || got[0] != "https://docs.example.com/a" || got[1] != "https://docs.example.com/b" {
		t.Fatalf("unexpected slice: %v", got)
	}
}

func TestGetFetchedURLs_AcceptsAnySlice(t *testing.T) {
	st := newFakeState()
	_ = st.Set(sessionkeys.FetchedURLs.String(), []any{"https://a", "https://b", 42})
	got := getFetchedURLs(st)
	if len(got) != 2 {
		t.Fatalf("expected 2 string entries, got %v", got)
	}
}

func TestSearchInvokedFlag(t *testing.T) {
	st := newFakeState()
	if getSearchInvoked(st) {
		t.Fatalf("expected false on empty state")
	}
	_ = setSearchInvoked(st)
	if !getSearchInvoked(st) {
		t.Fatalf("expected true after setSearchInvoked")
	}
}

func TestFetchCount_ResetIncrementAndTolerantReads(t *testing.T) {
	st := newFakeState()

	if got := getFetchCount(st); got != 0 {
		t.Errorf("empty state: got %d, want 0", got)
	}
	_ = appendFetchedURL(st, "https://x/a")
	_ = appendFetchedURL(st, "https://x/b")
	if got := getFetchCount(st); got != 2 {
		t.Errorf("after 2 fetches: got %d, want 2", got)
	}

	// Tolerant of JSON-roundtripped numerics.
	_ = st.Set(sessionkeys.FetchCount.String(), float64(7))
	if got := getFetchCount(st); got != 7 {
		t.Errorf("float64 read: got %d, want 7", got)
	}
	_ = st.Set(sessionkeys.FetchCount.String(), int64(9))
	if got := getFetchCount(st); got != 9 {
		t.Errorf("int64 read: got %d, want 9", got)
	}

	// resetTurn brings the counter back to zero.
	_ = resetTurn(st)
	if got := getFetchCount(st); got != 0 {
		t.Errorf("after reset: got %d, want 0", got)
	}
}

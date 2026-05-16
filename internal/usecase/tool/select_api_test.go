package tool

import (
	"errors"
	"iter"
	"testing"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/sessionkeys"
	"google.golang.org/adk/session"
)

// fakeState mirrors the helper used by guardrails tests so we can exercise the
// pure helpers without spinning up an ADK runtime.
type fakeState struct{ m map[string]any }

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

func newDemoRegistry(t *testing.T) *apiregistry.Registry {
	t.Helper()
	reg, err := apiregistry.New([]apiregistry.APIEntry{
		{ID: "demo", Name: "Demo API", DocBaseURL: "https://docs.example.com"},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return reg
}

func TestResolveSelectedEntry_ShouldReturnEntryForKnownID(t *testing.T) {
	reg := newDemoRegistry(t)
	entry, err := resolveSelectedEntry(reg, "demo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry.ID != "demo" {
		t.Errorf("entry.ID = %q, want %q", entry.ID, "demo")
	}
}

func TestResolveSelectedEntry_ShouldErrorOnUnknownID(t *testing.T) {
	reg := newDemoRegistry(t)
	_, err := resolveSelectedEntry(reg, "missing")
	if err == nil {
		t.Fatal("expected error for unknown id, got nil")
	}
}

func TestApplySelectedAPIToState_ShouldWriteBothKeys(t *testing.T) {
	st := newFakeState()
	entry := apiregistry.APIEntry{ID: "demo", Name: "Demo API"}
	if err := applySelectedAPIToState(st, entry); err != nil {
		t.Fatalf("apply: %v", err)
	}
	name, _ := st.Get(sessionkeys.CurrentAPI.String())
	id, _ := st.Get(sessionkeys.CurrentAPIID.String())
	if name != "Demo API" {
		t.Errorf("CurrentAPI = %v, want %q", name, "Demo API")
	}
	if id != "demo" {
		t.Errorf("CurrentAPIID = %v, want %q", id, "demo")
	}
}

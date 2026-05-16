package guardrails

import (
	"errors"
	"strings"
	"testing"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/sessionkeys"
)

func TestMarkSearchInvokedFor_ShouldFlipFlagOnlyForSearchAgent(t *testing.T) {
	t.Run("matches search agent name", func(t *testing.T) {
		st := newFakeState()
		if err := markSearchInvokedFor(st, SearchAPIsAgentName); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !getSearchInvoked(st) {
			t.Fatalf("expected SearchInvoked=true after marking")
		}
	})
	t.Run("ignores other tools", func(t *testing.T) {
		st := newFakeState()
		if err := markSearchInvokedFor(st, "list_apis"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if getSearchInvoked(st) {
			t.Fatalf("expected SearchInvoked=false for non-search tool")
		}
	})
}

func TestCheckMaxFetchesFor_ShouldEnforceBoundary(t *testing.T) {
	cases := []struct {
		name    string
		tool    string
		count   int
		wantErr bool
	}{
		{"non-fetch tool ignored even at cap", "select_api", MaxFetchesPerTurn, false},
		{"fetch_doc at zero", FetchDocToolName, 0, false},
		{"fetch_doc at one below cap", FetchDocToolName, MaxFetchesPerTurn - 1, false},
		{"fetch_doc at cap rejected", FetchDocToolName, MaxFetchesPerTurn, true},
		{"fetch_doc above cap rejected", FetchDocToolName, MaxFetchesPerTurn + 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newFakeState()
			_ = st.Set(sessionkeys.FetchCount.String(), c.count)
			err := checkMaxFetchesFor(st, c.tool)
			if c.wantErr && err == nil {
				t.Fatalf("expected error at count=%d, got nil", c.count)
			}
			if !c.wantErr && err != nil {
				t.Fatalf("expected no error at count=%d, got %v", c.count, err)
			}
		})
	}
}

func TestCheckMaxFetchesFor_ErrorMessageMentionsLimit(t *testing.T) {
	st := newFakeState()
	_ = st.Set(sessionkeys.FetchCount.String(), MaxFetchesPerTurn)
	err := checkMaxFetchesFor(st, FetchDocToolName)
	if err == nil {
		t.Fatalf("expected error at cap")
	}
	if !strings.Contains(err.Error(), "fetch_doc budget") {
		t.Errorf("error should mention the budget so the LLM understands: %v", err)
	}
}

func TestRecordFetchedURLFor_ShouldAppendOnSuccess(t *testing.T) {
	st := newFakeState()
	result := map[string]any{"url": "https://docs.example.com/auth"}
	if err := recordFetchedURLFor(st, FetchDocToolName, result, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := getFetchedURLs(st)
	if len(got) != 1 || got[0] != "https://docs.example.com/auth" {
		t.Fatalf("expected one URL appended, got %v", got)
	}
	if c := getFetchCount(st); c != 1 {
		t.Errorf("expected count=1 after append, got %d", c)
	}
}

func TestRecordFetchedURLFor_ShouldNoOpOnToolError(t *testing.T) {
	st := newFakeState()
	result := map[string]any{"url": "https://docs.example.com/auth"}
	if err := recordFetchedURLFor(st, FetchDocToolName, result, errors.New("boom")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(getFetchedURLs(st)) != 0 {
		t.Fatalf("failed tool calls must not be recorded")
	}
}

func TestRecordFetchedURLFor_ShouldNoOpForOtherTools(t *testing.T) {
	st := newFakeState()
	result := map[string]any{"url": "https://docs.example.com/auth"}
	if err := recordFetchedURLFor(st, "list_apis", result, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(getFetchedURLs(st)) != 0 {
		t.Fatalf("only fetch_doc results should be recorded")
	}
}

func TestRecordFetchedURLFor_ShouldNoOpOnMissingOrEmptyURL(t *testing.T) {
	cases := []struct {
		name   string
		result map[string]any
	}{
		{"missing url key", map[string]any{"title": "x"}},
		{"non-string url", map[string]any{"url": 42}},
		{"empty url", map[string]any{"url": ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newFakeState()
			if err := recordFetchedURLFor(st, FetchDocToolName, c.result, nil); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(getFetchedURLs(st)) != 0 {
				t.Fatalf("expected no append for %s, got %v", c.name, getFetchedURLs(st))
			}
		})
	}
}

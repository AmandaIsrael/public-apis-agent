package agent

import (
	"context"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/guardrails"
	"google.golang.org/adk/model"
)

// fakeLLM is the minimum implementation of model.LLM needed to exercise the
// agent wiring without making any real API call. GenerateContent yields an
// empty sequence — these smoke tests never invoke it.
type fakeLLM struct{}

func (fakeLLM) Name() string { return "fake-llm" }

func (fakeLLM) GenerateContent(_ context.Context, _ *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(_ func(*model.LLMResponse, error) bool) {}
}

var _ model.LLM = fakeLLM{}

func newSmokeRegistry(t *testing.T) *apiregistry.Registry {
	t.Helper()
	reg, err := apiregistry.New([]apiregistry.APIEntry{
		{ID: "demo", Name: "Demo API", DocBaseURL: "https://docs.example.com"},
	})
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	return reg
}

func TestRootAgentInstruction_MustReferenceSubAgentsByName(t *testing.T) {
	// Guards rule 7 of the root prompt: the orchestrator MUST call
	// search_apis_agent and then summary_agent within the same turn. A rename
	// of either sub-agent would silently break this contract without this
	// test catching it.
	for _, name := range []string{guardrails.SearchAPIsAgentName, "summary_agent"} {
		if !strings.Contains(rootAgentInstruction, name) {
			t.Errorf("rootAgentInstruction must reference %q so renames don't silently break orchestration", name)
		}
	}
}

func TestRootAgentInstruction_MustReferenceSearchBeforeSummary(t *testing.T) {
	// The contract enforced by rule 7 is ORDERED: search_apis_agent must run
	// before summary_agent. Without runtime tracing (which requires a stubbed
	// ADK runner and a scripted LLM) we can at least assert the prompt itself
	// mentions them in that order — accidentally swapping the wording would
	// otherwise let the model invent the summary without grounding snippets.
	first := strings.Index(rootAgentInstruction, guardrails.SearchAPIsAgentName)
	second := strings.Index(rootAgentInstruction, "summary_agent")
	if first < 0 || second < 0 {
		t.Fatalf("rootAgentInstruction missing one of the sub-agent names (search=%d, summary=%d)", first, second)
	}
	if first >= second {
		t.Errorf("rootAgentInstruction mentions summary_agent (pos=%d) before search_apis_agent (pos=%d); rule 7 requires search-then-summary", second, first)
	}
}

func TestSearchAPIsAgentInstruction_MustReferenceFetchDoc(t *testing.T) {
	if !strings.Contains(searchAPIsAgentInstruction, "fetch_doc") {
		t.Error("search agent instruction must reference fetch_doc by tool name")
	}
}

func TestLoadRootAgent_BuildsAndAdvertisesOrchestratorName(t *testing.T) {
	reg := newSmokeRegistry(t)
	root, err := LoadRootAgent(context.Background(), fakeLLM{}, reg, 5*time.Second)
	if err != nil {
		t.Fatalf("LoadRootAgent: %v", err)
	}
	if root == nil {
		t.Fatal("LoadRootAgent returned nil agent")
	}
	if root.Name() != "api_orchestrator" {
		t.Errorf("root.Name() = %q, want %q", root.Name(), "api_orchestrator")
	}
}

func TestLoadSearchAPIsAgent_BuildsAndAdvertisesSharedConstantName(t *testing.T) {
	reg := newSmokeRegistry(t)
	a, err := LoadSearchAPIsAgent(context.Background(), fakeLLM{}, reg, 5*time.Second)
	if err != nil {
		t.Fatalf("LoadSearchAPIsAgent: %v", err)
	}
	if a.Name() != guardrails.SearchAPIsAgentName {
		t.Errorf("search agent name = %q, want %q (must match guardrails constant)", a.Name(), guardrails.SearchAPIsAgentName)
	}
}

func TestLoadSummaryAgent_Builds(t *testing.T) {
	a, err := LoadSummaryAgent(context.Background(), fakeLLM{})
	if err != nil {
		t.Fatalf("LoadSummaryAgent: %v", err)
	}
	if a.Name() != "summary_agent" {
		t.Errorf("summary agent name = %q, want %q", a.Name(), "summary_agent")
	}
}

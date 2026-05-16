package tool

import (
	"strings"
	"testing"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
)

func TestBuildListResult_ShouldReturnEmptyFormatWhenRegistryEmpty(t *testing.T) {
	reg, err := apiregistry.New(nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got := buildListResult(reg)
	if len(got.APIs) != 0 {
		t.Errorf("expected 0 APIs, got %d", len(got.APIs))
	}
	if !strings.Contains(got.FormattedMessage, "Nenhuma API") {
		t.Errorf("expected empty-state message, got %q", got.FormattedMessage)
	}
}

func TestBuildListResult_ShouldProjectEntriesAndPreserveOrder(t *testing.T) {
	reg, err := apiregistry.New([]apiregistry.APIEntry{
		{ID: "second", Name: "Second", Description: "Does B.", DocBaseURL: "https://b.example.com", Topics: map[string]string{"auth": "u1"}},
		{ID: "first", Name: "First", Description: "Does A.", DocBaseURL: "https://a.example.com", Topics: map[string]string{"intro": "u2", "auth": "u3"}},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got := buildListResult(reg)
	if len(got.APIs) != 2 {
		t.Fatalf("expected 2 APIs, got %d", len(got.APIs))
	}
	if got.APIs[0].ID != "second" || got.APIs[1].ID != "first" {
		t.Errorf("insertion order broken: %v", got.APIs)
	}
	// Topics are returned sorted by TopicKeys.
	if got.APIs[1].Topics[0] != "auth" || got.APIs[1].Topics[1] != "intro" {
		t.Errorf("topics not sorted: %v", got.APIs[1].Topics)
	}
	if got.APIs[0].DocBaseURL != "https://b.example.com" || got.APIs[1].DocBaseURL != "https://a.example.com" {
		t.Errorf("doc_base_url not projected: %v", got.APIs)
	}
}

func TestRenderCatalogMessage_ShouldEmitPtBRBulletList(t *testing.T) {
	apis := []APISummary{
		{ID: "ca", Name: "Conta Azul", Description: "API pública. Detalhes extras aqui.", Topics: []string{"auth", "endpoints"}},
	}
	got := renderCatalogMessage(apis)
	for _, want := range []string{"Conta Azul", "`ca`", "API pública.", "auth, endpoints", "Qual delas você quer usar"} {
		if !strings.Contains(got, want) {
			t.Errorf("formatted message missing %q\n---\n%s", want, got)
		}
	}
	if strings.Contains(got, "Detalhes extras") {
		t.Errorf("firstSentence should have trimmed description, got: %q", got)
	}
}

func TestFirstSentence(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Hello world.", "Hello world."},
		{"Hello. There.", "Hello."},
		{"No terminator here", "No terminator here"},
		{"  leading and trailing.  ", "leading and trailing."},
		{"Quick? Slow.", "Quick?"},
		{"", ""},
		{"Use https://docs.example.com/auth. Then proceed.", "Use https://docs.example.com/auth."},
		{"Trailing period only no space.", "Trailing period only no space."},
		// Abbreviations: lowercase rune after the period suppresses the split.
		{"e.g. foo. bar.", "e.g. foo. bar."},
		{"Suporta i.e. múltiplos formatos.", "Suporta i.e. múltiplos formatos."},
		// Real sentence boundary marked by uppercase still splits.
		{"Algo. Outro algo.", "Algo."},
	}
	for _, c := range cases {
		if got := firstSentence(c.in); got != c.want {
			t.Errorf("firstSentence(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

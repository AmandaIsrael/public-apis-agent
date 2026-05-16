package guardrails

import (
	"reflect"
	"testing"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
)

func TestExtractURLs(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"none", "no urls here", nil},
		{"trailing period", "see https://docs.example.com/a.", []string{"https://docs.example.com/a"}},
		{"multiple", "first https://a.io and second http://b.io/x?y=1", []string{"https://a.io", "http://b.io/x?y=1"}},
		{"wrapped in parens", "(https://docs.example.com/auth)", []string{"https://docs.example.com/auth"}},
		{"parens inside path", "see https://docs.example.com/Foo_(bar) for details", []string{"https://docs.example.com/Foo_(bar)"}},
		{"wrapped url with parens in path", "(https://docs.example.com/Foo_(bar))", []string{"https://docs.example.com/Foo_(bar)"}},
		{"comma sep", "https://a.io,https://b.io", []string{"https://a.io", "https://b.io"}},
		{"brackets wrap", "[https://docs.example.com/auth]", []string{"https://docs.example.com/auth"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := extractURLs(c.in)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func newTestEntry(t *testing.T) apiregistry.APIEntry {
	t.Helper()
	reg, err := apiregistry.New([]apiregistry.APIEntry{{
		ID: "demo", Name: "Demo", DocBaseURL: "https://docs.example.com",
	}})
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	e, _ := reg.Get("demo")
	return e
}

func TestFindOffendingURL_AllInside(t *testing.T) {
	entry := newTestEntry(t)
	text := "veja https://docs.example.com/a e https://docs.example.com/auth."
	if u, found := findOffendingURL(text, entry); found {
		t.Fatalf("expected found=false, got offending=%q", u)
	}
}

func TestFindOffendingURL_OutsideBase(t *testing.T) {
	entry := newTestEntry(t)
	text := "veja https://docs.example.com/a e também https://malicious.io/page"
	u, found := findOffendingURL(text, entry)
	if !found {
		t.Fatalf("expected found=true")
	}
	if u != "https://malicious.io/page" {
		t.Fatalf("unexpected offending url: %q", u)
	}
}

func TestFindOffendingURL_NoURLs(t *testing.T) {
	entry := newTestEntry(t)
	if u, found := findOffendingURL("texto sem url", entry); found {
		t.Fatalf("expected found=false on empty url set, got %q", u)
	}
}

func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"trailing slash dropped", "https://docs.example.com/auth/", "https://docs.example.com/auth"},
		{"root slash kept", "https://docs.example.com/", "https://docs.example.com/"},
		{"host lowercased", "https://DOCS.Example.com/auth", "https://docs.example.com/auth"},
		{"scheme lowercased", "HTTPS://docs.example.com/auth", "https://docs.example.com/auth"},
		{"already canonical", "https://docs.example.com/auth", "https://docs.example.com/auth"},
		{"query preserved", "https://docs.example.com/auth?x=1", "https://docs.example.com/auth?x=1"},
		{"fragment preserved", "https://docs.example.com/auth#a", "https://docs.example.com/auth#a"},
		{"malformed returned as-is", "::::not-a-url", "::::not-a-url"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := normalizeURL(c.in); got != c.want {
				t.Errorf("normalizeURL(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestCitesAny_ShouldMatchAcrossTrailingSlashAndHostCase(t *testing.T) {
	fetched := []string{"https://docs.example.com/auth"}
	cases := []struct {
		name, text string
		want       bool
	}{
		{"exact", "veja https://docs.example.com/auth", true},
		{"with trailing slash", "veja https://docs.example.com/auth/", true},
		{"with uppercase host", "veja https://DOCS.example.com/auth", true},
		{"with trailing period", "veja https://docs.example.com/auth.", true},
		{"different path", "veja https://docs.example.com/billing", false},
		{"different host", "veja https://other.com/auth", false},
		{"no url", "sem nenhuma url", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := citesAny(c.text, fetched); got != c.want {
				t.Errorf("citesAny(%q) = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

func TestCitesAny_ShouldReturnFalseOnEmptyFetched(t *testing.T) {
	if citesAny("veja https://docs.example.com/auth", nil) {
		t.Error("citesAny with empty fetched should always return false")
	}
}

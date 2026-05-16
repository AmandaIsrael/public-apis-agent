package guardrails

import "testing"

func TestCitesAny_NoFetched(t *testing.T) {
	if citesAny("text https://a.io", nil) {
		t.Fatalf("expected false when fetched is empty")
	}
}

func TestCitesAny_Match(t *testing.T) {
	fetched := []string{"https://docs.example.com/auth", "https://docs.example.com/list"}
	text := "Veja em https://docs.example.com/auth para detalhes."
	if !citesAny(text, fetched) {
		t.Fatalf("expected true when text cites a fetched url")
	}
}

func TestCitesAny_NoMatch(t *testing.T) {
	fetched := []string{"https://docs.example.com/auth"}
	text := "A doc está em https://docs.example.com/other."
	if citesAny(text, fetched) {
		t.Fatalf("expected false when no fetched url is cited")
	}
}

func TestCitesAny_NoURLsInText(t *testing.T) {
	if citesAny("texto sem url", []string{"https://docs.example.com/auth"}) {
		t.Fatalf("expected false when text has no urls")
	}
}

package apiregistry

import "testing"

func TestNew_ShouldRejectEmptyIDAndDuplicateID(t *testing.T) {
	if _, err := New([]APIEntry{{ID: ""}}); err == nil {
		t.Fatal("expected error for empty id, got nil")
	}
	if _, err := New([]APIEntry{{ID: "a"}, {ID: "a"}}); err == nil {
		t.Fatal("expected error for duplicate id, got nil")
	}
}

func TestRegistry_GetAndListShouldPreserveInsertionOrder(t *testing.T) {
	reg, err := New([]APIEntry{{ID: "b"}, {ID: "a"}, {ID: "c"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := reg.Get("a"); !ok {
		t.Fatal("expected Get(a) to find entry")
	}
	if _, ok := reg.Get("missing"); ok {
		t.Fatal("expected Get(missing) to return false")
	}
	got := reg.List()
	want := []string{"b", "a", "c"}
	if len(got) != len(want) {
		t.Fatalf("len mismatch: got %d want %d", len(got), len(want))
	}
	for i, e := range got {
		if e.ID != want[i] {
			t.Errorf("List()[%d].ID = %q, want %q", i, e.ID, want[i])
		}
	}
}

func TestTopicKeys_ShouldReturnSortedKeys(t *testing.T) {
	entry := APIEntry{Topics: map[string]string{"endpoints": "x", "auth": "y", "intro": "z"}}
	got := TopicKeys(entry)
	want := []string{"auth", "endpoints", "intro"}
	if len(got) != len(want) {
		t.Fatalf("len mismatch: got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("TopicKeys[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestURLAllowed_ShouldAcceptURLsInsideTheBase(t *testing.T) {
	cases := []struct {
		name, base, target string
	}{
		{"exact match", "https://docs.example.com", "https://docs.example.com"},
		{"path under root", "https://docs.example.com", "https://docs.example.com/auth"},
		{"deeper path", "https://docs.example.com", "https://docs.example.com/a/b/c"},
		{"with query", "https://docs.example.com", "https://docs.example.com/auth?x=1"},
		{"with fragment", "https://docs.example.com", "https://docs.example.com/auth#step1"},
		{"trailing slash on base", "https://docs.example.com/", "https://docs.example.com/auth"},
		{"path-prefixed base allows exact path", "https://docs.example.com/v2", "https://docs.example.com/v2"},
		{"path-prefixed base allows children", "https://docs.example.com/v2", "https://docs.example.com/v2/auth"},
		{"host case-insensitive", "https://DOCS.example.com", "https://docs.example.com/auth"},
		{"scheme case-insensitive", "HTTPS://docs.example.com", "https://docs.example.com/auth"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !URLAllowed(APIEntry{DocBaseURL: tc.base}, tc.target) {
				t.Errorf("URLAllowed(%q, %q) = false, want true", tc.base, tc.target)
			}
		})
	}
}

func TestURLAllowed_ShouldRejectURLsOutsideTheBase(t *testing.T) {
	cases := []struct {
		name, base, target string
	}{
		{"subdomain attack", "https://docs.example.com", "https://docs.example.com.evil.com/x"},
		{"sibling host", "https://docs.example.com", "https://evil.com/docs.example.com/x"},
		{"different host", "https://docs.example.com", "https://other.example.com/auth"},
		{"different scheme", "https://docs.example.com", "http://docs.example.com/auth"},
		{"path-prefix collision /v2 vs /v2evil", "https://docs.example.com/v2", "https://docs.example.com/v2evil"},
		{"path-prefix collision /v2 vs /v21", "https://docs.example.com/v2", "https://docs.example.com/v21/auth"},
		{"path-prefix collision /api/v2 vs /api/v23", "https://docs.example.com/api/v2", "https://docs.example.com/api/v23"},
		{"userinfo in target", "https://docs.example.com", "https://attacker@docs.example.com/x"},
		{"userinfo in base", "https://attacker@docs.example.com", "https://docs.example.com/x"},
		{"different port", "https://docs.example.com", "https://docs.example.com:8443/auth"},
		{"empty target", "https://docs.example.com", ""},
		{"target without scheme", "https://docs.example.com", "//docs.example.com/auth"},
		{"target without host", "https://docs.example.com", "/auth"},
		{"base without scheme", "docs.example.com", "https://docs.example.com/auth"},
		{"garbage target", "https://docs.example.com", "::::not-a-url"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if URLAllowed(APIEntry{DocBaseURL: tc.base}, tc.target) {
				t.Errorf("URLAllowed(%q, %q) = true, want false", tc.base, tc.target)
			}
		})
	}
}

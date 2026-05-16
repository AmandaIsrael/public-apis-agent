// Package apiregistry holds the static catalog of public APIs the agent
// knows how to talk about. The catalog is loaded from a JSON file at startup
// and used by the list_apis / select_api / fetch_doc tools.
package apiregistry

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
)

// APIEntry describes a single public API that the agent can answer about.
type APIEntry struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	DocBaseURL  string            `json:"doc_base_url"`
	Topics      map[string]string `json:"topics"`
}

// Registry is an in-memory catalog of APIEntry, indexed by ID.
type Registry struct {
	entries map[string]APIEntry
	order   []string
}

// Load reads the JSON catalog at path and returns a Registry.
func Load(path string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read registry %s: %w", path, err)
	}
	var list []APIEntry
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("parse registry %s: %w", path, err)
	}
	return New(list)
}

// New builds a Registry from an in-memory slice. Useful for tests.
func New(list []APIEntry) (*Registry, error) {
	r := &Registry{entries: make(map[string]APIEntry, len(list)), order: make([]string, 0, len(list))}
	for _, e := range list {
		if e.ID == "" {
			return nil, fmt.Errorf("registry entry without id: %+v", e)
		}
		if _, dup := r.entries[e.ID]; dup {
			return nil, fmt.Errorf("registry has duplicate id %q", e.ID)
		}
		r.entries[e.ID] = e
		r.order = append(r.order, e.ID)
	}
	return r, nil
}

// Get returns the entry for a given ID. Returns false if absent.
func (r *Registry) Get(id string) (APIEntry, bool) {
	e, ok := r.entries[id]
	return e, ok
}

// List returns all entries in insertion order.
func (r *Registry) List() []APIEntry {
	out := make([]APIEntry, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.entries[id])
	}
	return out
}

// TopicKeys returns the sorted topic keys of a given API entry.
func TopicKeys(e APIEntry) []string {
	keys := make([]string, 0, len(e.Topics))
	for k := range e.Topics {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// URLAllowed reports whether rawURL points to the same scheme+host as the
// entry's doc_base_url AND its path is either equal to the base path or starts
// with base path + "/". Userinfo is rejected on either side. The comparison
// uses net/url parsing — no string-prefix tricks — so attacks like
// "https://docs.example.com.evil.com/x" or "https://docs.example.com/v2evil"
// against a "/v2" base are rejected.
func URLAllowed(e APIEntry, rawURL string) bool {
	base, err := url.Parse(strings.TrimSpace(e.DocBaseURL))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return false
	}
	target, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || target.Scheme == "" || target.Host == "" {
		return false
	}
	if base.User != nil || target.User != nil {
		return false
	}
	if !strings.EqualFold(base.Scheme, target.Scheme) {
		return false
	}
	if !strings.EqualFold(base.Host, target.Host) {
		return false
	}
	basePath := strings.TrimRight(base.Path, "/")
	if basePath == "" {
		return true
	}
	if target.Path == basePath {
		return true
	}
	return strings.HasPrefix(target.Path, basePath+"/")
}

package tool

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
)

func TestResolveURL_ShouldUseURLArgWhenInsideBase(t *testing.T) {
	entry := apiregistry.APIEntry{
		ID:         "demo",
		DocBaseURL: "https://docs.example.com",
		Topics:     map[string]string{"auth": "https://docs.example.com/auth"},
	}
	got, err := resolveURL(entry, FetchDocArgs{URL: "https://docs.example.com/oauth"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "https://docs.example.com/oauth" {
		t.Errorf("got %q, want url arg passthrough", got)
	}
}

func TestResolveURL_ShouldRejectURLArgOutsideBase(t *testing.T) {
	entry := apiregistry.APIEntry{DocBaseURL: "https://docs.example.com"}
	_, err := resolveURL(entry, FetchDocArgs{URL: "https://docs.example.com.evil.com/x"})
	if err == nil {
		t.Fatal("expected error for url outside base, got nil")
	}
}

func TestResolveURL_ShouldUseTopicWhenURLAbsent(t *testing.T) {
	entry := apiregistry.APIEntry{
		DocBaseURL: "https://docs.example.com",
		Topics:     map[string]string{"auth": "https://docs.example.com/auth"},
	}
	got, err := resolveURL(entry, FetchDocArgs{Topic: "auth"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "https://docs.example.com/auth" {
		t.Errorf("got %q, want topic resolution", got)
	}
}

func TestResolveURL_ShouldErrorOnUnknownTopic(t *testing.T) {
	entry := apiregistry.APIEntry{
		DocBaseURL: "https://docs.example.com",
		Topics:     map[string]string{"auth": "https://docs.example.com/auth"},
	}
	_, err := resolveURL(entry, FetchDocArgs{Topic: "missing"})
	if err == nil {
		t.Fatal("expected error for unknown topic, got nil")
	}
}

func TestResolveURL_ShouldErrorWhenNeitherProvided(t *testing.T) {
	entry := apiregistry.APIEntry{DocBaseURL: "https://docs.example.com"}
	_, err := resolveURL(entry, FetchDocArgs{})
	if err == nil {
		t.Fatal("expected error when both args missing, got nil")
	}
}

func TestFetchBody_ShouldRejectRedirectToDisallowedHost(t *testing.T) {
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("attacker host should never be reached, but got %s", r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()

	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/leak", http.StatusFound)
	}))
	defer good.Close()

	entry := apiregistry.APIEntry{DocBaseURL: good.URL}
	client := NewDefaultFetchClient(0)
	ctx := withEntry(context.Background(), entry)

	_, _, err := fetchBody(ctx, client, good.URL+"/start")
	if err == nil {
		t.Fatal("expected redirect rejection, got nil")
	}
	if !strings.Contains(err.Error(), "outside") {
		t.Errorf("expected error to mention allowlist violation, got: %v", err)
	}
}

func TestFetchBody_ShouldFollowSameHostRedirectAndReturnFinalURL(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/destination/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/destination/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>Hello</body></html>"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	entry := apiregistry.APIEntry{DocBaseURL: srv.URL}
	client := NewDefaultFetchClient(0)
	ctx := withEntry(context.Background(), entry)

	finalURL, body, err := fetchBody(ctx, client, srv.URL+"/start")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if finalURL != srv.URL+"/destination/" {
		t.Errorf("finalURL = %q, want post-redirect URL %q", finalURL, srv.URL+"/destination/")
	}
	if !strings.Contains(string(body), "Hello") {
		t.Errorf("body missing destination content: %q", body)
	}
}

func TestFetchBody_ShouldRejectWhenContextHasNoEntry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer srv.Close()

	client := NewDefaultFetchClient(0)
	_, _, err := fetchBody(context.Background(), client, srv.URL+"/start")
	if err == nil {
		t.Fatal("expected redirect rejection (no entry in context), got nil")
	}
}

func TestExtractTextFromHTML_ShouldPreferMainAndStripScriptStyle(t *testing.T) {
	html := []byte(`<html><head><title>Doc Title</title><script>alert(1)</script><style>body{}</style></head>` +
		`<body><nav>Nav</nav><main>  Hello   world  </main><footer>Foot</footer></body></html>`)
	title, content := extractTextFromHTML(html)
	if title != "Doc Title" {
		t.Errorf("title = %q, want %q", title, "Doc Title")
	}
	if content != "Hello world" {
		t.Errorf("content = %q, want %q (main-only, whitespace collapsed)", content, "Hello world")
	}
}

func TestExtractTextFromHTML_ShouldFallbackToWholeDocWhenNoMain(t *testing.T) {
	html := []byte(`<html><head><title>X</title></head><body><p>Hi <script>x</script>there</p></body></html>`)
	_, content := extractTextFromHTML(html)
	if !strings.Contains(content, "Hi there") {
		t.Errorf("content = %q, want it to contain 'Hi there'", content)
	}
	if strings.Contains(content, "x") && !strings.Contains(content, "there") {
		t.Errorf("script content leaked into output: %q", content)
	}
}

func TestExtractTextFromHTML_ShouldDecodeNamedEntities(t *testing.T) {
	// pt-BR docs heavily use named entities (&eacute;, &atilde;, ...). The
	// html parser is expected to decode these into the canonical UTF-8 rune
	// at TextNode time — if it ever stopped doing so we'd want to know.
	html := []byte(`<html><body><main>caf&eacute; com p&atilde;o</main></body></html>`)
	_, content := extractTextFromHTML(html)
	if !strings.Contains(content, "café") || !strings.Contains(content, "pão") {
		t.Errorf("entities not decoded: content=%q", content)
	}
}

func TestFetchBody_ShouldTranscodeISO88591ToUTF8(t *testing.T) {
	// Legacy Brazilian doc pages are sometimes served as ISO-8859-1. The
	// fetch_doc pipeline transcodes via Content-Type so html.Parse never
	// sees mojibake.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		// "café" in ISO-8859-1: c, a, f, 0xE9
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte{'<', 'h', 't', 'm', 'l', '>', '<', 'b', 'o', 'd', 'y', '>', '<', 'm', 'a', 'i', 'n', '>', 'c', 'a', 'f', 0xE9, '<', '/', 'm', 'a', 'i', 'n', '>', '<', '/', 'b', 'o', 'd', 'y', '>', '<', '/', 'h', 't', 'm', 'l', '>'})
	}))
	defer srv.Close()

	entry := apiregistry.APIEntry{DocBaseURL: srv.URL}
	client := NewDefaultFetchClient(0)
	ctx := withEntry(context.Background(), entry)

	_, body, err := fetchBody(ctx, client, srv.URL+"/x")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, content := extractTextFromHTML(body)
	if !strings.Contains(content, "café") {
		t.Errorf("ISO-8859-1 body not transcoded to UTF-8: %q", content)
	}
}

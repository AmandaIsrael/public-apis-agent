package tool

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/sessionkeys"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
)

const (
	defaultFetchTimeout = 15 * time.Second
	maxContentChars     = 16000
)

type entryContextKey struct{}

// withEntry stashes the resolved APIEntry in ctx so the HTTP client's
// CheckRedirect callback can re-validate every hop against the same allowlist.
func withEntry(ctx context.Context, entry apiregistry.APIEntry) context.Context {
	return context.WithValue(ctx, entryContextKey{}, entry)
}

// entryFromContext retrieves the APIEntry stashed by withEntry. Returns
// (zero, false) when absent.
func entryFromContext(ctx context.Context) (apiregistry.APIEntry, bool) {
	e, ok := ctx.Value(entryContextKey{}).(apiregistry.APIEntry)
	return e, ok
}

type FetchDocArgs struct {
	Topic string `json:"topic,omitempty" jsonschema:"Topic key from the current API registry (e.g. 'auth', 'endpoints', 'introduction'). Use this when the question fits a known topic."`
	URL   string `json:"url,omitempty"   jsonschema:"Absolute URL inside the doc_base_url of the currently selected API. Use this to drill down into a specific page surfaced by a previous fetch_doc call."`
}

type FetchDocResult struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}

// NewFetchDocTool builds the fetch_doc tool. The tool resolves the URL via:
//  1. args.URL if provided (validated against the doc_base_url of the
//     currently selected API);
//  2. otherwise args.Topic, looked up in the registry entry's Topics map.
//
// httpClient may be nil — a default client with a 15s timeout and an
// allowlist-checked redirect policy is used.
func NewFetchDocTool(reg *apiregistry.Registry, httpClient *http.Client) (tool.Tool, error) {
	if httpClient == nil {
		httpClient = NewDefaultFetchClient(0)
	}
	handler := func(tctx tool.Context, args FetchDocArgs) (FetchDocResult, error) {
		entry, err := currentEntry(tctx, reg)
		if err != nil {
			return FetchDocResult{}, err
		}
		target, err := resolveURL(entry, args)
		if err != nil {
			return FetchDocResult{}, err
		}
		ctx := withEntry(tctx, entry)
		finalURL, body, err := fetchBody(ctx, httpClient, target)
		if err != nil {
			return FetchDocResult{}, err
		}
		title, content := extractTextFromHTML(body)
		truncated := false
		if len(content) > maxContentChars {
			content = content[:maxContentChars]
			truncated = true
		}
		return FetchDocResult{URL: finalURL, Title: title, Content: content, Truncated: truncated}, nil
	}
	return functiontool.New(functiontool.Config{
		Name:        "fetch_doc",
		Description: "Fetches a documentation page of the currently selected API and returns its visible text. Use 'topic' for known sections (auth, endpoints, ...) or 'url' for a specific page inside the API's doc_base_url.",
	}, handler)
}

// NewDefaultFetchClient builds the default HTTP client used by fetch_doc: a
// per-request timeout plus a CheckRedirect that validates every redirect hop
// against the URL allowlist of the API stashed in the request's context.
// Without this guard, a 30x from an allowed page could leak headers (and the
// rendered snippet) to an arbitrary host. A timeout <= 0 falls back to
// defaultFetchTimeout.
func NewDefaultFetchClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = defaultFetchTimeout
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			entry, ok := entryFromContext(req.Context())
			if !ok {
				return errors.New("redirect rejected: no API entry in request context")
			}
			if !apiregistry.URLAllowed(entry, req.URL.String()) {
				return fmt.Errorf("redirect to %q is outside %q", req.URL.String(), entry.DocBaseURL)
			}
			return nil
		},
	}
}

// currentEntry reads the selected API entry from the tool context's session
// state. Returns a descriptive error if no API is selected or the stored id is
// unknown to the registry.
func currentEntry(tctx tool.Context, reg *apiregistry.Registry) (apiregistry.APIEntry, error) {
	idAny, err := tctx.State().Get(sessionkeys.CurrentAPIID.String())
	if err != nil || idAny == nil {
		return apiregistry.APIEntry{}, errors.New("nenhuma API selecionada: peça ao usuário para escolher uma e chame select_api primeiro")
	}
	id, _ := idAny.(string)
	entry, ok := reg.Get(id)
	if !ok {
		return apiregistry.APIEntry{}, fmt.Errorf("API com id %q não está cadastrada", id)
	}
	return entry, nil
}

// fetchBody performs the HTTP GET against target and returns the post-redirect
// URL alongside the (length-capped) response body. The caller is responsible
// for decoding the bytes. ctx MUST carry the current APIEntry via withEntry so
// the client's CheckRedirect can validate each hop.
func fetchBody(ctx context.Context, httpClient *http.Client, target string) (string, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "public-apis-agent/0.1 (+https://github.com/AmandaIsrael/public-apis-agent)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("fetch %s: %w", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", nil, fmt.Errorf("fetch %s: status %d", target, resp.StatusCode)
	}
	// Transcode to UTF-8 based on Content-Type / <meta charset> / BOM so
	// non-UTF-8 doc pages (common on legacy Brazilian sites served as
	// ISO-8859-1 or windows-1252) don't reach html.Parse as mojibake.
	limited := io.LimitReader(resp.Body, 4<<20)
	reader, err := charset.NewReader(limited, resp.Header.Get("Content-Type"))
	if err != nil {
		reader = limited
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		return "", nil, fmt.Errorf("read body: %w", err)
	}
	finalURL := target
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return finalURL, body, nil
}

func resolveURL(entry apiregistry.APIEntry, args FetchDocArgs) (string, error) {
	if args.URL != "" {
		if !apiregistry.URLAllowed(entry, args.URL) {
			return "", fmt.Errorf("url %q is outside %q", args.URL, entry.DocBaseURL)
		}
		return args.URL, nil
	}
	if args.Topic == "" {
		return "", errors.New("provide either 'topic' or 'url'")
	}
	url, ok := entry.Topics[args.Topic]
	if !ok {
		return "", fmt.Errorf("unknown topic %q for api %q; available: %v", args.Topic, entry.ID, apiregistry.TopicKeys(entry))
	}
	return url, nil
}

// extractTextFromHTML returns (title, visible-text). It strips <script> and
// <style>, collapses whitespace, and prefers <main>/<article> when present.
func extractTextFromHTML(body []byte) (string, string) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", ""
	}
	var title string
	var main *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				if n.FirstChild != nil {
					title = strings.TrimSpace(n.FirstChild.Data)
				}
			case "main", "article":
				if main == nil {
					main = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	root := main
	if root == nil {
		root = doc
	}

	var b strings.Builder
	var emit func(*html.Node)
	emit = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "noscript") {
			return
		}
		if n.Type == html.TextNode {
			t := strings.TrimSpace(n.Data)
			if t != "" {
				b.WriteString(t)
				b.WriteByte(' ')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			emit(c)
		}
	}
	emit(root)
	return title, strings.Join(strings.Fields(b.String()), " ")
}

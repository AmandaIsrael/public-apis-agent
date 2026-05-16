package guardrails

import (
	"strings"

	"google.golang.org/genai"
)

// hasFunctionCall reports whether any part of the content is a function call,
// indicating the response is mid-orchestration rather than a final user reply.
// Shared by every AfterModelCallback that needs to skip intermediate steps.
func hasFunctionCall(c *genai.Content) bool {
	if c == nil {
		return false
	}
	for _, p := range c.Parts {
		if p != nil && p.FunctionCall != nil {
			return true
		}
	}
	return false
}

// concatTextParts concatenates the Text fields of all parts, separated by
// newlines. Non-text parts are ignored. AfterModelCallback runs on completed
// responses only — ADK forwards streaming partials via plugin OnEvent hooks,
// not AfterModelCallback — so we don't need to merge across multiple calls.
func concatTextParts(c *genai.Content) string {
	if c == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range c.Parts {
		if p == nil || p.Text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(p.Text)
	}
	return b.String()
}

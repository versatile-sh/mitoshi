package envelope

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

const (
	// DefaultCap is the data size, in bytes, used when Options.Cap is not positive.
	DefaultCap = 32 << 10
	// TruncationMark ends the data of a result that was cut at the cap.
	TruncationMark = "\n[truncated]"
)

// Options sets how a payload is wrapped; Cap bounds the data bytes and a nil Redactor still applies the built-in patterns.
type Options struct {
	Cap      int
	Redactor *redact.Redactor
}

// ToolResult is the tool_result a model sees: Content is a JSON document and Truncated reports a cut.
type ToolResult struct {
	CallID    string
	Content   string
	IsError   bool
	Truncated bool
}

type document struct {
	Untrusted bool   `json:"untrusted"`
	Notice    string `json:"notice"`
	Truncated bool   `json:"truncated"`
	Bytes     int    `json:"bytes"`
	Data      string `json:"data"`
}

// Wrap puts CI-derived text into a tool_result as one JSON string under a fixed envelope, so no byte of it can open or close a section.
func Wrap(callID, payload string, isError bool, opt Options) ToolResult {
	limit := opt.Cap
	if limit <= 0 {
		limit = DefaultCap
	}
	text := strings.ToValidUTF8(opt.Redactor.Redact(payload), "�")
	total := len(text)
	truncated := total > limit
	if truncated {
		text = cutRunes(text, limit-len(TruncationMark)) + TruncationMark
	}
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(document{Untrusted: true, Notice: mcp.UntrustedNotice, Truncated: truncated, Bytes: total, Data: text})
	return ToolResult{CallID: callID, Content: strings.TrimSuffix(buf.String(), "\n"), IsError: isError, Truncated: truncated}
}

func cutRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

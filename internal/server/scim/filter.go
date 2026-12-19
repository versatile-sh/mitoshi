package scim

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

var errFilter = errors.New("unsupported filter")

const maxFilterClauses = 4

var userFilterFields = map[string]string{
	"id": state.DirFieldID, "username": state.DirFieldUserName, "externalid": state.DirFieldExternalID,
	"displayname": state.DirFieldDisplay, "emails.value": state.DirFieldEmail,
}

var groupFilterFields = map[string]string{
	"id": state.DirFieldID, "externalid": state.DirFieldExternalID, "displayname": state.DirFieldDisplay,
}

func parseFilter(expr string, fields map[string]string) ([]state.DirFilter, error) {
	rest := strings.TrimSpace(expr)
	if rest == "" {
		return nil, nil
	}
	var out []state.DirFilter
	for {
		attr, after, ok := strings.Cut(rest, " ")
		if !ok {
			return nil, errFilter
		}
		field, known := fields[strings.ToLower(attr)]
		op, after, ok := strings.Cut(strings.TrimLeft(after, " "), " ")
		if !known || !ok || !strings.EqualFold(op, "eq") {
			return nil, errFilter
		}
		after = strings.TrimLeft(after, " ")
		end, ok := quotedEnd(after)
		if !ok {
			return nil, errFilter
		}
		var val string
		if err := json.Unmarshal([]byte(after[:end]), &val); err != nil || val == "" {
			return nil, errFilter
		}
		out = append(out, state.DirFilter{Field: field, Value: val})
		rest = strings.TrimSpace(after[end:])
		if rest == "" {
			return out, nil
		}
		if len(rest) < 4 || !strings.EqualFold(rest[:4], "and ") || len(out) >= maxFilterClauses {
			return nil, errFilter
		}
		rest = strings.TrimLeft(rest[4:], " ")
	}
}

func quotedEnd(s string) (int, bool) {
	if !strings.HasPrefix(s, `"`) {
		return 0, false
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1, true
		}
	}
	return 0, false
}

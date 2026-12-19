package scim

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

var errBadValue = errors.New("invalid value")

type scimError struct {
	status int
	typ    string
	detail string
}

func (e *scimError) Error() string { return e.detail }

func badPatch(typ, detail string) error { return &scimError{status: 400, typ: typ, detail: detail} }

type patchOp struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
}

type patchReq struct {
	Schemas    []string  `json:"schemas"`
	Operations []patchOp `json:"Operations"`
}

type attrPath struct {
	attr    string
	sub     string
	fAttr   string
	fVal    string
	filter  bool
	ignored bool
}

func parsePath(p string) (attrPath, error) {
	p = strings.TrimSpace(p)
	var out attrPath
	if strings.HasPrefix(strings.ToLower(p), "urn:") {
		rest, ok := cutPrefixFold(p, SchemaUser+":")
		if !ok {
			return attrPath{ignored: true}, nil
		}
		p = rest
	}
	head, tail := p, ""
	if i := strings.IndexByte(p, '['); i >= 0 {
		end := closingBracket(p[i:])
		if end < 0 {
			return out, badPatch("invalidPath", "unbalanced bracket in path")
		}
		head, tail = p[:i], p[i+1:i+end]
		rest := p[i+end+1:]
		if rest != "" {
			sub, ok := strings.CutPrefix(rest, ".")
			if !ok {
				return out, badPatch("invalidPath", "unexpected text after filter")
			}
			out.sub = strings.ToLower(sub)
		}
		attr, val, ok := strings.Cut(strings.TrimSpace(tail), " ")
		op, quoted, ok2 := strings.Cut(strings.TrimLeft(val, " "), " ")
		if !ok || !ok2 || !strings.EqualFold(op, "eq") {
			return out, badPatch("invalidFilter", "path filters support eq only")
		}
		var s string
		quoted = strings.TrimSpace(quoted)
		if err := json.Unmarshal([]byte(quoted), &s); err != nil {
			return out, badPatch("invalidFilter", "path filter value must be a quoted string")
		}
		out.fAttr, out.fVal, out.filter = strings.ToLower(attr), s, true
	} else if a, sub, ok := strings.Cut(p, "."); ok {
		head, out.sub = a, strings.ToLower(sub)
	}
	out.attr = strings.ToLower(strings.TrimSpace(head))
	return out, nil
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return s, false
}

func closingBracket(s string) int {
	inQuote := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && inQuote:
			i++
		case s[i] == '"':
			inQuote = !inQuote
		case s[i] == ']' && !inQuote:
			return i
		}
	}
	return -1
}

func (p attrPath) matches(e state.DirEmail) bool {
	switch p.fAttr {
	case "type":
		return strings.EqualFold(e.Type, p.fVal)
	case "value":
		return strings.EqualFold(e.Value, p.fVal)
	}
	return false
}

func normalizeOp(op string) (string, error) {
	switch o := strings.ToLower(strings.TrimSpace(op)); o {
	case "add", "replace", "remove":
		return o, nil
	}
	return "", badPatch("invalidSyntax", "op must be add, replace or remove")
}

func present(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && string(t) != "null"
}

func decodeString(raw json.RawMessage) (string, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", errBadValue
	}
	return strings.TrimSpace(s), nil
}

func decodeBool(raw json.RawMessage) (bool, error) {
	var b flexBool
	if err := json.Unmarshal(raw, &b); err != nil || !b.set {
		return false, errBadValue
	}
	return b.val, nil
}

func decodeList[T any](raw json.RawMessage) ([]T, error) {
	t := bytes.TrimSpace(raw)
	if len(t) > 0 && t[0] == '{' {
		var one T
		if err := json.Unmarshal(t, &one); err != nil {
			return nil, errBadValue
		}
		return []T{one}, nil
	}
	var many []T
	if err := json.Unmarshal(t, &many); err != nil {
		return nil, errBadValue
	}
	return many, nil
}

func valueErr(err error) error {
	if errors.Is(err, errBadValue) {
		return badPatch("invalidValue", "the value does not match the attribute")
	}
	return err
}

func expandOp(op patchOp, apply func(op string, p attrPath, raw json.RawMessage) error) error {
	name, err := normalizeOp(op.Op)
	if err != nil {
		return err
	}
	if strings.TrimSpace(op.Path) != "" {
		p, err := parsePath(op.Path)
		if err != nil {
			return err
		}
		if p.ignored {
			return nil
		}
		return valueErr(apply(name, p, op.Value))
	}
	if name == "remove" {
		return badPatch("noTarget", "remove needs a path")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(op.Value, &obj); err != nil {
		return badPatch("invalidValue", "an operation without a path needs an object value")
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p, err := parsePath(k)
		if err != nil {
			return err
		}
		if p.ignored {
			continue
		}
		if err := valueErr(apply(name, p, obj[k])); err != nil {
			return err
		}
	}
	return nil
}

func applyOps(ops []patchOp, apply func(op string, p attrPath, raw json.RawMessage) error) error {
	if len(ops) == 0 || len(ops) > maxPatchOps {
		return badPatch("invalidSyntax", "Operations must hold between 1 and 1000 operations")
	}
	for _, op := range ops {
		if err := expandOp(op, apply); err != nil {
			return err
		}
	}
	return nil
}

func applyUserOps(u *state.DirUser, ops []patchOp) error {
	return applyOps(ops, func(op string, p attrPath, raw json.RawMessage) error { return patchUser(u, op, p, raw) })
}

func patchUser(u *state.DirUser, op string, p attrPath, raw json.RawMessage) error {
	switch p.attr {
	case "active":
		if op == "remove" || !present(raw) {
			return errBadValue
		}
		v, err := decodeBool(raw)
		u.Active = v
		return err
	case "username":
		if op == "remove" || !present(raw) {
			return badPatch("mutability", "userName is required")
		}
		v, err := decodeString(raw)
		u.UserName = v
		return err
	case "displayname":
		return setString(&u.DisplayName, op, raw)
	case "externalid":
		return setString(&u.ExternalID, op, raw)
	case "name":
		return patchName(u, op, p, raw)
	case "emails":
		return patchEmails(u, op, p, raw)
	}
	return nil
}

func setString(dst *string, op string, raw json.RawMessage) error {
	if op == "remove" || !present(raw) {
		*dst = ""
		return nil
	}
	v, err := decodeString(raw)
	*dst = v
	return err
}

func patchName(u *state.DirUser, op string, p attrPath, raw json.RawMessage) error {
	switch p.sub {
	case "givenname":
		return setString(&u.GivenName, op, raw)
	case "familyname":
		return setString(&u.FamilyName, op, raw)
	case "":
		if op == "remove" || !present(raw) {
			u.GivenName, u.FamilyName = "", ""
			return nil
		}
		var n nameDoc
		if err := json.Unmarshal(raw, &n); err != nil {
			return errBadValue
		}
		u.GivenName, u.FamilyName = strings.TrimSpace(n.GivenName), strings.TrimSpace(n.FamilyName)
	}
	return nil
}

func patchEmails(u *state.DirUser, op string, p attrPath, raw json.RawMessage) error {
	if p.filter {
		return patchEmailsWhere(u, op, p, raw)
	}
	switch {
	case op == "remove" && !present(raw):
		u.Emails = nil
		return nil
	case p.sub == "value":
		return patchFirstEmail(u, op, raw)
	case p.sub != "":
		return nil
	}
	docs, err := decodeList[emailDoc](raw)
	if err != nil {
		return err
	}
	list := emailsToState(docs)
	switch op {
	case "replace":
		u.Emails = list
	case "add":
		for _, e := range list {
			upsertEmail(u, e)
		}
	case "remove":
		for _, e := range list {
			u.Emails = slices.DeleteFunc(u.Emails, func(x state.DirEmail) bool { return strings.EqualFold(x.Value, e.Value) })
		}
	}
	return capEmails(u)
}

func upsertEmail(u *state.DirUser, e state.DirEmail) {
	for i, x := range u.Emails {
		if strings.EqualFold(x.Value, e.Value) {
			u.Emails[i] = e
			return
		}
	}
	u.Emails = append(u.Emails, e)
}

func capEmails(u *state.DirUser) error {
	if len(u.Emails) > maxEmails {
		return badPatch("invalidValue", "too many emails")
	}
	return nil
}

func patchFirstEmail(u *state.DirUser, op string, raw json.RawMessage) error {
	if op == "remove" || !present(raw) {
		u.Emails = nil
		return nil
	}
	v, err := decodeString(raw)
	if err != nil || v == "" {
		return errBadValue
	}
	if op == "add" || len(u.Emails) == 0 {
		u.Emails = append(slices.Clone(u.Emails), state.DirEmail{Value: v, Type: "work", Primary: len(u.Emails) == 0})
	} else {
		u.Emails[0].Value = v
	}
	return capEmails(u)
}

func patchEmailsWhere(u *state.DirUser, op string, p attrPath, raw json.RawMessage) error {
	if op == "remove" {
		u.Emails = slices.DeleteFunc(u.Emails, p.matches)
		return nil
	}
	idx := slices.IndexFunc(u.Emails, p.matches)
	if idx < 0 {
		e := state.DirEmail{}
		if p.fAttr == "type" {
			e.Type = p.fVal
		} else {
			e.Value = p.fVal
		}
		u.Emails = append(slices.Clone(u.Emails), e)
		idx = len(u.Emails) - 1
	}
	switch p.sub {
	case "value":
		v, err := decodeString(raw)
		if err != nil || v == "" {
			return errBadValue
		}
		u.Emails[idx].Value = v
	case "primary":
		v, err := decodeBool(raw)
		if err != nil {
			return err
		}
		u.Emails[idx].Primary = v
	case "type":
		v, err := decodeString(raw)
		if err != nil {
			return err
		}
		u.Emails[idx].Type = v
	case "":
		docs, err := decodeList[emailDoc](raw)
		if err != nil || len(docs) != 1 {
			return errBadValue
		}
		if e := emailsToState(docs); len(e) == 1 {
			u.Emails[idx] = e[0]
		}
	}
	for _, e := range u.Emails {
		if e.Value == "" {
			return errBadValue
		}
	}
	return capEmails(u)
}

func applyGroupOps(g *state.DirGroup, ops []patchOp) error {
	return applyOps(ops, func(op string, p attrPath, raw json.RawMessage) error { return patchGroup(g, op, p, raw) })
}

func patchGroup(g *state.DirGroup, op string, p attrPath, raw json.RawMessage) error {
	switch p.attr {
	case "displayname":
		if op == "remove" || !present(raw) {
			return badPatch("mutability", "displayName is required")
		}
		v, err := decodeString(raw)
		g.DisplayName = v
		return err
	case "externalid":
		return setString(&g.ExternalID, op, raw)
	case "members":
		return patchMembers(g, op, p, raw)
	}
	return nil
}

func memberValues(raw json.RawMessage) ([]string, error) {
	if !present(raw) {
		return nil, nil
	}
	docs, err := decodeList[memberDoc](raw)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		if v := strings.TrimSpace(d.Value); v != "" {
			out = append(out, v)
		}
	}
	return out, nil
}

func patchMembers(g *state.DirGroup, op string, p attrPath, raw json.RawMessage) error {
	if p.filter {
		if op != "remove" || p.fAttr != "value" {
			return badPatch("invalidPath", "members filters support remove on value only")
		}
		g.Members = slices.DeleteFunc(slices.Clone(g.Members), func(m string) bool { return m == p.fVal })
		return nil
	}
	ids, err := memberValues(raw)
	if err != nil {
		return err
	}
	switch op {
	case "add":
		for _, id := range ids {
			if !slices.Contains(g.Members, id) {
				g.Members = append(slices.Clone(g.Members), id)
			}
		}
	case "replace":
		g.Members = ids
	case "remove":
		if len(ids) == 0 {
			g.Members = nil
			return nil
		}
		g.Members = slices.DeleteFunc(slices.Clone(g.Members), func(m string) bool { return slices.Contains(ids, m) })
	}
	if len(g.Members) > maxMembers {
		return badPatch("invalidValue", "too many members")
	}
	return nil
}

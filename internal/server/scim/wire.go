// Package scim serves a SCIM 2.0 (RFC 7643, RFC 7644) endpoint for Users and Groups, enough for an Okta or Entra ID provisioning app, and maps group membership to roles.
package scim

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

// Schema URNs and the media type of SCIM messages.
const (
	SchemaUser   = "urn:ietf:params:scim:schemas:core:2.0:User"
	SchemaGroup  = "urn:ietf:params:scim:schemas:core:2.0:Group"
	SchemaList   = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	SchemaError  = "urn:ietf:params:scim:api:messages:2.0:Error"
	SchemaPatch  = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	SchemaConfig = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	SchemaType   = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	SchemaSchema = "urn:ietf:params:scim:schemas:core:2.0:Schema"
	ContentType  = "application/scim+json"
)

const (
	maxBody       = 1 << 20
	maxName       = 512
	maxEmails     = 20
	maxMembers    = 10000
	defaultCount  = 100
	maxCount      = 200
	maxPatchOps   = 1000
	mutationTries = 5
)

type flexBool struct {
	set bool
	val bool
}

func (b *flexBool) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if string(raw) == "null" {
		return nil
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err == nil {
		b.set, b.val = true, v
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return errBadValue
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true":
		b.set, b.val = true, true
	case "false":
		b.set, b.val = true, false
	default:
		return errBadValue
	}
	return nil
}

type nameDoc struct {
	Formatted  string `json:"formatted,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

type emailDoc struct {
	Value   string
	Type    string
	Primary flexBool
}

func (e *emailDoc) UnmarshalJSON(raw []byte) error {
	var aux struct {
		Value   string   `json:"value"`
		Type    string   `json:"type"`
		Primary flexBool `json:"primary"`
	}
	if err := json.Unmarshal(raw, &aux); err != nil {
		return err
	}
	e.Value, e.Type, e.Primary = aux.Value, aux.Type, aux.Primary
	return nil
}

type metaDoc struct {
	ResourceType string `json:"resourceType"`
	Created      string `json:"created"`
	LastModified string `json:"lastModified"`
	Location     string `json:"location,omitempty"`
}

type userIn struct {
	ExternalID  string     `json:"externalId"`
	UserName    string     `json:"userName"`
	Name        *nameDoc   `json:"name"`
	DisplayName string     `json:"displayName"`
	Emails      []emailDoc `json:"emails"`
	Active      flexBool   `json:"active"`
}

type userOut struct {
	Schemas     []string  `json:"schemas"`
	ID          string    `json:"id"`
	ExternalID  string    `json:"externalId,omitempty"`
	UserName    string    `json:"userName"`
	Name        *nameDoc  `json:"name,omitempty"`
	DisplayName string    `json:"displayName,omitempty"`
	Emails      []emailJS `json:"emails"`
	Active      bool      `json:"active"`
	Meta        metaDoc   `json:"meta"`
}

type emailJS struct {
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary"`
}

type memberDoc struct {
	Value string `json:"value"`
	Ref   string `json:"$ref,omitempty"`
	Type  string `json:"type,omitempty"`
}

type groupIn struct {
	ExternalID  string      `json:"externalId"`
	DisplayName string      `json:"displayName"`
	Members     []memberDoc `json:"members"`
}

type groupOut struct {
	Schemas     []string    `json:"schemas"`
	ID          string      `json:"id"`
	ExternalID  string      `json:"externalId,omitempty"`
	DisplayName string      `json:"displayName"`
	Members     []memberDoc `json:"members,omitempty"`
	Meta        metaDoc     `json:"meta"`
}

type listOut struct {
	Schemas      []string `json:"schemas"`
	TotalResults int      `json:"totalResults"`
	StartIndex   int      `json:"startIndex"`
	ItemsPerPage int      `json:"itemsPerPage"`
	Resources    any      `json:"Resources"`
}

type errorOut struct {
	Schemas  []string `json:"schemas"`
	Status   string   `json:"status"`
	ScimType string   `json:"scimType,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func toState(in userIn) state.DirUser {
	u := state.DirUser{
		UserName: strings.TrimSpace(in.UserName), ExternalID: strings.TrimSpace(in.ExternalID),
		DisplayName: strings.TrimSpace(in.DisplayName), Active: !in.Active.set || in.Active.val,
	}
	if in.Name != nil {
		u.GivenName, u.FamilyName = strings.TrimSpace(in.Name.GivenName), strings.TrimSpace(in.Name.FamilyName)
	}
	u.Emails = emailsToState(in.Emails)
	return u
}

func emailsToState(in []emailDoc) []state.DirEmail {
	var out []state.DirEmail
	for _, e := range in {
		if v := strings.TrimSpace(e.Value); v != "" {
			out = append(out, state.DirEmail{Value: v, Type: strings.TrimSpace(e.Type), Primary: e.Primary.val})
		}
	}
	return out
}

func (h *Handlers) userDoc(u state.DirUser) userOut {
	out := userOut{
		Schemas: []string{SchemaUser}, ID: u.ID, ExternalID: u.ExternalID, UserName: u.UserName, DisplayName: u.DisplayName,
		Active: u.Active, Emails: make([]emailJS, 0, len(u.Emails)),
		Meta: metaDoc{ResourceType: "User", Created: stamp(u.Created), LastModified: stamp(u.Modified), Location: h.location("Users", u.ID)},
	}
	if u.GivenName != "" || u.FamilyName != "" {
		out.Name = &nameDoc{GivenName: u.GivenName, FamilyName: u.FamilyName}
	}
	for _, e := range u.Emails {
		out.Emails = append(out.Emails, emailJS{Value: e.Value, Type: e.Type, Primary: e.Primary})
	}
	return out
}

func (h *Handlers) groupDoc(g state.DirGroup, members bool) groupOut {
	out := groupOut{
		Schemas: []string{SchemaGroup}, ID: g.ID, ExternalID: g.ExternalID, DisplayName: g.DisplayName,
		Meta: metaDoc{ResourceType: "Group", Created: stamp(g.Created), LastModified: stamp(g.Modified), Location: h.location("Groups", g.ID)},
	}
	if members {
		out.Members = make([]memberDoc, 0, len(g.Members))
		for _, m := range g.Members {
			out.Members = append(out.Members, memberDoc{Value: m, Ref: h.location("Users", m), Type: "User"})
		}
	}
	return out
}

package scim

import (
	"net/http"
)

type attrDef struct {
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	MultiValued bool      `json:"multiValued"`
	Description string    `json:"description,omitempty"`
	Required    bool      `json:"required"`
	CaseExact   bool      `json:"caseExact"`
	Mutability  string    `json:"mutability"`
	Returned    string    `json:"returned"`
	Uniqueness  string    `json:"uniqueness"`
	SubAttrs    []attrDef `json:"subAttributes,omitempty"`
}

func attr(name, typ, uniq string, required bool, desc string) attrDef {
	return attrDef{Name: name, Type: typ, Required: required, Description: desc, Mutability: "readWrite", Returned: "default", Uniqueness: uniq}
}

func (h *Handlers) schemaDocs() []map[string]any {
	emails := attr("emails", "complex", "none", false, "Email addresses of the user.")
	emails.MultiValued = true
	emails.SubAttrs = []attrDef{
		attr("value", "string", "none", false, "Email address."),
		attr("type", "string", "none", false, "Label such as work."),
		attr("primary", "boolean", "none", false, "Whether this is the preferred address."),
	}
	name := attr("name", "complex", "none", false, "Components of the user name.")
	name.SubAttrs = []attrDef{
		attr("givenName", "string", "none", false, "Given name."),
		attr("familyName", "string", "none", false, "Family name."),
	}
	userName := attr("userName", "string", "server", true, "Unique sign-in name, usually the email address.")
	members := attr("members", "complex", "none", false, "Users that belong to the group.")
	members.MultiValued = true
	members.SubAttrs = []attrDef{attr("value", "string", "none", false, "Id of the member user.")}
	return []map[string]any{
		{
			"schemas": []string{SchemaSchema}, "id": SchemaUser, "name": "User", "description": "A person who may sign in.",
			"attributes": []attrDef{
				userName, attr("externalId", "string", "none", false, "Identifier at the provisioning client."),
				attr("displayName", "string", "none", false, "Name shown to people."), name, emails,
				attr("active", "boolean", "none", false, "False blocks sign-in and ends sessions."),
			},
			"meta": map[string]string{"resourceType": "Schema", "location": h.location("Schemas", SchemaUser)},
		},
		{
			"schemas": []string{SchemaSchema}, "id": SchemaGroup, "name": "Group", "description": "A set of users that maps to roles.",
			"attributes": []attrDef{
				attr("displayName", "string", "server", true, "Unique group name."),
				attr("externalId", "string", "none", false, "Identifier at the provisioning client."), members,
			},
			"meta": map[string]string{"resourceType": "Schema", "location": h.location("Schemas", SchemaGroup)},
		},
	}
}

func (h *Handlers) resourceTypeDocs() []map[string]any {
	return []map[string]any{
		{
			"schemas": []string{SchemaType}, "id": "User", "name": "User", "endpoint": "/Users", "schema": SchemaUser,
			"description": "User account", "meta": map[string]string{"resourceType": "ResourceType", "location": h.location("ResourceTypes", "User")},
		},
		{
			"schemas": []string{SchemaType}, "id": "Group", "name": "Group", "endpoint": "/Groups", "schema": SchemaGroup,
			"description": "Group", "meta": map[string]string{"resourceType": "ResourceType", "location": h.location("ResourceTypes", "Group")},
		},
	}
}

func (h *Handlers) serviceProviderConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"schemas":          []string{SchemaConfig},
		"documentationUri": "https://github.com/versatile-sh/mitoshi/blob/main/docs/AUTH.md",
		"patch":            map[string]bool{"supported": true},
		"bulk":             map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":           map[string]any{"supported": true, "maxResults": maxCount},
		"changePassword":   map[string]bool{"supported": false},
		"sort":             map[string]bool{"supported": false},
		"etag":             map[string]bool{"supported": false},
		"authenticationSchemes": []map[string]any{{
			"type": "oauthbearertoken", "name": "Bearer token", "description": "The SCIM token set in identity.scim_token_env.", "primary": true,
		}},
		"meta": map[string]string{"resourceType": "ServiceProviderConfig", "location": h.location("ServiceProviderConfig", "")},
	})
}

func (h *Handlers) listDocs(w http.ResponseWriter, docs []map[string]any) {
	writeJSON(w, http.StatusOK, listOut{Schemas: []string{SchemaList}, TotalResults: len(docs), StartIndex: 1, ItemsPerPage: len(docs), Resources: docs})
}

func pick(w http.ResponseWriter, docs []map[string]any, id string) {
	for _, d := range docs {
		if d["id"] == id {
			writeJSON(w, http.StatusOK, d)
			return
		}
	}
	writeError(w, http.StatusNotFound, "", "resource not found")
}

func (h *Handlers) resourceTypes(w http.ResponseWriter, _ *http.Request) {
	h.listDocs(w, h.resourceTypeDocs())
}

func (h *Handlers) resourceType(w http.ResponseWriter, r *http.Request) {
	pick(w, h.resourceTypeDocs(), r.PathValue("id"))
}

func (h *Handlers) schemas(w http.ResponseWriter, _ *http.Request) { h.listDocs(w, h.schemaDocs()) }

func (h *Handlers) schema(w http.ResponseWriter, r *http.Request) {
	pick(w, h.schemaDocs(), r.PathValue("id"))
}

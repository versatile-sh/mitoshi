package provider

import (
	"encoding/json"
	"strings"
	"testing"
)

const weatherSchema = `{"type":"object","required":["city"],"additionalProperties":false,"properties":{"city":{"type":"string","minLength":1},"days":{"type":"integer","minimum":1,"maximum":7},"unit":{"enum":["c","f"]},"tags":{"type":"array","items":{"type":"string"},"maxItems":2}}}`

func TestValidateJSON(t *testing.T) {
	cases := []struct {
		name    string
		doc     string
		wantErr string
	}{
		{"valid minimal", `{"city":"Lisbon"}`, ""},
		{"valid full", `{"city":"Lisbon","days":3,"unit":"c","tags":["a","b"]}`, ""},
		{"missing required", `{}`, "input.city is required"},
		{"wrong type", `{"city":5}`, "input.city must be of type string"},
		{"extra property", `{"city":"x","other":1}`, "input.other is not allowed; input takes city, days, tags, unit"},
		{"enum mismatch", `{"city":"x","unit":"k"}`, "not one of the allowed values: c, f"},
		{"integer fraction", `{"city":"x","days":1.5}`, "must be of type integer"},
		{"above maximum", `{"city":"x","days":9}`, "above 7"},
		{"too many items", `{"city":"x","tags":["a","b","c"]}`, "more than 2 items"},
		{"item type", `{"city":"x","tags":[1]}`, "input.tags[0] must be of type string"},
		{"truncated json", `{"city":"Lis`, "not valid JSON"},
		{"trailing data", `{"city":"x"} {}`, "trailing data"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateJSON(json.RawMessage(weatherSchema), json.RawMessage(tc.doc))
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateCallRejectsUnknownTool(t *testing.T) {
	ev := ValidateCall([]Tool{{Name: "a", Schema: json.RawMessage(`{"type":"object"}`)}}, ToolCall{ID: "1", Name: "b", Input: json.RawMessage(`{}`)})
	if ev.Kind != EventToolRejected {
		t.Fatalf("kind = %v, want rejected", ev.Kind)
	}
}

func TestCompileSchemaRejectsUnsupportedKeywords(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"ref":     `{"type":"object","properties":{"a":{"$ref":"#/x"}}}`,
		"oneOf":   `{"oneOf":[{"type":"string"}]}`,
		"pattern": `{"type":"object","properties":{"a":{"type":"string","pattern":"^a$"}}}`,
		"const":   `{"type":"array","items":{"const":1}}`,
	} {
		if _, err := CompileSchema(json.RawMessage(raw)); err == nil {
			t.Errorf("%s: unsupported keyword accepted", name)
		}
	}
	if _, err := CompileSchema(json.RawMessage(`{"type":"object","properties":{"const":{"type":"string"}}}`)); err != nil {
		t.Errorf("property named const rejected: %v", err)
	}
}

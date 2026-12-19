package scim

import (
	"reflect"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

func TestParseFilter(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		expr    string
		fields  map[string]string
		want    []state.DirFilter
		wantErr bool
	}{
		{"empty", "", userFilterFields, nil, false},
		{"okta userName", `userName eq "alice@corp.example"`, userFilterFields, []state.DirFilter{{Field: state.DirFieldUserName, Value: "alice@corp.example"}}, false},
		{"entra externalId", `externalId eq "7a1"`, userFilterFields, []state.DirFilter{{Field: state.DirFieldExternalID, Value: "7a1"}}, false},
		{"case-insensitive names", `USERNAME EQ "a"`, userFilterFields, []state.DirFilter{{Field: state.DirFieldUserName, Value: "a"}}, false},
		{"and", `userName eq "a" and externalId eq "b"`, userFilterFields, []state.DirFilter{{Field: state.DirFieldUserName, Value: "a"}, {Field: state.DirFieldExternalID, Value: "b"}}, false},
		{"group displayName", `displayName eq "Platform Team"`, groupFilterFields, []state.DirFilter{{Field: state.DirFieldDisplay, Value: "Platform Team"}}, false},
		{"escaped quote", `userName eq "a\"b"`, userFilterFields, []state.DirFilter{{Field: state.DirFieldUserName, Value: `a"b`}}, false},
		{"value with and", `displayName eq "R and D"`, groupFilterFields, []state.DirFilter{{Field: state.DirFieldDisplay, Value: "R and D"}}, false},
		{"unsupported operator", `userName co "a"`, userFilterFields, nil, true},
		{"unknown attribute", `title eq "a"`, userFilterFields, nil, true},
		{"group has no userName", `userName eq "a"`, groupFilterFields, nil, true},
		{"unquoted value", `userName eq a`, userFilterFields, nil, true},
		{"or", `userName eq "a" or userName eq "b"`, userFilterFields, nil, true},
		{"trailing junk", `userName eq "a" junk`, userFilterFields, nil, true},
		{"empty value", `userName eq ""`, userFilterFields, nil, true},
		{"unterminated", `userName eq "a`, userFilterFields, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseFilter(tc.expr, tc.fields)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

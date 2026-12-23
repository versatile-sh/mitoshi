package textx

import (
	"slices"
	"testing"
)

func TestRowsKeepALongLineReadable(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		line  string
		width int
		most  int
		want  []string
	}{
		{"short", 20, 3, []string{"short"}},
		{"", 20, 3, []string{""}},
		{"want 4 as the sum, got 3", 14, 3, []string{"want 4 as the", "sum, got 3"}},
		{"aaaaaaaaaaaaaaaaaaaaaaaaa", 10, 3, []string{"aaaaaaaaaa", "aaaaaaaaaa", "aaaaa"}},
		{"aaaaaaaaaaaaaaaaaaaaaaaaa", 10, 2, []string{"aaaaaaaaaa", "aaaaaaaaa…"}},
		{"não é número esperado aqui", 12, 9, []string{"não é número", "esperado", "aqui"}},
	} {
		got := Rows(tc.line, tc.width, tc.most)
		if !slices.Equal(got, tc.want) {
			t.Errorf("Rows(%q, %d, %d) = %q, want %q", tc.line, tc.width, tc.most, got, tc.want)
		}
	}
}

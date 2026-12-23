package model_test

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestPartOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		group  string
		number int
	}{
		{"race (2)", "race", 2},
		{"e2e (1, 5)", "e2e", 1},
		{"e2e (5, 5)", "e2e", 5},
		{"test-shard (4, 3)", "test-shard", 3},
		{"layout (1/3)", "layout", 1},
		{"unit / layout (2 / 3)", "unit / layout", 2},
		{"portability (windows-latest, windows, 4, 1)", "portability (windows-latest)", 1},
		{"portability (macos-15-intel, darwin, 3, 2)", "portability (macos-15-intel)", 2},
		{"e2e (chromium, 1, 4)", "e2e (chromium)", 1},
		{"e2e (chromium, 1/4)", "e2e (chromium)", 1},
		{"test (22, 1, 4)", "test (22)", 1},
		{"test (22)", "test", 22},
		{"date (22/x)", "", 0},
		{"deps (true)", "", 0},
		{"changes", "", 0},
		{"build (linux, node)", "", 0},
		{"odd (", "", 0},
		{"odd ()", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			group, number := model.PartOf(tt.name)
			if group != tt.group || number != tt.number {
				t.Fatalf("PartOf(%q) = %q, %d; want %q, %d", tt.name, group, number, tt.group, tt.number)
			}
		})
	}
}

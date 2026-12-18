package mcp

import (
	"context"
	"fmt"
	"io"
)

// Main runs the mcp command and returns the process exit code.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "versatile-actions: mcp is not built yet")
	return 1
}

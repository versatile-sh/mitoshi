package report

import (
	"context"
	"fmt"
	"io"
)

// Main runs the report command and returns the process exit code.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "versatile-actions: report is not built yet")
	return 1
}

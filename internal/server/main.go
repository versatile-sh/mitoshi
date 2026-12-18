package server

import (
	"context"
	"fmt"
	"io"
)

// MainServe runs the local dashboard for the repositories given as flags.
func MainServe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return notYet(stderr)
}

// MainWatch runs the local dashboard and opens it on one run URL.
func MainWatch(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return notYet(stderr)
}

// MainServer runs the team server with webhooks, storage and access control.
func MainServer(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return notYet(stderr)
}

func notYet(stderr io.Writer) int {
	fmt.Fprintln(stderr, "versatile-actions: server is not built yet")
	return 1
}

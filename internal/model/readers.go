package model

import "context"

// ReportFile is one file of an artifact in which no built-in format finds a test; its name and its content come from the run.
type ReportFile struct {
	Repo     string
	RunID    int64
	Artifact string
	Name     string
	Content  []byte
}

// ReportReaders reads the reports of tools that have no built-in format. Digest changes when what Read answers may change.
type ReportReaders interface {
	Digest() string
	Wants(artifact, name string) bool
	Read(ctx context.Context, f ReportFile) ([]TestCase, error)
}

// SourceExtension starts the source of a test result that the reader of an extension made; the name of the extension follows.
const SourceExtension = "extension:"

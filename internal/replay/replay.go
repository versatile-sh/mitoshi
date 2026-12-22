// Package replay reads what a browser test recorded, step by step: the traces of Playwright and the recordings of Mitoshi's own recorder, as one model.
// Everything in those files is hostile: every count, size and depth has a limit, and a page leaves the package only as a document that cannot run or load anything.
package replay

import (
	"errors"
	"time"
)

// Format names the model, and the files the recorder of Mitoshi writes.
const Format = "mitoshi.replay/1"

// The kinds of a step.
const (
	KindAction = "action"
	KindAssert = "assert"
	KindGroup  = "group"
	KindHook   = "hook"
)

// The parts a replay may lack, as listed in Missing, or hold only in part, as listed in Cut.
const (
	PartSteps    = "steps"
	PartPages    = "pages"
	PartFrames   = "frames"
	PartConsole  = "console"
	PartRequests = "requests"
	PartSource   = "source"
)

var (
	// ErrUnknown reports a file that is neither a trace nor a recording.
	ErrUnknown = errors.New("replay: not a trace and not a recording")
	// ErrDamaged reports a file that cannot be read to its end or holds no step.
	ErrDamaged = errors.New("replay: the file is damaged or holds no step")
	// ErrNotFound reports a page, picture or source file the replay does not hold.
	ErrNotFound = errors.New("replay: no such part")
	// ErrTooLarge reports a page or a file over a limit.
	ErrTooLarge = errors.New("replay: too large to show")
)

// VersionError reports a file whose version of the format, 0 when it says none, is not one from Oldest to Newest.
// Tool is the version of Playwright that wrote a trace, when it says so.
type VersionError struct {
	Version        int
	Tool           string
	Oldest, Newest int
}

// Error implements error.
func (e *VersionError) Error() string { return "replay: unsupported trace version" }

// Replay is one attempt of a test: steps, pages, pictures, console and network on one time line that starts at zero.
type Replay struct {
	Format     string     `json:"format"`
	Tool       string     `json:"tool"`
	Version    string     `json:"version,omitempty"`
	Browser    string     `json:"browser,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	DurationMS int64      `json:"duration_ms"`
	Failed     int        `json:"failed"`
	Steps      []Step     `json:"steps"`
	Pages      []Page     `json:"pages"`
	Frames     []Frame    `json:"frames"`
	Console    []Line     `json:"console"`
	Requests   []Request  `json:"requests"`
	Files      []File     `json:"files"`
	Errors     []string   `json:"errors"`
	Missing    []string   `json:"missing"`
	Cut        []string   `json:"cut"`
}

// Step is one thing the test did; Parent, Before and After count from 1 and are 0 when there is none.
// Near says that the step kept no page of its own, so the last one before it stands in.
type Step struct {
	Parent  int      `json:"parent,omitempty"`
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Target  string   `json:"target,omitempty"`
	StartMS int64    `json:"start_ms"`
	EndMS   int64    `json:"end_ms"`
	Open    bool     `json:"open,omitempty"`
	Error   string   `json:"error,omitempty"`
	Before  int      `json:"before,omitempty"`
	After   int      `json:"after,omitempty"`
	Near    bool     `json:"near,omitempty"`
	Point   *Point   `json:"point,omitempty"`
	Source  []Place  `json:"source,omitempty"`
	Log     []string `json:"log,omitempty"`
}

// Point is where the pointer acted, in pixels of the page before the step.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Place is a line of a source file; File counts from 1.
type Place struct {
	File   int `json:"file"`
	Line   int `json:"line"`
	Column int `json:"column,omitempty"`
}

// Page is a document as it was at one moment.
type Page struct {
	AtMS   int64  `json:"at_ms"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Frame is one picture of the screen.
type Frame struct {
	AtMS   int64 `json:"at_ms"`
	Width  int   `json:"width"`
	Height int   `json:"height"`
}

// Line is one message of the console; Uncaught marks an error no code handled, and Test a line the test itself printed.
type Line struct {
	AtMS     int64  `json:"at_ms"`
	Level    string `json:"level"`
	Text     string `json:"text"`
	Where    string `json:"where,omitempty"`
	Uncaught bool   `json:"uncaught,omitempty"`
	Test     bool   `json:"test,omitempty"`
}

// Request is one network request. Status is 0 without an answer, Failure says why it broke, and a size of -1 is not known.
type Request struct {
	AtMS       int64  `json:"at_ms"`
	DurationMS int64  `json:"duration_ms"`
	Method     string `json:"method"`
	URL        string `json:"url"`
	Kind       string `json:"kind"`
	Status     int    `json:"status"`
	StatusText string `json:"status_text,omitempty"`
	Failure    string `json:"failure,omitempty"`
	Sent       int64  `json:"sent_bytes"`
	Size       int64  `json:"size_bytes"`
	Timing     Timing `json:"timing"`
}

// Timing splits the duration of a request in milliseconds; -1 is not known.
type Timing struct {
	DNS     float64 `json:"dns"`
	Connect float64 `json:"connect"`
	TLS     float64 `json:"tls"`
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
}

// File is a source file the steps point at; Held says that the replay carries its text.
type File struct {
	Path string `json:"path"`
	Held bool   `json:"held"`
}

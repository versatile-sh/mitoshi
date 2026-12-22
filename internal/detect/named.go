package detect

import (
	"regexp"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var extensionID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}:[A-Za-z][A-Za-z0-9_-]{0,31}$`)

// OfExtension reports whether id has the form of a detector of an extension, the name of the extension before a colon, whether or not it is installed.
func OfExtension(id string) bool { return extensionID.MatchString(id) }

type named struct {
	model.Detector
	id string
}

// Named returns d under another ID, which every finding of it carries in place of the one it was made with.
func Named(id string, d model.Detector) model.Detector { return named{d, id} }

func (n named) ID() string { return n.id }

func (n named) Detect(in model.Input) []model.Finding {
	fs := n.Detector.Detect(in)
	for i := range fs {
		fs[i].Detector, fs[i].ID = n.id, findingID(n.id, fs[i].Target)
	}
	return fs
}

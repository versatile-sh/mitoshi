package e2ereport

import (
	"io"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

// Guest is shown what Collect opens, so that other files of an artifact are read without a second download.
// Left is how many more bytes may be unpacked; the guest takes from it what it reads.
type Guest interface {
	Archive(x *zipfetch.Index, left *int64)
	File(r io.Reader, name string, left *int64)
}

func (c *collector) archive(x *zipfetch.Index) {
	if c.out.Guest != nil {
		c.out.Guest.Archive(x, &c.left)
	}
}

// Line returns untrusted text as one line without control codes and secrets, cut to 512 bytes.
func Line(s string) string { return line(s) }

// Named returns the identity a test has in every report, so that what another file says about it can be joined.
func Named(framework, project, spec string, titles []string) model.UITest {
	t := model.UITest{Tool: line(framework), Project: line(project), Spec: slashed(spec), TitlePath: titlesOf(titles)}
	t.ID = TestID(t.Tool, t.Project, t.Spec, t.TitlePath)
	return t
}

// NamedIn is Named for a test of Playwright, whose files are written from the root folder of the configuration.
func NamedIn(root, project, file string, titles []string) model.UITest {
	return Named(model.E2EPlaywright, project, relative(root, file), titles)
}

package junit

import (
	"cmp"
	"io"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxJestPath    = 2 << 10
	maxJestMessage = 32 << 10
	maxJestStatus  = 32
)

type jestDecoder struct {
	*bounded.JSON
	all   *collector
	files []string
	ids   map[string]int
	dir   commonDir
}

func parseJest(r io.Reader) ([]Result, error) {
	lr := &io.LimitedReader{R: r, N: maxReportBytes + 1}
	d := jestDecoder{JSON: bounded.NewJSON(lr, false, nil), all: newCollector(), ids: map[string]int{}}
	d.Object(func(name []byte) {
		if string(name) == "testResults" {
			d.List(d.file)
		}
	})
	if err := d.Failure(); err != nil {
		if lr.N <= 0 {
			return nil, ErrTooLarge
		}
		return nil, limited(err)
	}
	prefix := d.dir.String()
	for i, name := range d.files {
		d.files[i] = clip(strings.TrimPrefix(name, prefix))
	}
	out := d.all.results()
	for i := range out {
		id, err := strconv.Atoi(out[i].Case.File)
		if err != nil {
			return nil, err
		}
		out[i].Case.Suite, out[i].Case.File = d.files[id], d.files[id]
	}
	return out, nil
}

func (d *jestDecoder) keep(c *collector, r Result) {
	if err := c.add(r); err != nil {
		d.Err = cmp.Or(d.Err, err)
	}
}

func (d *jestDecoder) file() {
	file, status := "", ""
	var message []string
	var own *collector
	d.Object(func(name []byte) {
		switch string(name) {
		case "name":
			file = slashes(d.Text(maxJestPath))
		case "status":
			status = d.Text(maxJestStatus)
		case "message":
			message = outputLines(false, d.Text(maxJestMessage))
		case "assertionResults":
			d.List(func() {
				if own == nil {
					own = newCollector()
				}
				d.keep(own, d.assertion())
			})
		}
	})
	d.dir.add(file)
	var found []Result
	switch {
	case d.Err != nil:
	case own != nil:
		found = own.results()
	case strings.EqualFold(status, "failed"):
		found = []Result{{Case: model.TestCase{Name: "(suite failed to run)", Status: model.TestError}, Output: message}}
	}
	if len(found) == 0 {
		return
	}
	id, seen := d.ids[file]
	if !seen {
		id = len(d.files)
		d.ids[file], d.files = id, append(d.files, file)
	}
	for _, r := range found {
		r.Case.File = strconv.Itoa(id)
		d.keep(d.all, r)
	}
}

func (d *jestDecoder) assertion() Result {
	r := Result{Case: model.TestCase{Status: model.TestSkipped}}
	full, above, title := "", "", ""
	d.Object(func(name []byte) {
		switch string(name) {
		case "fullName":
			full = d.Text(maxText)
		case "ancestorTitles":
			d.List(func() {
				if s := d.Text(maxText); len(above) <= maxText {
					above += s + " "
				}
			})
		case "title":
			title = d.Text(maxText)
		case "status":
			r.Case.Status = jestStatus(d.Text(maxJestStatus))
		case "duration":
			r.Case.DurationS = nonNegative(d.Number() / 1000)
		case "failureMessages":
			d.List(func() {
				if len(r.Output) < model.MaxResultOutput {
					r.Output = append(r.Output, outputLines(false, d.Text(maxJestMessage))...)
					r.Output = r.Output[:min(len(r.Output), model.MaxResultOutput)]
				}
			})
		}
	})
	r.Case.Name = clip(cmp.Or(full, strings.TrimSpace(above+title)))
	if !r.Case.Failing() {
		r.Output = nil
	}
	return r
}

func jestStatus(s string) model.TestStatus {
	switch strings.ToLower(s) {
	case "passed":
		return model.TestPassed
	case "failed":
		return model.TestFailed
	}
	return model.TestSkipped
}

func slashes(p string) string { return strings.ReplaceAll(p, "\\", "/") }

type commonDir struct {
	parts []string
	any   bool
}

func (c *commonDir) add(file string) {
	parts := strings.Split(file, "/")
	parts = parts[:len(parts)-1]
	if !c.any {
		c.parts, c.any = parts, true
		return
	}
	n := 0
	for n < len(c.parts) && n < len(parts) && c.parts[n] == parts[n] {
		n++
	}
	c.parts = c.parts[:n]
}

func (c *commonDir) String() string {
	if len(c.parts) == 0 {
		return ""
	}
	return strings.Join(c.parts, "/") + "/"
}

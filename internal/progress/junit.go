package progress

import (
	"bytes"
	"encoding/xml"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type junitCase struct{ pkg, name string }

func parseJUnit(data []byte, total int) model.TestProgress {
	p, _ := parseJUnitCases(data, total)
	return p
}

func parseJUnitCases(data []byte, total int) (model.TestProgress, []junitCase) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var done, failed int
	var tasks []model.Task
	var cases []junitCase
	var cur model.Task
	var curCase junitCase
	inCase, bad := false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "testcase":
				inCase, bad = true, false
				done++
				cur, curCase = junitTask(el)
			case "failure", "error":
				if inCase && !bad {
					bad = true
					failed++
					cur.Status = "fail"
				}
			case "skipped":
				if inCase && !bad {
					cur.Status = "skip"
				}
			}
		case xml.EndElement:
			if el.Name.Local == "testcase" {
				inCase = false
				tasks = append(tasks, cur)
				cases = append(cases, curCase)
			}
		}
	}
	if total < done {
		total = done
	}
	return model.TestProgress{Runner: "junit", Done: done, Total: total, Failed: failed, Tasks: tasks}, cases
}

func junitTask(el xml.StartElement) (model.Task, junitCase) {
	var name, class, secs string
	for _, a := range el.Attr {
		switch a.Name.Local {
		case "name":
			name = a.Value
		case "classname":
			class = a.Value
		case "time":
			secs = a.Value
		}
	}
	c := junitCase{pkg: class, name: name}
	if class != "" {
		name = class + " " + name
	}
	d, _ := strconv.ParseFloat(secs, 64)
	return model.Task{Name: name, Kind: model.TaskTest, DurationS: d, Status: "pass"}, c
}

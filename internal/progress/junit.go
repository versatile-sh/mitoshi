package progress

import (
	"bytes"
	"encoding/xml"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func parseJUnit(data []byte, total int) model.TestProgress {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var done, failed int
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
			case "failure", "error":
				if inCase && !bad {
					bad = true
					failed++
				}
			}
		case xml.EndElement:
			if el.Name.Local == "testcase" {
				inCase = false
			}
		}
	}
	if total < done {
		total = done
	}
	return model.TestProgress{Runner: "junit", Done: done, Total: total, Failed: failed}
}

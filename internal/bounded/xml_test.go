package bounded

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func tokens(in string) (int, error) {
	dec := xml.NewDecoder(NewXML(strings.NewReader(in)))
	for n := 0; ; n++ {
		if _, err := dec.Token(); err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return n, err
		}
	}
}

func TestReportsPassUnchanged(t *testing.T) {
	t.Parallel()
	html := strings.Repeat("<br><img src='a > b'><p>it's <b", 500)
	for name, in := range map[string]string{
		"plain":      `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE a><a b="1 > 0" c='/'><b/><c d="'"/>text</a>`,
		"cdata":      "<a><![CDATA[" + html + "]]]]><![CDATA[>]]></a>",
		"comment":    "<a><!-- " + strings.ReplaceAll(html, "--", "") + " --></a>",
		"siblings":   "<a>" + strings.Repeat(`<b c="1" d="2"><e f="3"></e></b>`, 8000) + "</a>",
		"empty tags": "<a>" + strings.Repeat(`<b c="1"/>`, 24000) + "</a>",
		"nested":     strings.Repeat("<a>", maxNesting) + strings.Repeat("</a>", maxNesting),
		"long text":  `<a message="` + strings.Repeat("x", 1<<20) + `">` + strings.Repeat("y", 1<<20) + "</a>",
	} {
		got, err := io.ReadAll(NewXML(strings.NewReader(in)))
		if err != nil || string(got) != in {
			t.Errorf("%s: read %d of %d bytes, %v", name, len(got), len(in), err)
		}
		if _, err := tokens(in); err != nil {
			t.Errorf("%s: the sample is no valid document: %v", name, err)
		}
	}
}

func TestShapesThatGrowInMemoryAreRefused(t *testing.T) {
	for name, in := range map[string]string{
		"nesting":            "<a>" + strings.Repeat("<b>", 2<<20),
		"attributes":         "<a " + strings.Repeat(`b="" `, 1<<20) + "></a>",
		"nested attributes":  strings.Repeat("<a "+strings.Repeat(`b="" `, 1000)+">", 150),
		"nesting, commented": strings.Repeat("<!-- - --><![CDATA[]]><?a?><b>", 200000),
		"namespaces":         "<a " + strings.Repeat(`xmlns:b="c" `, 1<<19) + "></a>",
		"after a directive":  "<!DOCTYPE a [<!ELEMENT b>]>" + strings.Repeat("<b>", 2<<20),
	} {
		var err error
		if used := allocated(func() { _, err = tokens(in) }); !errors.Is(err, ErrTooLarge) || used > 16<<20 {
			t.Errorf("%s: %v after %d MB", name, err, used>>20)
		}
	}
	if n, err := io.Copy(io.Discard, NewXML(after("<a>", "b"))); !errors.Is(err, ErrTooLarge) || n > maxXML {
		t.Errorf("endless text: %d bytes, %v", n, err)
	}
}

func FuzzXMLGuardSeesEveryElement(f *testing.F) {
	f.Add(`<?xml version="1.0"?><!DOCTYPE a [<!ELEMENT b>]><a b="1 > 0" c='/'><b/><![CDATA[<c>]]><!-- <d> --><e f="'">x</e></a>`)
	f.Fuzz(func(t *testing.T, in string) {
		guard := NewXML(strings.NewReader(in)).(*xmlGuard)
		dec := xml.NewDecoder(io.MultiReader(guard))
		depth, most := 0, 0
		for {
			tok, err := dec.RawToken()
			if err != nil {
				break
			}
			switch tok.(type) {
			case xml.StartElement:
				depth++
				most = max(most, depth)
			case xml.EndElement:
				depth--
			}
		}
		if most > maxNesting+1 {
			t.Fatalf("the decoder went %d elements deep", most)
		}
	})
}

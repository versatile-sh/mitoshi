package badge

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func luminance(t *testing.T, colour string) float64 {
	t.Helper()
	sum := 0.0
	for i, share := range []float64{0.2126, 0.7152, 0.0722} {
		n, err := strconv.ParseUint(colour[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		v := float64(n) / 255
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		sum += share * v
	}
	return sum
}

func contrast(t *testing.T, a, b string) float64 {
	t.Helper()
	x, y := luminance(t, a), luminance(t, b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func TestTheColoursReadOnALightAndOnADarkPage(t *testing.T) {
	t.Parallel()
	for name, colour := range map[string]string{"neutral": neutral, "good": good, "bad": bad} {
		if c := contrast(t, ink, colour); c < 4.5 {
			t.Errorf("the text on %s has a contrast of %.2f", name, c)
		}
		for page, back := range map[string]string{"light": "#ffffff", "dark": "#0d1117", "dimmed": "#212830"} {
			if c := contrast(t, colour, back); c < 3 {
				t.Errorf("%s on a %s page has a contrast of %.2f", name, page, c)
			}
		}
	}
}

type drawing struct {
	XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
	Width   int      `xml:"width,attr"`
	Height  int      `xml:"height,attr"`
	Role    string   `xml:"role,attr"`
	Label   string   `xml:"aria-label,attr"`
	Title   string   `xml:"title"`
	Paths   []struct {
		Fill string `xml:"fill,attr"`
	} `xml:"path"`
	Texts []struct {
		X    int     `xml:"x,attr"`
		Long float64 `xml:"textLength,attr"`
		Text string  `xml:",chardata"`
	} `xml:"g>text"`
}

func parse(t *testing.T, svg []byte) drawing {
	t.Helper()
	var d drawing
	if err := xml.Unmarshal(svg, &d); err != nil {
		t.Fatalf("%v in %s", err, svg)
	}
	return d
}

func TestEachStateSaysItInWordsAndColour(t *testing.T) {
	t.Parallel()
	for want, c := range map[string]struct {
		passed bool
		failed int
		colour string
	}{
		"passed": {true, 0, good}, "unknown": {false, 0, neutral}, "1 failed": {false, 1, bad}, "3 failed": {false, 3, bad},
		"12 failed": {true, 12, bad}, "40000 failed": {false, 40000, bad},
	} {
		d := parse(t, SVG(c.passed, c.failed))
		if d.Label != "browser tests: "+want || d.Title != d.Label || d.Role != "img" || len(d.Texts) != 2 || d.Texts[1].Text != want {
			t.Errorf("%s: %+v", want, d)
			continue
		}
		if d.Paths[0].Fill != neutral || d.Paths[1].Fill != c.colour {
			t.Errorf("%s is drawn in %+v", want, d.Paths)
		}
		if end := float64(d.Texts[0].X) + d.Texts[0].Long; end > float64(d.Texts[1].X)-2*padding+1 {
			t.Errorf("%s: the first text ends at %.1f, the second part starts at %d", want, end, d.Texts[1].X-padding)
		}
		if end := float64(d.Texts[1].X) + d.Texts[1].Long; end > float64(d.Width-padding) {
			t.Errorf("%s: the text ends at %.1f of %d", want, end, d.Width)
		}
	}
}

func TestThePictureIsInertWhateverTheText(t *testing.T) {
	t.Parallel()
	hostile := "</text><script>alert(1)</script>\"' onload=x <&\x00\u202e]]>"
	for _, svg := range [][]byte{draw(hostile, hostile, bad), SVG(true, 0), SVG(false, 3), SVG(false, 0)} {
		dec := xml.NewDecoder(bytes.NewReader(svg))
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("%v in %s", err, svg)
			}
			el, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			if !strings.Contains(" svg title path g text ", " "+el.Name.Local+" ") {
				t.Errorf("the picture has a %s: %s", el.Name.Local, svg)
			}
			for _, a := range el.Attr {
				if n := strings.ToLower(a.Name.Local); strings.HasPrefix(n, "on") || n == "style" || n == "href" || n == "id" || strings.Contains(a.Value, "url(") && n != "aria-label" {
					t.Errorf("the picture has the attribute %s=%q", a.Name.Local, a.Value)
				}
			}
		}
	}
	if d := parse(t, draw("a", "<b>&\"", bad)); d.Texts[1].Text != "<b>&\"" || d.Title != "a: <b>&\"" {
		t.Errorf("the text did not survive: %+v", d)
	}
}

func TestTheSampleBadgesAreWhatTheServerDraws(t *testing.T) {
	t.Parallel()
	for file, want := range map[string][]byte{"badge.svg": SVG(false, 2), "badge-branch.svg": SVG(true, 0)} {
		if got, err := os.ReadFile("../../web/public/demo/" + file); err != nil || !bytes.Equal(got, want) {
			t.Errorf("web/public/demo/%s is not the present picture (%v)", file, err)
		}
	}
}

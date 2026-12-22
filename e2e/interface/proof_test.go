package proof

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

var controls = []string{
	"every view: link Help to /help in navigation, unused",
	"every view: link Orders to / in navigation, unused",
	"/: button Archive order #, 3 alike, unused",
	"/: button Cancel in dialog New order, unused",
	"/: button Create in dialog New order, used by the list of orders > creates an order",
	"/: button Export, off, unused",
	"/: button Give feedback, unused",
	"/: button New order, used by the list of orders > creates an order",
	"/: link to /orders/:id, 3 alike, used by the list of orders > opens an order",
	"/: searchbox Search orders, used by the list of orders > creates an order",
	"/: textbox Customer in dialog New order, used by the list of orders > creates an order",
	"/orders/:id: button Give feedback, used by an order > is rated",
	"/orders/:id: button Paid, unused",
	"/orders/:id: button Pay, used by an order > is paid",
	"/orders/:id: button Rate this order, used by an order > is rated",
	"/orders/:id: button Refund, unused",
	"/orders/:id: button Thank you, unused",
}

func read(t *testing.T, tool string, shards ...int) *model.UICoverage {
	t.Helper()
	dir := os.Getenv("MITOSHI_INTERFACE_PROOF")
	if dir == "" {
		t.Skip("MITOSHI_INTERFACE_PROOF names the folder with the artifacts of the workflow e2e-interface")
	}
	b := uicover.NewBuilder()
	for _, shard := range shards {
		files, _ := filepath.Glob(filepath.Join(dir, fmt.Sprintf("interface-%s-%d", tool, shard), "*.jsonl"))
		if len(files) == 0 {
			t.Fatalf("shard %d of %s left no file in %s", shard, tool, dir)
		}
		for _, name := range files {
			f, err := os.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Read(f); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			_ = f.Close()
		}
	}
	if len(b.Notes) > 0 {
		t.Errorf("notes = %+v, want every line read", b.Notes)
	}
	return b.Build()
}

func describe(cover *model.UICoverage, view string, c model.UIControl) string {
	s := view + ": " + c.Role
	for _, part := range []struct{ before, text string }{{" ", c.Name}, {" to ", c.To}, {" at ", c.Selector}, {" in ", c.In}} {
		if part.text != "" {
			s += part.before + part.text
		}
	}
	if c.Count > 1 {
		s += fmt.Sprintf(", %d alike", c.Count)
	}
	if c.Off {
		s += ", off"
	}
	if len(c.Tests) == 0 {
		return s + ", unused"
	}
	by := make([]string, 0, len(c.Tests))
	for _, i := range c.Tests {
		by = append(by, strings.Join(cover.Tests[i].TitlePath, " > "))
	}
	return s + ", used by " + strings.Join(by, " and ")
}

func all(cover *model.UICoverage) (lines []string, boxes map[string]model.UIBox) {
	boxes = map[string]model.UIBox{}
	add := func(view string, list []model.UIControl) {
		for _, c := range list {
			line := describe(cover, view, c)
			lines = append(lines, line)
			if len(c.Places) > 0 {
				boxes[line] = c.Places[0].Box
			}
		}
	}
	add("every view", cover.Shared)
	for _, v := range cover.Views {
		add(v.View, v.Controls)
	}
	slices.Sort(lines)
	return lines, boxes
}

func TestTheCollectorSeesTheSamplePageAsItIs(t *testing.T) {
	want := slices.Sorted(slices.Values(controls))
	for _, tool := range []string{model.E2EPlaywright, model.E2ECypress} {
		t.Run(tool, func(t *testing.T) {
			cover := read(t, tool, 1, 2)
			got, boxes := all(cover)
			if !slices.Equal(got, want) {
				t.Errorf("controls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			for line, box := range boxes {
				if box[0] < 0 || box[1] < 0 || box[2] <= 0 || box[3] <= 0 || box[0]+box[2] > 1280 || box[1]+box[3] > 720 {
					t.Errorf("%s stands at %v, outside of the page", line, box)
				}
			}
			if len(boxes) != len(want) {
				t.Errorf("%d controls have a place, want %d", len(boxes), len(want))
			}
			if len(cover.Unopened) != 1 || cover.Unopened[0].View != "/help" {
				t.Errorf("views that no test opened = %+v, want /help", cover.Unopened)
			}
			if s := cover.Shards; s == nil || s.Total != 2 || len(s.Missing) > 0 {
				t.Errorf("shards = %+v, want two and none missing", s)
			}
		})
	}
}

func TestBothToolsPutTheControlsInTheSamePlace(t *testing.T) {
	_, one := all(read(t, model.E2EPlaywright, 1, 2))
	_, other := all(read(t, model.E2ECypress, 1, 2))
	for line, a := range one {
		b := other[line]
		for i := range a {
			if max(a[i], b[i])-min(a[i], b[i]) > 12 {
				t.Errorf("%s stands at %v and at %v", line, a, b)
				break
			}
		}
	}
}

func TestAMachineThatLeftNoFileIsMissing(t *testing.T) {
	for _, tool := range []string{model.E2EPlaywright, model.E2ECypress} {
		t.Run(tool, func(t *testing.T) {
			if s := read(t, tool, 1).Shards; s == nil || !slices.Equal(s.Missing, []int{2}) {
				t.Errorf("shards = %+v, want the second one missing", s)
			}
		})
	}
}

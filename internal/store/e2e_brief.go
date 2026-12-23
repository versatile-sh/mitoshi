package store

import (
	"context"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	briefVersion = 1
	maxE2EBriefs = 5000
	maxBriefText = 1 << 20
)

type e2eShort struct {
	model.E2ERunSummary
	HasCauses bool `json:"has_causes"`
}

type e2eCauses struct {
	Groups []model.E2EFailureGroup `json:"groups"`
	Tests  []model.E2ETestName     `json:"tests"`
}

type e2eBrief struct {
	At     time.Time  `json:"at"`
	Runs   []e2eShort `json:"runs"`
	causes func() ([]e2eCauses, error)
}

func shortE2E(rec model.E2ERecord, run model.E2ERunRecord) (e2eShort, e2eCauses) {
	f := rec.Failures(run)
	groups := make([]model.E2EFailureGroup, len(f.Groups))
	for i, g := range f.Groups {
		if most := maxBriefText / len(groups); len(g.Message) > most {
			g.Message = strings.ToValidUTF8(g.Message[:most], "")
		}
		g.Others = nil
		groups[i] = g
	}
	size := 0
	for i, t := range f.Tests {
		if size += e2eNameSize(t.ID, t.Spec, t.Project, t.TitlePath) + e2eNameSize("", "", "", t.Tags); size > maxBriefText {
			f.Tests = f.Tests[:i]
			break
		}
	}
	return e2eShort{f.Run, len(groups) > 0}, e2eCauses{groups, f.Tests}
}

func briefE2E(rec model.E2ERecord) e2eBrief {
	b, causes := e2eBrief{At: rec.At, Runs: []e2eShort{}}, []e2eCauses{}
	for _, r := range rec.Runs {
		short, c := shortE2E(rec, r)
		b.Runs, causes = append(b.Runs, short), append(causes, c)
	}
	b.causes = func() ([]e2eCauses, error) { return causes, nil }
	return b
}

func writeE2EHead(w io.Writer, rec, head model.E2ERecord) error {
	brief := briefE2E(rec)
	causes, err := brief.causes()
	if err != nil {
		return err
	}
	stream := jsontext.NewEncoder(w, plainJSON)
	for _, v := range []any{briefVersion, brief, causes} {
		if err := jsonv2.MarshalEncode(stream, v); err != nil {
			return err
		}
	}
	rows, err := encodeE2ERows(stream, head)
	if err != nil {
		return err
	}
	return writeE2ERows(w, rows)
}

func openE2EHead(r io.Reader) (stream *jsontext.Decoder, version int, err error) {
	stream = jsontext.NewDecoder(r, streamJSON)
	if stream.PeekKind() == jsontext.KindNumber {
		err = jsonv2.UnmarshalDecode(stream, &version)
	}
	return stream, version, err
}

func readE2EHead(r io.Reader, out any) error {
	stream, version, err := openE2EHead(r)
	if err == nil && version > 0 {
		err = errors.Join(stream.SkipValue(), stream.SkipValue())
	}
	if err != nil {
		return err
	}
	return jsonv2.UnmarshalDecode(stream, out)
}

func readE2EBrief(r io.Reader) (e2eBrief, error) {
	stream, version, err := openE2EHead(r)
	if err != nil {
		return e2eBrief{}, err
	}
	var b e2eBrief
	if version == briefVersion {
		err := jsonv2.UnmarshalDecode(stream, &b)
		b.causes = func() (causes []e2eCauses, err error) {
			err = jsonv2.UnmarshalDecode(stream, &causes)
			return causes, err
		}
		return b, err
	}
	if version > 0 {
		if err := errors.Join(stream.SkipValue(), stream.SkipValue()); err != nil {
			return b, err
		}
	}
	var rec model.E2ERecord
	if err := jsonv2.UnmarshalDecode(stream, &rec); err != nil {
		return b, err
	}
	return briefE2E(rec), nil
}

func eachE2EBrief(ctx context.Context, l e2eLocal, repo string, w model.E2EWindow, visit func(e2eBrief) (bool, error)) (more bool, err error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return false, err
	}
	runs := 0
	err = l.eachE2E(repo, func(file *io.SectionReader) (bool, error) {
		b, err := readE2EBrief(file)
		if err != nil || len(b.Runs) == 0 {
			return true, err
		}
		if !w.OfRun(b.Runs[0].E2ERunSummary) || !slices.ContainsFunc(b.Runs, func(r e2eShort) bool { return w.OfTool(r.E2ERunSummary) }) {
			return true, nil
		}
		if runs++; runs > e2eLimit(w, maxE2EBriefs) {
			more = true
			return false, nil
		}
		next, err := visit(b)
		more = err == nil && !next
		return next, err
	})
	return more, err
}

func localE2ERuns(ctx context.Context, l e2eLocal, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	var out []model.E2ERunSummary
	more, err := eachE2EBrief(ctx, l, repo, w, func(b e2eBrief) (bool, error) {
		for _, r := range b.Runs {
			if !r.OnlyKept() && w.OfTool(r.E2ERunSummary) {
				out = append(out, r.E2ERunSummary)
			}
		}
		return true, nil
	})
	return out, more, err
}

func localE2EFailures(ctx context.Context, l e2eLocal, repo string, w model.E2EWindow) ([]model.E2ERunFailures, bool, error) {
	var list e2eCauseList
	more, err := eachE2EBrief(ctx, l, repo, w, func(b e2eBrief) (bool, error) {
		if list.full() {
			return false, nil
		}
		causes, err := b.causes()
		if err != nil {
			return true, err
		}
		for i, r := range b.Runs {
			if i < len(causes) && !r.OnlyKept() && w.OfTool(r.E2ERunSummary) {
				list.add(r.E2ERunSummary, causes[i])
			}
		}
		return true, nil
	})
	return list.out, more, err
}

type e2eCauseList struct {
	out               []model.E2ERunFailures
	texts             map[string]string
	tests             map[string]model.E2ETestName
	names, read, hits int
}

func (l *e2eCauseList) text(s string) string {
	l.read += len(s)
	if kept, ok := l.texts[s]; ok {
		return kept
	}
	if l.texts == nil {
		l.texts = map[string]string{}
	}
	l.texts[s] = s
	l.names += len(s)
	return s
}

func (l *e2eCauseList) test(t model.E2ETestName) model.E2ETestName {
	size := e2eNameSize(t.ID, t.Spec, t.Project, t.TitlePath) + e2eNameSize("", "", "", t.Tags)
	l.read += size
	if kept, ok := l.tests[t.ID]; ok {
		return kept
	}
	if l.tests == nil {
		l.tests = map[string]model.E2ETestName{}
	}
	l.tests[t.ID] = t
	l.names += size
	return t
}

func (l *e2eCauseList) add(run model.E2ERunSummary, c e2eCauses) {
	f := model.E2ERunFailures{Run: run, Groups: []model.E2EFailureGroup{}, Tests: []model.E2ETestName{}}
	for _, t := range c.Tests {
		f.Tests = append(f.Tests, l.test(t))
	}
	for _, g := range c.Groups {
		g.Message = l.text(g.Message)
		for i, id := range g.Tests {
			g.Tests[i] = l.text(id)
		}
		l.hits += len(g.Tests)
		f.Groups = append(f.Groups, g)
	}
	l.out = append(l.out, f)
}

func (l *e2eCauseList) full() bool {
	return l.names > maxE2ENames || l.read > maxE2ERead || l.hits > maxE2EFacts
}

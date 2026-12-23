package store

import (
	"cmp"
	"encoding/binary"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"hash/fnv"
	"io"
	"slices"
	"sort"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	rowsMark  = "\ne2erow1"
	rowSize   = 16
	rowsFoot  = 8 + len(rowsMark)
	rowAtBits = 48
	fewRows   = 8
)

type e2eRow struct {
	id  uint64
	run int
	at  int64
}

func e2eRowID(id string) uint64 {
	h := fnv.New64a()
	_, _ = io.WriteString(h, id)
	return h.Sum64()
}

func encodeE2ERows(stream *jsontext.Encoder, head model.E2ERecord) ([]e2eRow, error) {
	var rows []e2eRow
	noted := jsonv2.MarshalToFunc(func(e *jsontext.Encoder, t model.E2ETest) error {
		rows = append(rows, e2eRow{id: e2eRowID(t.ID), at: e.OutputOffset()})
		return errors.ErrUnsupported
	})
	if err := jsonv2.MarshalEncode(stream, head, jsonv2.WithMarshalers(noted)); err != nil {
		return nil, err
	}
	i := 0
	for run, r := range head.Runs {
		for range r.Run.Tests {
			if i < len(rows) {
				rows[i].run = run
			}
			i++
		}
	}
	if i != len(rows) {
		return nil, errors.New("store: the tests of an end-to-end result were not counted")
	}
	return rows, nil
}

func writeE2ERows(w io.Writer, rows []e2eRow) error {
	slices.SortFunc(rows, func(a, b e2eRow) int { return cmp.Or(cmp.Compare(a.id, b.id), cmp.Compare(a.at, b.at)) })
	out := make([]byte, 0, len(rows)*rowSize+rowsFoot)
	for _, r := range rows {
		out = binary.BigEndian.AppendUint64(out, r.id)
		out = binary.BigEndian.AppendUint64(out, uint64(r.run)<<rowAtBits|uint64(r.at))
	}
	out = binary.BigEndian.AppendUint64(out, uint64(len(rows)))
	_, err := w.Write(append(out, rowsMark...))
	return err
}

func readE2ERows(file *io.SectionReader, buf []byte) ([]byte, bool, error) {
	var foot [rowsFoot]byte
	end := file.Size() - int64(rowsFoot)
	if end < 0 {
		return nil, false, nil
	}
	if _, err := file.ReadAt(foot[:], end); err != nil {
		return nil, false, err
	}
	n := binary.BigEndian.Uint64(foot[:])
	if string(foot[8:]) != rowsMark || n > uint64(end)/rowSize {
		return nil, false, nil
	}
	size := int(n) * rowSize
	buf = slices.Grow(buf[:0], size)[:size]
	_, err := file.ReadAt(buf, end-int64(size))
	return buf, err == nil, err
}

func eachE2ERow(file *io.SectionReader, rows []byte, id string, visit func(run int, t model.E2ETest)) error {
	key, n := e2eRowID(id), len(rows)/rowSize
	first := sort.Search(n, func(i int) bool { return binary.BigEndian.Uint64(rows[i*rowSize:]) >= key })
	for i := first; i < n && binary.BigEndian.Uint64(rows[i*rowSize:]) == key; i++ {
		where := binary.BigEndian.Uint64(rows[i*rowSize+8:])
		t, err := readE2ERow(file, int64(where&(1<<rowAtBits-1)))
		if err != nil {
			return err
		}
		if t.ID == id {
			visit(int(where>>rowAtBits), t)
		}
	}
	return nil
}

func e2eRowsIn(file *io.SectionReader, w model.E2EWindow, buf []byte) (model.E2ERecord, []byte, error) {
	if len(w.Tests) > 0 {
		rows, ok, err := readE2ERows(file, buf)
		if err != nil {
			return model.E2ERecord{}, buf, err
		}
		if ok && len(w.Tests) <= len(rows)/rowSize/fewRows {
			rec, err := e2eNamedRows(file, w, rows)
			return rec, rows, err
		}
	}
	var rec model.E2ERecord
	if err := readE2EHead(file, &rec); err != nil {
		return rec, buf, err
	}
	rec.Runs = e2eToolsIn(rec, w)
	if len(w.Tests) == 0 {
		return rec, buf, nil
	}
	wanted := map[string]bool{}
	for _, id := range w.Tests {
		wanted[id] = true
	}
	for i := range rec.Runs {
		rec.Runs[i].Run.Tests = slices.DeleteFunc(rec.Runs[i].Run.Tests, func(t model.E2ETest) bool { return !wanted[t.ID] })
	}
	return rec, buf, nil
}

func e2eNamedRows(file *io.SectionReader, w model.E2EWindow, rows []byte) (rec model.E2ERecord, err error) {
	b, err := readE2EBrief(file)
	if err != nil || len(b.Runs) == 0 || !w.OfRun(b.Runs[0].E2ERunSummary) {
		return rec, err
	}
	of := b.Runs[0]
	rec = model.E2ERecord{Ref: model.RunRef{Repo: of.Repo, ID: of.RunID, Attempt: of.RunAttempt}, RunNumber: of.RunNumber, Workflow: of.Workflow, Branch: of.Branch, SHA: of.SHA, RefClass: of.RefClass, At: of.At}
	found := make([][]model.E2ETest, len(b.Runs))
	for _, id := range w.Tests {
		if err := eachE2ERow(file, rows, id, func(run int, t model.E2ETest) {
			if run < len(found) {
				found[run] = append(found[run], t)
			}
		}); err != nil {
			return rec, err
		}
	}
	for i, r := range b.Runs {
		if w.OfTool(r.E2ERunSummary) {
			rec.Runs = append(rec.Runs, model.E2ERunRecord{Run: model.E2ERun{Framework: r.Framework, Tests: found[i]}})
		}
	}
	return rec, nil
}

func readE2ERow(file *io.SectionReader, at int64) (t model.E2ETest, err error) {
	var first [1]byte
	if _, err := file.ReadAt(first[:], at); err != nil {
		return t, err
	}
	if first[0] == ',' {
		at++
	}
	err = jsonv2.UnmarshalDecode(jsontext.NewDecoder(io.NewSectionReader(file, at, file.Size()-at), streamJSON), &t)
	return t, err
}

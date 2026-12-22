package e2ereport

import (
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const recordFile = "record.json"

var noSuites = regexp.MustCompile(`^\s*\{\s*"suites"\s*:\s*\[\s*\]\s*\}\s*$`)

type splitRecord struct {
	Schema, Of, Attempt int
	Plan, Run           string
	Shard               *int
	Empty, packages     bool
}

func (s splitRecord) sign(r *Report) {
	r.Attempt = max(s.Attempt, 0)
	if s.Plan != "" && s.Run != "" {
		r.Split = hash(32, s.Plan, s.Run, strconv.Itoa(*s.Shard), strconv.Itoa(s.Of))
	}
}

func (c *collector) record(r io.Reader, dir string) {
	var rec splitRecord
	d := bounded.NewJSON(r, false, nil)
	d.Object(func(name []byte) {
		switch string(name) {
		case "schema":
			rec.Schema = d.Integer()
		case "plan":
			rec.Plan = d.Text(maxTitle)
		case "run":
			rec.Run = d.Text(maxTitle)
		case "shard":
			if !d.Null() {
				rec.Shard = ptr(d.Integer())
			}
		case "of":
			rec.Of = d.Integer()
		case "empty":
			rec.Empty = d.Bool()
		case "attempt":
			rec.Attempt = d.Integer()
		case "packages":
			rec.packages = true
		}
	})
	if d.Failure() == nil && rec.Schema == 1 && rec.Shard != nil {
		c.records[dir] = rec
	}
}

func (c *collector) readRecords() {
	for _, r := range c.out.Reports {
		rec, ok := c.records[path.Dir(r.Part)]
		if !ok || (rec.packages && !unitReport(r)) {
			continue
		}
		rec.sign(r)
		if r.Framework == model.E2ECypress || (r.Framework == model.E2EPlaywright && r.Source == model.E2ESourceJUnit) || r.Shard > 0 {
			continue
		}
		if r.setShard(*rec.Shard+1, rec.Of); r.Shard == 0 {
			continue
		}
		r.Unavailable = slices.DeleteFunc(r.Unavailable, func(fact string) bool { return fact == model.E2ELacksShards })
		for i := range r.Tests {
			r.Tests[i].Test.Shards = []int{r.Shard}
			for j := range r.Tests[i].Attempts {
				r.Tests[i].Attempts[j].Shard = r.Shard
			}
		}
	}
	for _, entry := range c.empty {
		if rec, ok := c.records[path.Dir(entry)]; ok && rec.Empty {
			r := &Report{Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightJSON}
			r.setShard(*rec.Shard+1, rec.Of)
			rec.sign(r)
			c.add(r, entry)
		}
	}
}

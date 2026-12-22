package e2ereport

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const recordFile = "record.json"

var noSuites = regexp.MustCompile(`^\s*\{\s*"suites"\s*:\s*\[\s*\]\s*\}\s*$`)

type splitRecord struct {
	Schema int  `json:"schema"`
	Shard  *int `json:"shard"`
	Of     int  `json:"of"`
	Empty  bool `json:"empty"`
}

func (c *collector) record(raw []byte, dir string) {
	var rec splitRecord
	if json.Unmarshal(raw, &rec) == nil && rec.Schema == 1 && rec.Shard != nil {
		c.records[dir] = rec
	}
}

func (c *collector) nameShards() {
	for _, r := range c.out.Reports {
		rec, ok := c.records[path.Dir(r.Part)]
		if !ok || r.Framework != model.E2EPlaywright || r.Source == model.E2ESourceJUnit || r.Shard > 0 {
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
			c.add(r, entry)
		}
	}
}

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	livePoll      = 2 * time.Second
	streamWindow  = 40 * time.Second
	streamMinimum = 3
)

type liveObservation struct {
	observed       bool
	sawRunning     bool
	sawProgress    bool
	sawSamples     bool
	sawProvisional bool
	sawETA         bool
	maxFootprint   int
	pcts           map[string]bool
	streamTypes    map[string]int
	err            string
}

func (s *suite) observeLive(ctx context.Context) {
	obs := &s.live
	obs.observed = true
	obs.pcts = map[string]bool{}
	obs.streamTypes = map[string]int{}
	var wg sync.WaitGroup
	var mu sync.Mutex
	wg.Add(1)
	go func() {
		defer wg.Done()
		types := s.readStream(ctx)
		mu.Lock()
		defer mu.Unlock()
		for k, v := range types {
			obs.streamTypes[k] += v
		}
	}()
	deadline := time.Now().Add(s.cfg.liveTimeout)
	for time.Now().Before(deadline) {
		v, err := s.fetchView(ctx, s.cfg.run, s.cfg.attempt)
		if err != nil {
			obs.err = err.Error()
			break
		}
		mu.Lock()
		obs.record(v)
		mu.Unlock()
		if v.Run.Status == "completed" {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(livePoll):
		}
	}
	wg.Wait()
}

func (o *liveObservation) record(v *viewDoc) {
	if v.Run.Status == "in_progress" {
		o.sawRunning = true
	}
	if v.HasSample && v.Run.Status != "completed" {
		o.sawSamples = true
	}
	if v.ETAS > 0 && v.Run.Status != "completed" {
		o.sawETA = true
	}
	if v.Run.Status != "completed" {
		for _, f := range v.Analysis.Findings {
			if f.Provisional {
				o.sawProvisional = true
			}
		}
	}
	for _, j := range v.Jobs {
		if j.Footprint != nil && j.Footprint.Samples > o.maxFootprint && j.Status != "completed" {
			o.maxFootprint = j.Footprint.Samples
		}
		for _, st := range j.StepViews {
			p := st.Progress
			if p == nil || st.Status == "completed" {
				continue
			}
			if (p.Level == "measured" || p.Level == "estimated") && p.Pct > 0 && p.Pct < 100 {
				o.sawProgress = true
				o.pcts[j.Name+"/"+st.Name+"@"+strconv.Itoa(int(p.Pct/10))] = true
			}
		}
	}
}

func (s *suite) readStream(ctx context.Context) map[string]int {
	out := map[string]int{}
	q := url.Values{"repo": {s.cfg.repo}, "id": {strconv.FormatInt(s.cfg.run, 10)}, "attempt": {strconv.Itoa(s.cfg.attempt)}}
	cctx, cancel := context.WithTimeout(ctx, streamWindow)
	defer cancel()
	u := strings.TrimRight(s.t.base, "/") + "/api/stream?" + q.Encode()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, u, nil)
	if err != nil {
		return out
	}
	if s.t.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+s.t.bearer)
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(data), &ev) == nil && ev.Type != "" {
			out[ev.Type]++
		}
	}
	return out
}

func liveChecks() []check {
	need := func(c config) string {
		if !c.live {
			return "needs -live while the run executes"
		}
		return ""
	}
	return []check{
		{"L01", "live: run observed in progress", need, func(_ context.Context, s *suite) (status, string) {
			o := s.live
			if o.err != "" {
				return fail, o.err
			}
			if !o.sawRunning {
				return fail, "never saw the run in_progress: start verify before the run begins, or dispatch it again"
			}
			return pass, "run seen in_progress"
		}},
		{"L02", "live: per-step percentage moves", need, func(_ context.Context, s *suite) (status, string) {
			o := s.live
			if !o.sawProgress {
				return fail, "no running step reported measured or estimated progress between 0 and 100"
			}
			if len(o.pcts) < 3 {
				return fail, "progress seen but it did not move (distinct step and decile values: " + strconv.Itoa(len(o.pcts)) + ")"
			}
			return pass, strconv.Itoa(len(o.pcts)) + " distinct step and decile values"
		}},
		{"L03", "live: sampler data arrives while running", need, func(_ context.Context, s *suite) (status, string) {
			o := s.live
			if !o.sawSamples || o.maxFootprint < 3 {
				return fail, "has_samples seen: " + strconv.FormatBool(o.sawSamples) + ", largest footprint sample count of a running job: " + strconv.Itoa(o.maxFootprint)
			}
			return pass, "largest footprint of a running job: " + strconv.Itoa(o.maxFootprint) + " samples"
		}},
		{"L04", "live: ETA and provisional findings", need, func(_ context.Context, s *suite) (status, string) {
			o := s.live
			if !o.sawETA {
				return fail, "eta_s stayed 0 while the run was in progress"
			}
			if !o.sawProvisional {
				return fail, "no provisional finding while the run was in progress"
			}
			return pass, "eta_s above 0 and a provisional finding seen"
		}},
		{"L05", "live: stream emits events", need, func(_ context.Context, s *suite) (status, string) {
			o := s.live
			n := 0
			for _, v := range o.streamTypes {
				n += v
			}
			if n < streamMinimum {
				return fail, strconv.Itoa(n) + " events on /api/stream, want at least " + strconv.Itoa(streamMinimum)
			}
			return pass, strconv.Itoa(n) + " events: " + typeList(o.streamTypes)
		}},
	}
}

func typeList(m map[string]int) string {
	parts := make([]string, 0, len(m))
	for k, v := range m {
		parts = append(parts, k+"="+strconv.Itoa(v))
	}
	return strings.Join(parts, " ")
}

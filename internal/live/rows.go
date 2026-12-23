package live

import (
	"context"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type storedRow struct {
	model.RunSummary
	Billed []cost.Billed `json:"billed"`
	Before []cost.Billed `json:"billed_before,omitempty"`
}

type rowPricer interface {
	Bill(run model.Run) (own, before []cost.Billed)
	PriceOf(bill []cost.Billed) *float64
	Analysed(ref model.RunRef) bool
}

type jobCounts struct {
	done, total int
	queueS      float64
	maxQueueS   *float64
	bill        []cost.Billed
	before      []cost.Billed
	usd         *float64
	findings    int
	top         string
	ended       bool
	final       bool
	waits       bool
	until       time.Time
}

func countsOf(s model.RunSummary, bill, before []cost.Billed, ended, final bool, until time.Time) jobCounts {
	return jobCounts{
		done: s.JobsDone, total: s.JobsTotal, queueS: s.QueueS, maxQueueS: s.MaxQueueS,
		bill: bill, before: before, usd: s.CostUSD, findings: s.Findings, top: s.TopSeverity,
		ended: ended, final: final, waits: waits(s.Conclusion), until: until,
	}
}

func (c jobCounts) holdFor(row model.RunSummary) bool { return c.ended || !endedRow(row) }

func wholeRow(row model.RunSummary) bool { return endedRow(row) && row.JobsDone == row.JobsTotal }

func (p *Poller) rowLocked(r *repoState, run model.Run) model.RunSummary {
	row := model.RunSummary{RunRef: run.RunRef, Number: run.Number, Workflow: run.Workflow, SHA: run.SHA, Status: run.Status, Conclusion: run.Conclusion, CreatedAt: run.CreatedAt}
	if p.v != nil {
		row = p.v.Summary(run)
	}
	c, known := r.counts[run.RunRef]
	if !known {
		return row
	}
	if row.JobsTotal == 0 {
		row.JobsDone, row.JobsTotal, row.QueueS, row.MaxQueueS = c.done, c.total, c.queueS, c.maxQueueS
		row.CostUSD = nil
		p.priceLocked(r, &row)
	}
	p.findLocked(r, &row)
	return row
}

func (p *Poller) countLocked(r *repoState, row *model.RunSummary) {
	if c, known := r.counts[row.RunRef]; known && c.holdFor(*row) {
		row.JobsDone, row.JobsTotal, row.QueueS, row.MaxQueueS = c.done, c.total, c.queueS, c.maxQueueS
	}
	p.priceLocked(r, row)
	p.findLocked(r, row)
}

func (p *Poller) priceLocked(r *repoState, row *model.RunSummary) {
	if c, known := r.counts[row.RunRef]; known && c.holdFor(*row) {
		row.CostUSD = p.priceOf(c)
	}
}

func (p *Poller) findLocked(r *repoState, row *model.RunSummary) {
	v, ok := p.v.(rowPricer)
	if c, known := r.counts[row.RunRef]; known && ok && c.holdFor(*row) && !v.Analysed(row.RunRef) {
		row.Findings, row.TopSeverity = c.findings, c.top
	}
}

func (p *Poller) priceOf(c jobCounts) *float64 {
	if v, ok := p.v.(rowPricer); ok && c.bill != nil {
		return v.PriceOf(slices.Concat(c.before, c.bill))
	}
	return c.usd
}

func (p *Poller) billOf(run model.Run) (own, before []cost.Billed) {
	if v, ok := p.v.(rowPricer); ok {
		return v.Bill(run)
	}
	return cost.BillOf(run.Ran(), p.now()), nil
}

func (p *Poller) rememberLocked(r *repoState, run model.Run, row *model.RunSummary, final bool, until time.Time) {
	known := r.counts[run.RunRef]
	bill, before, ended := known.bill, known.before, known.ended
	if final || len(run.Jobs) > 0 {
		own, earlier := p.billOf(run)
		bill, before, ended = own, cost.Fuller(before, earlier), endedRow(*row) && final || wholeRow(*row)
	}
	r.counts[run.RunRef] = countsOf(*row, bill, before, ended, final, until)
	r.unkept = r.unkept || known.bill == nil && bill != nil
	p.priceLocked(r, row)
}

func (p *Poller) keepRows(r *repoState, rows []model.RunSummary) {
	if p.opt.Cache == nil {
		return
	}
	kept := make([]storedRow, len(rows))
	r.mu.Lock()
	for i, row := range rows {
		c := r.counts[row.RunRef]
		kept[i] = storedRow{RunSummary: row, Billed: c.bill, Before: c.before}
	}
	r.unkept = false
	r.mu.Unlock()
	p.persist(kindRuns, r.name, kept)
}

func (k storedRow) miscounted() bool { return k.Attempt > 1 && k.Billed == nil }

func (p *Poller) takeRowsLocked(r *repoState, kept []storedRow) {
	rows := make([]model.RunSummary, len(kept))
	for i, k := range kept {
		if k.JobsTotal == 0 && waits(k.Conclusion) {
			k.Billed = []cost.Billed{}
		}
		if (k.JobsTotal > 0 || waits(k.Conclusion)) && !k.miscounted() {
			whole := wholeRow(k.RunSummary)
			c := countsOf(k.RunSummary, k.Billed, k.Before, whole, settledRow(k.RunSummary) && (whole || waits(k.Conclusion)), time.Time{})
			r.counts[k.RunRef], k.CostUSD = c, p.priceOf(c)
		}
		rows[i] = k.RunSummary
	}
	r.hasRuns, r.runs = true, rows
}

func (p *Poller) priceRows(r *repoState) (rows []model.RunSummary, moved bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rows = slices.Clone(r.runs)
	for i := range rows {
		p.countLocked(r, &rows[i])
	}
	if slices.EqualFunc(rows, r.runs, sameRow) {
		return rows, false
	}
	r.movedLocked(rows)
	r.runs, r.runsRev = rows, p.nextRunsRev(r, rows)
	p.publish(r, p.event(model.EventRuns, r.runsRev, nil, rows))
	return rows, true
}

func (r *repoState) unbilled() []model.RunSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []model.RunSummary
	for _, row := range r.runs {
		c, known := r.counts[row.RunRef]
		if row.JobsTotal > 0 && (known && c.final && c.bill == nil || !known && row.Attempt > 1 && wholeRow(row)) {
			out = append(out, row)
		}
	}
	return out
}

func (p *Poller) billAgain(ctx context.Context, r *repoState) {
	if len(r.unbilled()) == 0 {
		return
	}
	p.billing.Lock()
	defer p.billing.Unlock()
	found := false
	for _, row := range r.unbilled() {
		if ctx.Err() != nil {
			return
		}
		run, v, ok := p.heldJobs(ctx, r, row)
		if !ok {
			continue
		}
		r.mu.Lock()
		if c, known := r.counts[row.RunRef]; c.bill == nil {
			if !known {
				row = p.countedAgainLocked(r, run, row)
			}
			if row.Findings == 0 && !v.Analysis.Unread() {
				row.Findings, row.TopSeverity = len(v.Analysis.Findings), engine.Worst(v.Analysis.Findings)
			}
			p.rememberLocked(r, run, &row, true, time.Time{})
			found = true
		}
		r.mu.Unlock()
	}
	if !found {
		return
	}
	rows, moved := p.priceRows(r)
	p.keepRows(r, rows)
	if moved {
		p.tellList(r)
	}
}

func (p *Poller) countedAgainLocked(r *repoState, run model.Run, was model.RunSummary) model.RunSummary {
	row := p.rowLocked(r, run)
	if row.Findings == 0 {
		row.Findings, row.TopSeverity = was.Findings, was.TopSeverity
	}
	return row
}

func (p *Poller) heldJobs(ctx context.Context, r *repoState, row model.RunSummary) (run model.Run, v model.RunView, ok bool) {
	ctx, end := ahead.Bind(github.WithHeld(github.WithoutDefs(trail.Without(ctx))))
	defer end()
	v, _ = p.finishedView(r.name, watchKey{row.ID, row.Attempt})
	if run = v.Run; len(run.Jobs) == 0 {
		listed := model.Run{RunRef: row.RunRef, Status: row.Status, Conclusion: row.Conclusion, CreatedAt: row.CreatedAt}
		if !row.StartedAt.IsZero() {
			listed.StartedAt = &row.StartedAt
		}
		var err error
		if run, err = p.opt.Source.GetRun(github.WithListed(ctx, listed), r.name, row.ID, row.Attempt); err != nil {
			return run, v, false
		}
	}
	run.Earlier = model.AttemptsBefore(ctx, p.opt.Source, run.RunRef)
	return run, v, len(run.Jobs) > 0 && len(run.Earlier) == len(run.Before())
}

package api

import (
	"cmp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const historySlots = 16

const historyHalf = 3

const day = 24 * time.Hour

var slotSizes = []time.Duration{
	5 * time.Minute, 10 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 3 * time.Hour, 6 * time.Hour,
	12 * time.Hour, day, 2 * day, 3 * day, 7 * day, 14 * day, 28 * day,
}

func slotting(since, until time.Time) model.HistoryWindow {
	for i, size := range slotSizes {
		start := since.UTC().Truncate(size)
		n := int(until.Sub(start)/size) + 1
		if n <= historySlots || i == len(slotSizes)-1 {
			return model.HistoryWindow{Since: start, SlotS: int(size / time.Second), Slots: min(n, historySlots)}
		}
	}
	return model.HistoryWindow{}
}

func historyWindow(runsOf [][]model.RunSummary, since, until, now time.Time) *model.HistoryWindow {
	if until.IsZero() || until.After(now) {
		until = now
	}
	if since.IsZero() {
		since = until
		for _, runs := range runsOf {
			for _, rs := range runs {
				if rs.CreatedAt.Before(since) {
					since = rs.CreatedAt
				}
			}
		}
	}
	if since.After(until) {
		return nil
	}
	w := slotting(since, until)
	return &w
}

func settledOf(runs []model.RunSummary) []model.RunSummary {
	out := make([]model.RunSummary, 0, len(runs))
	for _, rs := range runs {
		if rs.Status == model.StatusCompleted && (rs.Conclusion == model.ConclusionSuccess || isFailure(rs.Conclusion)) {
			out = append(out, rs)
		}
	}
	return out
}

func timedOf(settled []model.RunSummary) []model.RunSummary {
	out := make([]model.RunSummary, 0, len(settled))
	for _, rs := range settled {
		if model.TellsUsual(rs.Attempt, rs.Conclusion, rs.DurationS) {
			out = append(out, rs)
		}
	}
	if len(out) == 0 {
		return settled
	}
	return out
}

func p50Of(runs []model.RunSummary) *float64 {
	if len(runs) == 0 {
		return nil
	}
	v := make([]float64, len(runs))
	for i, rs := range runs {
		v[i] = rs.DurationS
	}
	mid := median(v)
	return &mid
}

func mainWorkflow(settled []model.RunSummary) []model.RunSummary {
	byName := map[string][]model.RunSummary{}
	total := map[string]float64{}
	for _, rs := range settled {
		byName[rs.Workflow] = append(byName[rs.Workflow], rs)
		total[rs.Workflow] += rs.DurationS
	}
	name, most := "", -1.0
	for w, s := range total {
		if s > most || (s == most && w < name) {
			name, most = w, s
		}
	}
	return byName[name]
}

func historyOf(runs []model.RunSummary, counted int, w *model.HistoryWindow) *model.RepoHistory {
	settled := settledOf(runs)
	if w == nil || w.Slots == 0 || len(settled) == 0 {
		return nil
	}
	h := &model.RepoHistory{Finished: make([]int, w.Slots), Failed: make([]int, w.Slots), P50S: make([]*float64, w.Slots)}
	slotOf := func(t time.Time) int {
		return min(max(0, int(t.Sub(w.Since)/(time.Duration(w.SlotS)*time.Second))), w.Slots-1)
	}
	if counted > len(runs) {
		h.From = slotOf(runs[len(runs)-1].CreatedAt)
	}
	for _, rs := range settled {
		i := slotOf(rs.CreatedAt)
		h.Finished[i]++
		if isFailure(rs.Conclusion) {
			h.Failed[i]++
		}
	}
	largest := mainWorkflow(timedOf(settled))
	perSlot := make([][]model.RunSummary, w.Slots)
	for _, rs := range largest {
		i := slotOf(rs.CreatedAt)
		perSlot[i] = append(perSlot[i], rs)
	}
	for i, slot := range perSlot {
		h.P50S[i] = p50Of(slot)
	}
	h.Main = model.MainWorkflow{Workflow: largest[0].Workflow, Runs: len(largest), P50S: *p50Of(largest)}
	if half := len(largest) / 2; half >= historyHalf {
		h.Main.AfterS, h.Main.BeforeS = p50Of(largest[:half]), p50Of(largest[len(largest)-half:])
	}
	return h
}

type redSpell struct {
	workflow string
	run      int64
	runs     int
	since    time.Time
	over     bool
}

func redSpells(settled []model.RunSummary) []redSpell {
	at := map[string]int{}
	var out []redSpell
	for _, rs := range settled {
		i, seen := at[rs.Workflow]
		if !seen {
			i = len(out)
			at[rs.Workflow] = i
			out = append(out, redSpell{workflow: rs.Workflow, run: rs.ID})
		}
		s := &out[i]
		switch {
		case s.over:
		case !isFailure(rs.Conclusion):
			s.over = true
		default:
			s.runs++
			s.since = rs.CreatedAt.Add(time.Duration(rs.DurationS * float64(time.Second)))
		}
	}
	out = slices.DeleteFunc(out, func(s redSpell) bool { return s.runs == 0 })
	slices.SortStableFunc(out, func(a, b redSpell) int {
		return cmp.Or(a.since.Compare(b.since), cmp.Compare(a.workflow, b.workflow))
	})
	return out
}

func healthOf(judged []model.RunSummary, card model.RepoCard, branch string, now time.Time) (string, *model.HealthReason) {
	settled := settledOf(judged)
	if len(settled) == 0 {
		return model.HealthUnknown, nil
	}
	if red := redSpells(settled); len(red) > 0 {
		s := red[0]
		return model.HealthFailing, &model.HealthReason{
			Rule: model.HealthRuleRed, Branch: branch, Workflow: s.workflow, RunID: s.run, Runs: s.runs, Since: &s.since, More: len(red) - 1,
		}
	}
	if card.Failed24h > 0 {
		return model.HealthWarn, &model.HealthReason{Rule: model.HealthRuleFailed24h, Branch: branch, Runs: card.Failed24h}
	}
	if card.SuccessRate7d != nil && *card.SuccessRate7d < warnSuccessRate {
		r := &model.HealthReason{Rule: model.HealthRuleSuccess, Branch: branch}
		for _, rs := range settled {
			if now.Sub(rs.CreatedAt) > successRateWindow {
				continue
			}
			r.Of++
			if isFailure(rs.Conclusion) {
				r.Runs++
			}
		}
		return model.HealthWarn, r
	}
	passed := slices.IndexFunc(settled, func(rs model.RunSummary) bool { return isFailure(rs.Conclusion) })
	if passed < 0 {
		passed = len(settled)
	}
	return model.HealthOK, &model.HealthReason{Rule: model.HealthRulePassing, Branch: branch, Runs: passed, Of: len(settled)}
}

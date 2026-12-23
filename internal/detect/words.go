package detect

import (
	"math"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	sameEnd  = " the run would end at the same time, because "
	offTheir = " among those that decide its end"
)

func dur(s float64) string { return textx.Duration(s) }

func dollars(v float64) string { return "$" + f2(v) }

func percentOf(part, whole float64) string { return f0(part/whole*100) + "%" }

func longerThan(times float64, other string) string {
	switch {
	case times < 1.95:
		return f0((times-1)*100) + "% longer than " + other
	case times < 2.05:
		return "twice as long as " + other
	case times < 9.95:
		return strconv.FormatFloat(math.Round(times*10)/10, 'f', -1, 64) + " times as long as " + other
	}
	return f0(times) + " times as long as " + other
}

func took(done bool, s float64) string {
	if done {
		return "It ran " + dur(s)
	}
	return "It has been running for " + dur(s)
}

func finished(j model.Job) bool { return j.Status == model.StatusCompleted }

func hoursOrMinutes(minutes int) string {
	n, unit := minutes, "minute"
	if minutes%60 == 0 {
		n, unit = minutes/60, "hour"
	}
	if n != 1 {
		unit += "s"
	}
	return itoa(n) + " " + unit
}

func inJobs(n int) string {
	if n < 2 {
		return ""
	}
	return " in " + itoa(n) + " jobs"
}

func unevenTitle(n int, slowest, others float64) string {
	title := "One of " + itoa(n) + " jobs runs "
	if others <= 0 {
		return title + "much longer than " + theOthers(n)
	}
	return title + longerThan(slowest/others, theOthers(n))
}

func unevenStory(j model.Job, n int, slowest, others float64, onPath bool) string {
	said := took(finished(j), slowest) + ", " + theOthers(n) + " " + dur(others)
	if n > 2 {
		said += " on average"
	}
	if onPath {
		return said + ", and the run waits for the slowest one (shards of one matrix)."
	}
	return said + ". Even with an even split" + sameEnd + "this job is not" + offTheir + " (shards of one matrix)."
}

func theOthers(n int) string {
	if n == 2 {
		return "the other"
	}
	return "the others"
}

func allOf(n int) string {
	if n == 2 {
		return "both"
	}
	return "all " + itoa(n)
}

func pathTitle(jobs int) string {
	if jobs == 1 {
		return "One job decides when the run ends"
	}
	return itoa(jobs) + " jobs decide when the run ends"
}

func pathStory(jobs int, work, wall float64, done bool) string {
	said := "They ran one after the other up to the end: "
	switch {
	case jobs == 1:
		said = took(done, work) + " of the " + dur(wall) + " of the run"
	case !done:
		said = "They have run one after the other so far: "
	}
	if jobs > 1 {
		said += dur(work) + " of work"
		if wait := wall - work; wait >= 0.5 {
			said += ", " + dur(wait) + " of waiting"
		}
	}
	return said + ". A faster job elsewhere does not end the run sooner (longest path)."
}

func pathAdvice(jobs int, longest float64, done bool) string {
	if jobs == 1 {
		return "Make this job faster, or split it over several machines."
	}
	if !done {
		return "Make the longest one faster first: so far it is the one of " + dur(longest) + "."
	}
	return "Make the longest one faster first: it ran " + dur(longest) + "."
}

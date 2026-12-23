package detect

import (
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxFailureFindings = 25
	maxDetails         = 3
)

type failureDetector struct {
	id       string
	severity string
	match    func(model.Failure) bool
}

func (d failureDetector) ID() string { return d.id }

func (failureDetector) Needs() []string { return nil }

func jobName(in model.Input, id int64) string {
	for _, j := range in.Run.Jobs {
		if j.ID == id {
			return j.Name
		}
	}
	return "job " + strconv.FormatInt(id, 10)
}

func (d failureDetector) Detect(in model.Input) []model.Finding {
	if in.Diagnosis == nil {
		return nil
	}
	var out []model.Finding
	for _, fl := range in.Diagnosis.Failures {
		if !d.match(fl) {
			continue
		}
		if len(out) >= maxFailureFindings {
			break
		}
		out = append(out, d.finding(in, fl))
	}
	return out
}

func (d failureDetector) finding(in model.Input, fl model.Failure) model.Finding {
	job := jobName(in, fl.JobID)
	f := newFinding(in, d.id, job+"/"+fl.ID, fl.Title, d.severity, "high")
	f.JobID, f.Step = fl.JobID, fl.StepNumber
	f.Happened = failureStory(fl)
	f.Vs = "read from the log of the job"
	if fl.Flaky {
		f.Vs = "it passed when the same commit ran again"
	}
	if fl.LogLine > 0 {
		f.Evidence["log_line"] = metric(float64(fl.LogLine), "count")
	}
	if fl.Line > 0 {
		f.Evidence["line"] = metric(float64(fl.Line), "count")
	}
	f.Evidence["excerpt_lines"] = metric(float64(len(fl.Excerpt)), "count")
	f.Action = model.Action{Kind: "fix_failure", Text: failureAdvice(fl), Params: map[string]any{"failure_id": fl.ID, "tool": fl.Tool}}
	f.Untrusted = map[string]string{"job": job, "message": fl.Message}
	if fl.Test != "" {
		f.Untrusted["test"] = fl.Test
	}
	if fl.File != "" {
		f.Untrusted["file"] = fl.File
	}
	return f
}

func failureStory(f model.Failure) string {
	if f.Flaky {
		return "It failed, and then passed when the same commit ran again."
	}
	switch f.Kind {
	case model.FailTest:
		return "A test failed, and with it its job."
	case model.FailLint:
		return "A check of the code found something to correct."
	case model.FailBuild:
		return "The code could not be built."
	case model.FailInfra:
		return "The machine or its connection failed, not the code."
	case model.FailDependency:
		return "Something the job needs was missing: a download failed, a program is not installed, or versions do not fit together."
	case model.FailPermission:
		return "The job was not allowed to do something it needs."
	}
	return "The job ended here."
}

func failureAdvice(f model.Failure) string {
	if f.Flaky {
		return "Repeat the test until it fails, then correct the timing or the order it depends on. The hint of the failure has the command."
	}
	switch f.Kind {
	case model.FailTest:
		return "Run the failing test alone, then correct the code or the test. The hint of the failure has the command."
	case model.FailLint:
		return "Run the same check on your own machine and correct what it names. The hint of the failure has the command."
	case model.FailBuild:
		return "Build on your own machine and correct the first error. The later ones often follow from it."
	case model.FailInfra:
		return "Run the job again. If it fails the same way, look at the memory and the disk of its machine."
	case model.FailDependency:
		return "Run the job again if the network failed. Otherwise install the program in an earlier step, or correct the version or the lock file."
	case model.FailPermission:
		return "Give the job the missing permission or secret, then run it again."
	}
	return "Open the failure and follow its hint."
}

func kindIs(kind string) func(model.Failure) bool {
	return func(f model.Failure) bool { return f.Kind == kind && !f.Flaky && !f.Quarantined }
}

type deliveryDetector struct {
	id       string
	severity string
	kinds    []string
}

func (d deliveryDetector) ID() string { return d.id }

func (deliveryDetector) Needs() []string { return nil }

func (d deliveryDetector) Detect(in model.Input) []model.Finding {
	if in.Diagnosis == nil {
		return nil
	}
	var out []model.Finding
	for _, kind := range d.kinds {
		issues := slices.DeleteFunc(slices.Clone(in.Diagnosis.Delivery), func(di model.DeliveryIssue) bool { return di.Kind != kind })
		if len(issues) > 0 {
			out = append(out, d.finding(in, issues))
		}
	}
	return out
}

func (d deliveryDetector) finding(in model.Input, issues []model.DeliveryIssue) model.Finding {
	conf, details := "high", make([]string, 0, maxDetails)
	var since float64
	for _, di := range issues {
		if di.Inferred {
			conf = "medium"
		}
		if len(details) < maxDetails {
			details = append(details, di.Detail)
		}
		since = max(since, Clock(in).Sub(di.At).Seconds())
	}
	kind := issues[0].Kind
	title, said, advice := deliveryWords(kind, len(issues), len(in.Run.Jobs), since)
	f := newFinding(in, d.id, kind, title, d.severity, conf)
	f.Happened = said
	f.Vs = "what GitHub sends to Mitoshi and starts for a commit"
	f.Evidence["times"] = metric(float64(len(issues)), "count")
	f.Action = model.Action{Kind: "fix_delivery", Text: advice}
	f.Untrusted = map[string]string{"detail": strings.Join(details, "; ")}
	return f
}

func deliveryWords(kind string, n, jobs int, since float64) (title, said, advice string) {
	switch kind {
	case model.DeliveryWebhookFailed:
		title = "GitHub could not deliver an event"
		if n > 1 {
			title = "GitHub could not deliver " + itoa(n) + " events"
		}
		return title, "Runs or changes may be missing on these pages until they are read again.",
			"Look at the deliveries of the GitHub App, see what this server answered, and send the event again once it works."
	case model.DeliveryWebhookMissing:
		title = "An event started no run"
		if n > 1 {
			title = itoa(n) + " events started no run"
		}
		return title, "GitHub announced the checks of a commit, and no run came.",
			"Look whether the workflow file is valid and starts on this event, then at the webhook of the repository or the App."
	}
	stands, advice := "The job stands still until a machine takes it.", "Add machines, or start fewer jobs at once."
	if kind == model.DeliveryRunnerOffline {
		stands, advice = "It may only run on machines of your own, and each of them is offline or busy.", "Start one of these machines again, or name another one in the workflow (runs-on)."
	}
	switch {
	case jobs == 0:
		return "This run waited " + dur(since) + " to start", "GitHub has not made its jobs yet.", advice
	case n > 1:
		return itoa(n) + " jobs waited up to " + dur(since) + " for a machine", stands, advice
	}
	return "No machine took a job for " + dur(since), stands, advice
}

func failureDetectors() []model.Detector {
	return []model.Detector{
		failureDetector{"FAIL001", model.SeverityHigh, kindIs(model.FailTest)},
		failureDetector{"FAIL002", model.SeverityMedium, kindIs(model.FailLint)},
		failureDetector{"FAIL003", model.SeverityHigh, kindIs(model.FailBuild)},
		failureDetector{"FAIL004", model.SeverityMedium, kindIs(model.FailInfra)},
		failureDetector{"FAIL005", model.SeverityMedium, kindIs(model.FailDependency)},
		failureDetector{"FAIL006", model.SeverityHigh, kindIs(model.FailPermission)},
		failureDetector{"FAIL007", model.SeverityMedium, func(f model.Failure) bool { return f.Flaky && !f.Quarantined && f.Kind != model.FailGate }},
		deliveryDetector{"OPS001", model.SeverityHigh, []string{model.DeliveryWebhookFailed, model.DeliveryWebhookMissing}},
		deliveryDetector{"OPS002", model.SeverityMedium, []string{model.DeliveryQueuedTooLong, model.DeliveryRunnerOffline}},
	}
}

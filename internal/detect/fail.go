package detect

import (
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxFailureFindings = 25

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
	f.Vs = "diagnosed from the job log"
	if fl.Flaky {
		f.Vs = "passed on a re-run of the same commit"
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

func failureAdvice(f model.Failure) string {
	if f.Flaky {
		return "Reproduce the failure by repeating the test, fix the race or timing it exposes, and track a quarantine with an issue; the hint of the failure has the command."
	}
	switch f.Kind {
	case model.FailTest:
		return "Reproduce the failing test alone and fix the code or the test; the hint of the failure has the command."
	case model.FailLint:
		return "Run the linter locally and fix the reported issue; the hint of the failure has the command."
	case model.FailBuild:
		return "Reproduce the build error locally and fix the first error; later ones are often consequences."
	case model.FailInfra:
		return "Rerun the job; if it repeats, check runner memory, disk and availability in the sampler view."
	case model.FailDependency:
		return "Rerun the job for a network error; for a resolution error fix the version or the lockfile."
	case model.FailPermission:
		return "Grant the missing permission or credential to the job, then rerun it."
	}
	return "Open the failure in the diagnosis view and follow its hint."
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
	for _, di := range in.Diagnosis.Delivery {
		matched := false
		for _, k := range d.kinds {
			matched = matched || k == di.Kind
		}
		if !matched || len(out) >= maxFailureFindings {
			continue
		}
		conf := "high"
		if di.Inferred {
			conf = "medium"
		}
		f := newFinding(in, d.id, di.Kind+"/"+di.At.UTC().Format("20060102T150405"), strings.ReplaceAll(di.Kind, "_", " "), d.severity, conf)
		f.Vs = "delivery between GitHub and this tool"
		f.Action = model.Action{Kind: "fix_delivery", Text: deliveryAdvice(di.Kind)}
		f.Untrusted = map[string]string{"detail": di.Detail}
		out = append(out, f)
	}
	return out
}

func deliveryAdvice(kind string) string {
	switch kind {
	case model.DeliveryWebhookFailed:
		return "Open the webhook deliveries of the GitHub App, check the response of this delivery and redeliver it once the receiver is healthy."
	case model.DeliveryWebhookMissing:
		return "Check that the workflow file is valid and its trigger matches the event; then check the webhook configuration of the repository or App."
	case model.DeliveryRunnerOffline:
		return "Bring a runner with the job labels online, or fix the runs-on labels of the job."
	}
	return "Check runner capacity and concurrency limits: the job waited for a runner far longer than usual."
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

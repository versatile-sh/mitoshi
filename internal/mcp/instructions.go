package mcp

import "strings"

var guide = []struct{ tool, text string }{
	{"get_diagnosis", "Why a run failed: get_diagnosis gives the cause, the file and line, and the lines of the log."},
	{"get_fix_prompt", "To repair it: get_fix_prompt gives the failures, the findings and the workflow file in one text."},
	{"list_runs", "To find a run: list_runs, with status failure for the failed ones. Take the url of a row to the other tools."},
	{"get_findings", "What is slow, wasteful or at risk in a run: get_findings."},
	{"get_run", "Jobs and steps with their times: get_run. For all steps of one job give it job as well."},
	{"compare_runs", "What a change did to the times: compare_runs."},
	{"get_e2e_comparison", "What a pull request did to its tests: get_e2e_comparison."},
	{"get_insights", "What costs most over days, for one repository or all: get_insights."},
	{"search_logs", "Lines in the logs that were read: search_logs."},
}

func (t *toolbox) instructions() string {
	has := map[string]bool{}
	for _, e := range t.entries {
		has[e.info.Name] = true
	}
	said := []string{"Mitoshi reads the runs of GitHub Actions and says why they failed, where the time goes and what to change. Every tool only reads."}
	for _, g := range guide {
		if has[g.tool] {
			said = append(said, g.text)
		}
	}
	if _, ok := t.b.(Locator); ok {
		said = append(said, "Without url these tools take the newest run of the branch that is checked out here; the answer says which run it is.")
	}
	return strings.Join(append(said, "A name that ends in _s is a time in seconds.", UntrustedNotice), "\n")
}

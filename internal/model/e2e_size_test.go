package model

import "testing"

func TestTheSummaryCountsFilesAndNamesAPartialReport(t *testing.T) {
	t.Parallel()
	run := E2ERun{Framework: E2EPlaywright, Specs: []E2ESpec{{Path: "a", Project: "chromium"}, {Path: "a", Project: "firefox"}, {Path: "b", Project: "firefox"}}}
	if s := (E2ERecord{}).Summary(run); s.Specs != 2 || s.Partial {
		t.Errorf("a file under two projects is one file and the report is whole: %+v", s)
	}
	note := func(framework string) E2ERecord {
		return E2ERecord{Coverage: []CoverageNote{{Reason: SkipOnlyFailures, Framework: framework}}}
	}
	if !note(E2EPlaywright).Summary(run).Partial || note(E2ECypress).Summary(run).Partial {
		t.Error("a report of failures only is partial, and only for its own tool")
	}
	run.Shards = &E2EShards{Total: 2, Reported: []int{1}, Missing: []int{2}}
	if !(E2ERecord{}).Summary(run).Partial {
		t.Error("a missing shard leaves tests out")
	}
}

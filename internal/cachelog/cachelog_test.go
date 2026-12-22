package cachelog

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type line struct {
	ms   int
	text string
}

func logOf(lines ...line) model.JobLog {
	var b strings.Builder
	start := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	for _, l := range lines {
		b.WriteString(start.Add(time.Duration(l.ms) * time.Millisecond).Format("2006-01-02T15:04:05.0000000Z"))
		b.WriteString(" " + l.text + "\n")
	}
	return model.JobLog{Text: b.String()}
}

func stepsOf(names ...string) []model.Step {
	out := make([]model.Step, len(names))
	for i, n := range names {
		out[i] = model.Step{Number: i + 1, Name: n, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}
	}
	return out
}

func one(t *testing.T, step string, lines ...line) Use {
	t.Helper()
	uses := Read(logOf(append([]line{{0, "Current runner version"}}, lines...)...), stepsOf("Set up job", step))
	if len(uses) != 1 {
		t.Fatalf("uses = %+v, want one", uses)
	}
	if uses[0].Step != 2 || uses[0].Name != step {
		t.Fatalf("use is of step %d %q, want 2 %q", uses[0].Step, uses[0].Name, step)
	}
	return uses[0]
}

func header(ms int, action string, inputs ...string) []line {
	out := []line{{ms, "##[group]Run " + action}, {ms, "with:"}}
	for _, in := range inputs {
		out = append(out, line{ms, "  " + in})
	}
	return append(out, line{ms, "##[endgroup]"})
}

func num(p *int64) string {
	if p == nil {
		return "unknown"
	}
	return strconv.FormatInt(*p, 10)
}

func TestARestoreSaysItsKeyItsSizeAndItsTime(t *testing.T) {
	cache := header(1000, "actions/cache@v4", "path: node_modules", "key: npm-linux-abc", "restore-keys: npm-linux-")
	for name, c := range map[string]struct {
		lines  []line
		result Result
		key    string
		size   string
		ms     string
	}{
		"the key asked for": {append(slices.Clip(cache), line{1400, "Cache hit for: npm-linux-abc"}, line{2000, "Received 100 of 5000 (2.0%), 1.0 MBs/sec"}, line{2500, "Cache Size: ~0 MB (5000 B)"}, line{3000, "Cache restored successfully"}, line{3100, "Cache restored from key: npm-linux-abc"}), Exact, "npm-linux-abc", "5000", "2100"},
		"a restore key":     {append(slices.Clip(cache), line{1400, "Cache hit for restore-key: npm-linux-old"}, line{2500, "Cache Size: ~0 MB (4000 B)"}, line{3000, "Cache restored successfully"}, line{3500, "Cache restored from key: npm-linux-old"}), Partial, "npm-linux-old", "4000", "2500"},
		"an older action, the same key in another case": {append(slices.Clip(cache), line{2500, "Cache Size: ~0 MB (4000 B)"}, line{3000, "Cache restored successfully"}, line{3500, "Cache restored from key: NPM-linux-abc"}), Exact, "NPM-linux-abc", "4000", "2500"},
		"an older action, another key":                  {append(slices.Clip(cache), line{3500, "Cache restored from key: npm-linux-old"}), Partial, "npm-linux-old", "unknown", "2500"},
		"nothing found":                                 {append(slices.Clip(cache), line{1300, "Cache not found for input keys: npm-linux-abc, npm-linux-"}), Missed, "npm-linux-abc", "unknown", "300"},
		"nothing found, and the job stops":              {append(slices.Clip(cache), line{1300, "##[error]Failed to restore cache entry. Exiting as fail-on-cache-miss is set. Input key: npm-linux-abc"}), Missed, "npm-linux-abc", "unknown", "300"},
		"a restore that broke":                          {append(slices.Clip(cache), line{1300, "Cache hit for: npm-linux-abc"}, line{1500, "Received 100 of 5000 (2.0%), 1.0 MBs/sec"}, line{9000, "##[warning]Failed to restore: The operation was aborted"}, line{9100, "Cache not found for input keys: npm-linux-abc"}), NotRestored, "npm-linux-abc", "unknown", "unknown"},
		"only a look":                                   {append(slices.Clip(cache), line{1400, "Cache hit for: npm-linux-abc"}, line{1400, "Lookup only - skipping download"}, line{1500, "Cache found and can be restored from key: npm-linux-abc"}), Exact, "npm-linux-abc", "unknown", "500"},
	} {
		t.Run(name, func(t *testing.T) {
			u := one(t, "Cache modules", c.lines...)
			if u.Result != c.result || u.Key != c.key || num(u.SizeBytes) != c.size || num(u.MS) != c.ms || u.Action != "actions/cache" {
				t.Errorf("got %s %q size %s ms %s of %q; want %s %q size %s ms %s", u.Result, u.Key, num(u.SizeBytes), num(u.MS), u.Action, c.result, c.key, c.size, c.ms)
			}
		})
	}
}

func TestTheCacheInsideASetupActionIsTimedWithoutTheRestOfTheStep(t *testing.T) {
	u := one(t, "Run actions/setup-go@v6", append(header(0, "actions/setup-go@v6", "go-version: 1.27"),
		line{100, "Found in cache @ /opt/hostedtoolcache/go/1.27.5/x64"}, line{8000, "Cache hit for: setup-go-Linux-x64-abc"},
		line{9000, "Cache Size: ~1 MB (1048576 B)"}, line{9500, "Cache restored successfully"}, line{9600, "Cache restored from key: setup-go-Linux-x64-abc"})...)
	if u.Result != Exact || num(u.MS) != "1600" || u.Action != "actions/setup-go" {
		t.Errorf("got %s in %s ms of %q", u.Result, num(u.MS), u.Action)
	}
	for _, text := range []string{"Cache is not found", "npm cache is not found", "pnpm cache is not found", "No cache found."} {
		if m := one(t, "Set up", append(header(0, "actions/setup-node@v6", "cache: npm"), line{50, text})...); m.Result != Missed || m.MS != nil || m.Key != "" {
			t.Errorf("%q: got %+v", text, m)
		}
	}
	if u := one(t, "Set up", append(header(0, "actions/setup-java@v5"), line{50, "Cache restored from key: setup-java-1"})...); u.Result != Restored {
		t.Errorf("without a key to compare the result is %s, want restored", u.Result)
	}
}

func TestASaveSaysWhetherAnythingWasSaved(t *testing.T) {
	for text, want := range map[string]Use{
		"Cache saved with key: npm-1":    {Result: Saved, Key: "npm-1"},
		"Cache saved with the key: go-1": {Result: Saved, Key: "go-1"},
		"Failed to save: Unable to reserve cache with key npm-1, another job may be creating this cache.": {Result: NotSaved, Key: "npm-1"},
		"##[warning]Failed to save: disk full":                           {Result: NotSaved},
		"Cache hit occurred on the primary key npm-1, not saving cache.": {Result: Kept, Key: "npm-1"},
	} {
		u := one(t, "Post Run actions/cache@v4", line{1000, "Post job cleanup."}, line{1500, "Sent 4000 of 4000 (100.0%), 9.0 MBs/sec"}, line{2000, text})
		if u.Result != want.Result || u.Key != want.Key || u.Action != "actions/cache" {
			t.Errorf("%q: got %s %q of %q", text, u.Result, u.Key, u.Action)
		}
		if saved := want.Result == Saved; (u.SizeBytes != nil) != saved || (u.MS != nil) != saved {
			t.Errorf("%q: size %s and time %s", text, num(u.SizeBytes), num(u.MS))
		}
	}
}

func TestEachStepOfACompositeActionKeepsItsOwnCaches(t *testing.T) {
	uses := Read(logOf(
		line{0, "Current runner version"},
		line{100, "##[group]Run ./.github/actions/setup"}, line{100, "##[endgroup]"},
		line{200, "##[start-action display=Run actions/cache@v4;id=__self.__actions_cache]"},
		line{200, "##[group]Run actions/cache@v4"}, line{200, "  key: a-1"}, line{200, "##[endgroup]"},
		line{700, "Cache hit for: a-1"}, line{900, "Cache restored from key: a-1"},
		line{900, "##[end-action id=__self.__actions_cache;outcome=success]"},
		line{950, "##[start-action display=Install;id=__self.__run]"},
		line{950, "##[group]Run npm ci"}, line{950, "##[endgroup]"}, line{960, "Cache hit for: printed by a script"},
		line{990, "##[end-action id=__self.__run;outcome=success]"},
		line{1000, "##[group]Run make"}, line{1000, "##[endgroup]"}, line{1100, "Cache restored from key: printed by a script"},
		line{2000, "Post job cleanup."},
		line{2001, "##[start-action display=Run actions/cache@v4;id=x.__actions_cache]"},
		line{2002, "Post job cleanup."}, line{2500, "Cache Size: ~0 MB (77 B)"}, line{2600, "Cache saved with key: a-2"},
	), stepsOf("Set up job", "Run ./.github/actions/setup", "Build", "Post Run ./.github/actions/setup"))
	if len(uses) != 2 {
		t.Fatalf("uses = %+v, want the restore and the save, and nothing a script printed", uses)
	}
	if u := uses[0]; u.Step != 2 || u.Result != Exact || u.Action != "actions/cache" || num(u.MS) != "700" {
		t.Errorf("restore = %+v in %s ms", u, num(u.MS))
	}
	if u := uses[1]; u.Step != 4 || u.Result != Saved || u.Key != "a-2" || num(u.SizeBytes) != "77" || num(u.MS) != "598" {
		t.Errorf("save = %+v in %s ms", u, num(u.MS))
	}
}

func TestAHostileLogStaysSmallAndNeverGuesses(t *testing.T) {
	lines := []line{{0, "##[group]Run actions/cache@v4"}, {0, "##[endgroup]"}}
	for range 500 {
		lines = append(lines, line{10, "Cache saved with key: \x1b[31m" + strings.Repeat("é", 4000) + "\x07\x00"})
	}
	uses := Read(logOf(lines...), stepsOf("Set up job"))
	if len(uses) != maxUses {
		t.Errorf("%d uses, want at most %d", len(uses), maxUses)
	}
	if k := uses[0].Key; len(k) > maxKey || strings.ContainsAny(k, "\x00\x07\x1b") || !strings.HasPrefix(k, "é") {
		t.Errorf("key of %d bytes %q", len(k), k[:12])
	}
	for name, log := range map[string]model.JobLog{
		"no log":          {},
		"no stamp":        {Text: "##[group]Run actions/cache@v4\n##[endgroup]\nCache Size: ~9 MB (99999999999999999999 B)\nplain\n"},
		"without a head":  {Text: "Cache restored from key: a\n", SkippedLines: 9, Truncated: true},
		"only the prefix": {Text: "2026-12-18T10:00:00.0000000Z Cache restored from key: \n"},
	} {
		if got := Read(log, stepsOf("Set up job")); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := Read(model.JobLog{Text: "##[group]Run actions/cache@v4\n##[endgroup]\nCache restored from key: a\n"}, stepsOf("x")); len(got) != 1 || got[0].MS != nil {
		t.Errorf("a log without times: %+v", got)
	}
}

func FuzzRead(f *testing.F) {
	f.Add("##[group]Run actions/cache@v4\n  key: a\n##[endgroup]\nCache hit for: a\nCache restored from key: a\n")
	f.Add("Post job cleanup.\nCache saved with key: a\n")
	f.Fuzz(func(t *testing.T, text string) {
		for _, u := range Read(model.JobLog{Text: text}, stepsOf("a", "b", "c")) {
			if u.Result == "" || len(u.Key) > maxKey || (u.MS != nil && *u.MS < 0) || (u.SizeBytes != nil && *u.SizeBytes < 0) {
				t.Fatalf("%+v", u)
			}
		}
	})
}

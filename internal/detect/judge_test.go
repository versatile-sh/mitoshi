package detect

import (
	"math/bits"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func everyPick(series []float64) float64 {
	n := len(series)
	obs := mean(series[n-regTestRecent:]) - mean(series[:n-regTestRecent])
	total, hits := 0, 0
	for mask := 0; mask < 1<<n; mask++ {
		if bits.OnesCount(uint(mask)) != regTestRecent {
			continue
		}
		var recent, rest float64
		for i, v := range series {
			if mask>>i&1 == 1 {
				recent += v
			} else {
				rest += v
			}
		}
		total++
		if recent/regTestRecent-rest/float64(n-regTestRecent) >= obs-1e-9 {
			hits++
		}
	}
	return float64(hits) / float64(total)
}

func TestTheFastPermutationTestSaysWhatTheSlowOneSays(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 200 {
		series := make([]float64, regTestHistory)
		for j := range series {
			switch i % 4 {
			case 0:
				series[j] = float64(rng.IntN(4000))
			case 1:
				series[j] = float64(rng.IntN(3))
			case 2:
				series[j] = float64(rng.IntN(90_000_000)) / 1000
			default:
				series[j] = 60 + 5*rng.NormFloat64()
			}
		}
		if got, want := permutationP(series), everyPick(series); got != want {
			t.Fatalf("p of %v is %v, want %v", series, got, want)
		}
	}
}

func BenchmarkPermutationP(b *testing.B) {
	series := []float64{61, 60, 62, 59, 61, 60, 63, 58, 61, 60, 70, 71, 69, 72, 70}
	for b.Loop() {
		permutationP(series)
	}
}

func TestADescriptionAndAFailedProgramAreNotFlags(t *testing.T) {
	t.Parallel()
	program, err := NewExternal("EXT:x", "/bin/true", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		f    model.Finding
		want bool
	}{
		"path":    {model.Finding{Detector: "PAR002", Severity: model.SeverityInfo}, false},
		"cost":    {model.Finding{Detector: "CST001", Severity: model.SeverityInfo}, false},
		"budget":  {model.Finding{Detector: "CST001", Severity: model.SeverityMedium}, true},
		"step":    {model.Finding{Detector: "PAR004", Severity: model.SeverityInfo}, true},
		"program": {program.Failed(model.Input{}, "it did not answer")[0], false},
	} {
		if got := Flags(c.f); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if Repeats(program) || Repeats(vtcHints{}) || !Repeats(shardImbalance{}) {
		t.Error("only a detector that reads jobs, samples and history can judge a stored run again")
	}
}

func TestAJudgeSaysNothingAboutARunThatLacksWhatItNeeds(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	end := at.Add(10 * time.Minute)
	run := func(id int64) model.Run {
		return model.Run{
			RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at,
			Jobs: []model.Job{{ID: id * 10, Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &at, CompletedAt: &end}},
		}
	}
	in := model.Input{Run: run(9), Now: end}
	for range 4 {
		in.History = append(in.History, run(int64(len(in.History)+1)))
	}
	if _, ok := Judge(in, regression{}); ok {
		t.Error("four earlier runs are not enough to compare with")
	}
	in.History = append(in.History, run(5))
	if fs, ok := Judge(in, regression{}); !ok || len(fs) != 0 {
		t.Errorf("five earlier runs = %v, %v", fs, ok)
	}
	if _, ok := Judge(in, underusedRunner{}); ok {
		t.Error("a run without samples was judged by its CPU")
	}
	if fs, ok := Judge(in, criticalPath{}); !ok || len(fs) != 0 {
		t.Errorf("the path of a run is not a flag: %v, %v", fs, ok)
	}
}

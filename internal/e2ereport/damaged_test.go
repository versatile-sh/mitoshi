package e2ereport

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func damage(r *rand.Rand, in string) string {
	b := []byte(in)
	for range 1 + r.IntN(6) {
		i, j := r.IntN(len(b)), r.IntN(len(b))
		if i > j {
			i, j = j, i
		}
		switch r.IntN(4) {
		case 0:
			b[i] = byte(r.Uint32())
		case 1:
			b[i] = `{}[]",:\0-9`[r.IntN(11)]
		case 2:
			b = append(b[:i:i], b[j:]...)
		case 3:
			b = append(b[:j:j], b[i:]...)
		}
		if len(b) == 0 {
			b = []byte("x")
		}
	}
	return string(b)
}

func TestDecodersSurviveDamagedReports(t *testing.T) {
	t.Parallel()
	seeds := []string{strings.ReplaceAll(sampleBlob(t), strings.Repeat("A", 300000), "AA"), playwrightJSON, playwrightJUnit, cypressResult, vtcShard, golden(t, realResult)}
	r := rand.New(rand.NewPCG(1, 1))
	for n := range 2000 {
		s := damage(r, seeds[n%len(seeds)])
		at := time.Now()
		_, _ = decodeBlob(strings.NewReader(s), newRoom())
		_, _ = decodePlaywrightJSON(strings.NewReader(s), newRoom())
		_, _ = decodeJUnit(strings.NewReader(s), newRoom())
		_, _ = decodeCypress(strings.NewReader(s), newRoom())
		_, _ = decodeVTC(strings.NewReader(s), newRoom(), "a")
		if d := time.Since(at); d > 5*time.Second {
			t.Fatalf("a damaged report of %d bytes took %s", len(s), d)
		}
	}
}

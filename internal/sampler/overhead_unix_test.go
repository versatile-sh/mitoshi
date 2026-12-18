//go:build unix

package sampler

import "testing"

func TestSelfOverheadReportsOwnUsage(t *testing.T) {
	t.Parallel()
	o := selfOverhead()
	if o == nil || o.CPUS < 0 || o.RSSPeak < 1<<20 {
		t.Fatalf("overhead = %+v", o)
	}
}

package sampler

import "testing"

func TestParseProcIO(t *testing.T) {
	t.Parallel()
	got, ok := parseProcIO([]byte("rchar: 10\nwchar: 20\nsyscr: 1\nsyscw: 2\nread_bytes: 4096\nwrite_bytes: 8192\ncancelled_write_bytes: 0\n"))
	if !ok || got.read != 4096 || got.write != 8192 {
		t.Fatalf("got %+v %v", got, ok)
	}
	for _, bad := range []string{"", "read_bytes: 1\n", "read_bytes: x\nwrite_bytes: 2\n"} {
		if _, ok := parseProcIO([]byte(bad)); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"iter"
	"strings"
	"testing"
	"time"
)

func TestValidKey(t *testing.T) {
	t.Parallel()
	good := []string{"a", "t/o/logs/" + strings.Repeat("a", 64), "t/o.x/k_1/v-2=3"}
	bad := []string{"", "/a", "a/", "a//b", ".", "..", "a/../b", "a/./b", "a\\b", "a b", "a\x00", strings.Repeat("a", maxKeyLen+1)}
	for _, k := range good {
		if err := ValidKey(k); err != nil {
			t.Errorf("ValidKey(%q) = %v", k, err)
		}
	}
	for _, k := range bad {
		if !errors.Is(ValidKey(k), ErrInvalidKey) {
			t.Errorf("ValidKey(%q) accepted", k)
		}
	}
}

func TestKeyForIsTenantScopedAndContentAddressed(t *testing.T) {
	t.Parallel()
	var sum [32]byte
	sum[0] = 0xab
	k, err := KeyFor("acme", "logs", sum)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(k, "t/acme/logs/ab") || len(k) != len("t/acme/logs/")+64 {
		t.Fatalf("key %q", k)
	}
	if err := ValidKey(k); err != nil {
		t.Fatal(err)
	}
	if tenant, ok := TenantOf(k); !ok || tenant != "acme" {
		t.Fatalf("TenantOf = %q, %v", tenant, ok)
	}
	other, _ := KeyFor("other", "logs", sum)
	if other == k {
		t.Fatal("two tenants share a key")
	}
	for _, c := range [][2]string{{"", "logs"}, {"A", "logs"}, {"a/b", "logs"}, {"acme", ""}, {"acme", "L"}, {"acme", "a/b"}, {"..", "logs"}} {
		if _, err := KeyFor(c[0], c[1], sum); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("KeyFor(%q,%q) accepted", c[0], c[1])
		}
	}
	for _, key := range []string{"x/acme/logs/a", "t/acme", "t//logs/a", "t/A/logs/a"} {
		if _, ok := TenantOf(key); ok {
			t.Errorf("TenantOf(%q) accepted", key)
		}
	}
}

func TestClampRange(t *testing.T) {
	t.Parallel()
	cases := []struct {
		rg      Range
		size    int64
		off, n  int64
		wantErr bool
	}{
		{Range{}, 10, 0, 10, false},
		{Range{}, 0, 0, 0, false},
		{Range{Off: 2, Len: 3}, 10, 2, 3, false},
		{Range{Off: 8, Len: 5}, 10, 8, 2, false},
		{Range{Off: 4}, 10, 4, 6, false},
		{Range{Off: 10}, 10, 0, 0, true},
		{Range{Off: 1}, 0, 0, 0, true},
		{Range{Off: -1}, 10, 0, 0, true},
		{Range{Len: -1}, 10, 0, 0, true},
	}
	for _, c := range cases {
		off, n, err := ClampRange(c.rg, c.size)
		if (err != nil) != c.wantErr || (!c.wantErr && (off != c.off || n != c.n)) {
			t.Errorf("ClampRange(%+v, %d) = %d, %d, %v", c.rg, c.size, off, n, err)
		}
	}
}

type fakeMeter struct {
	ops   map[string]int
	bytes map[string]int64
}

func (f *fakeMeter) Op(op, result string)      { f.ops[op+"/"+result]++ }
func (f *fakeMeter) Bytes(dir string, n int64) { f.bytes[dir] += n }

type memStore struct{ data map[string][]byte }

func (m *memStore) Put(_ context.Context, key string, r io.Reader, _ PutOptions) (Info, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return Info{}, err
	}
	m.data[key] = b
	return Info{Key: key, Size: int64(len(b))}, nil
}

func (m *memStore) Get(_ context.Context, key string, _ Range) (io.ReadCloser, Info, error) {
	b, ok := m.data[key]
	if !ok {
		return nil, Info{}, ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(b)), Info{Key: key, Size: int64(len(b))}, nil
}

func (m *memStore) Head(_ context.Context, key string) (Info, error) {
	b, ok := m.data[key]
	if !ok {
		return Info{}, ErrNotFound
	}
	return Info{Key: key, Size: int64(len(b))}, nil
}

func (m *memStore) Delete(_ context.Context, key string) error { delete(m.data, key); return nil }

func (m *memStore) List(_ context.Context, prefix string) iter.Seq2[Info, error] {
	return func(yield func(Info, error) bool) {
		for k, b := range m.data {
			if strings.HasPrefix(k, prefix) && !yield(Info{Key: k, Size: int64(len(b))}, nil) {
				return
			}
		}
	}
}

func (m *memStore) Presign(context.Context, string, time.Duration, PresignOptions) (string, error) {
	return "", ErrUnsupported
}

func TestMeteredCountsOperationsAndBytes(t *testing.T) {
	t.Parallel()
	m := &fakeMeter{ops: map[string]int{}, bytes: map[string]int64{}}
	s := Metered(&memStore{data: map[string][]byte{}}, m)
	ctx := context.Background()
	if _, err := s.Put(ctx, "t/o/k/a", strings.NewReader("12345"), PutOptions{}); err != nil {
		t.Fatal(err)
	}
	rc, _, err := s.Get(ctx, "t/o/k/a", Range{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, rc); err != nil {
		t.Fatal(err)
	}
	_ = rc.Close()
	if _, _, err := s.Get(ctx, "t/o/k/none", Range{}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.Head(ctx, "t/o/k/a"); err != nil {
		t.Fatal(err)
	}
	for range s.List(ctx, "t/") {
	}
	if err := s.Delete(ctx, "t/o/k/a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Presign(ctx, "t/o/k/a", time.Minute, PresignOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	want := map[string]int{"put/ok": 1, "get/ok": 1, "get/not_found": 1, "head/ok": 1, "list/ok": 1, "delete/ok": 1, "presign/error": 1}
	for k, n := range want {
		if m.ops[k] != n {
			t.Errorf("ops[%s] = %d, want %d (all: %v)", k, m.ops[k], n, m.ops)
		}
	}
	if m.bytes["in"] != 5 || m.bytes["out"] != 5 {
		t.Errorf("bytes = %v", m.bytes)
	}
}

func TestCountersWriteBothFamilies(t *testing.T) {
	t.Parallel()
	c := NewCounters()
	c.Op("put", ResultOK)
	c.Op("put", ResultOK)
	c.Op("get", ResultNotFound)
	c.Bytes("in", 7)
	c.Bytes("out", 3)
	var b strings.Builder
	c.WriteProm(&b)
	out := b.String()
	for _, want := range []string{
		`mitoshi_blob_ops_total{op="get",result="not_found"} 1`,
		`mitoshi_blob_ops_total{op="put",result="ok"} 2`,
		`mitoshi_blob_bytes_total{dir="in"} 7`,
		`mitoshi_blob_bytes_total{dir="out"} 3`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

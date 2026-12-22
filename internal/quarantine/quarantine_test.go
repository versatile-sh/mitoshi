package quarantine

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var now = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

func written(t *testing.T, format string, entries ...model.QuarantineEntry) (string, int) {
	t.Helper()
	var b bytes.Buffer
	leftOut, err := Write(&b, format, entries, now)
	if err != nil {
		t.Fatalf("%s: %v", format, err)
	}
	return b.String(), leftOut
}

func TestEachRunnerGetsItsOwnTestsInItsOwnForm(t *testing.T) {
	t.Parallel()
	over := now.Add(-time.Hour)
	all := []model.QuarantineEntry{
		{Stack: "go", Suite: "example.com/shop", Name: "TestPay/a|b_(c)"},
		{Stack: "go", Suite: "example.com/shop", Name: "TestCart"},
		{Stack: "go", Suite: "example.com/shop/other", Name: "TestCart"},
		{Stack: "go", Suite: "example.com/shop", Name: "TestOver", Until: &over},
		{Stack: "playwright", Suite: "tests/cart.spec.ts", Name: "cart › adds (one) item"},
		{Stack: "jest", Suite: "src/cart.test.js", Name: "cart › adds (one) item"},
		{Stack: "vitest", Suite: "src/cart.test.ts", Name: "cart › discount › is a+b"},
		{Stack: "pytest", Suite: "tests/test_cart.py", Name: "TestCart › test_total[a-1]"},
		{Stack: "pytest", Suite: "tests.test_pay.TestPay", Name: "test_card"},
		{Stack: "pytest", Suite: "test_pay", Name: "test_card", File: "tests/unit/test_pay.py"},
		{Stack: "rust", Suite: "shop::cart", Name: "cart::adds"},
		{Stack: "dotnet", Suite: "Shop.CartTests", Name: "Shop.CartTests.Adds(a: 1)"},
		{Stack: "dotnet", Suite: "Shop.CartTests", Name: "Pays"},
		{Stack: "java", Suite: "shop.CartTest", Name: "adds(int)[1]"},
		{Stack: "java", Suite: "shop.CartTest", Name: "a name, with a comma"},
	}
	for format, want := range map[string]string{
		"go":         `^TestPay$/^a\|b_\(c\)$|^TestCart$`,
		"playwright": `tests/cart\.spec\.ts cart adds \(one\) item(?= @|$)`,
		"jest":       `^(?!(?:cart adds \(one\) item)$)`,
		"vitest":     `^(?!(?:cart(?: > | )discount(?: > | )is a\+b)$)`,
		"pytest":     "--deselect=tests/test_cart.py::TestCart::test_total[a-1]\n--deselect=tests/test_pay.py::TestPay::test_card\n--deselect=tests/unit/test_pay.py::test_card",
		"cargo":      "--exact\n--skip=cart::adds",
		"nextest":    "not ((binary_id(=shop::cart) & test(=cart::adds)))",
		"dotnet":     "FullyQualifiedName!=Shop.CartTests.Adds&FullyQualifiedName!=Shop.CartTests.Pays",
		"maven":      "!shop.CartTest#adds",
	} {
		if got, _ := written(t, format, all...); got != want+"\n" {
			t.Errorf("%s:\n got %q\nwant %q", format, got, want+"\n")
		}
	}
	unknown, _ := written(t, "go", model.QuarantineEntry{Suite: "example.com/shop", Name: "TestOld"})
	if unknown != "^TestOld$\n" {
		t.Errorf("a test whose stack nobody told = %q", unknown)
	}
}

func TestAnEmptyListSkipsNothing(t *testing.T) {
	t.Parallel()
	for format, want := range map[string]string{
		"go": "", "playwright": "(?!)\n", "jest": ".*\n", "vitest": ".*\n", "pytest": "", "cargo": "", "nextest": "all()\n",
		"dotnet": "FullyQualifiedName!=none\n", "maven": "!none\n", "table": "No test is in quarantine.\n", "json": "{\n  \"quarantined\": []\n}\n",
	} {
		if got, _ := written(t, format); got != want {
			t.Errorf("%s = %q, want %q", format, got, want)
		}
	}
}

func TestANameCannotAddAnArgument(t *testing.T) {
	t.Parallel()
	hostile := []model.QuarantineEntry{
		{Suite: "a.py", Name: "x\n-pevil"}, {Suite: "a.py", Name: "x\u2028--rootdir=/"}, {Suite: "a.py", Name: "x\u0085-c=evil.ini"}, {Suite: "a\x0b.py", Name: "x"},
		{Suite: "a.py", Name: "x", File: "b\r.py"},
	}
	for _, r := range runners {
		got, leftOut := written(t, r.name, append(slices.Clone(hostile), model.QuarantineEntry{Suite: "a.py", Name: "fine"})...)
		if leftOut != len(hostile) || strings.Contains(got, "evil") || strings.Contains(got, "rootdir") {
			t.Errorf("%s left out %d and wrote %q", r.name, leftOut, got)
		}
	}
	table, _ := written(t, "table", hostile...)
	if n := strings.Count(table, "\n"); n != len(hostile)+1 || strings.ContainsAny(table, "\r\x0b\u2028\u0085") {
		t.Errorf("table = %q", table)
	}
	sheet, _ := written(t, "csv", model.QuarantineEntry{Suite: "a.py", Name: "=cmd|calc", Reason: "+1"})
	if strings.Contains(sheet, ",=cmd") || strings.Contains(sheet, ",+1") {
		t.Errorf("csv = %q", sheet)
	}
}

func TestTheListReadsBack(t *testing.T) {
	t.Parallel()
	until := now.Add(time.Hour)
	in := []model.QuarantineEntry{{Repo: "acme/shop", Suite: "s", Name: "n", Stack: "go", Reason: "a race", Actor: "alice", At: now, Until: &until}}
	text, _ := written(t, "json", in...)
	got, err := Read(strings.NewReader(text))
	if err != nil || len(got) != 1 || got[0].Name != "n" || !got[0].Until.Equal(until) || got[0].Reason != "a race" {
		t.Fatalf("%+v %v", got, err)
	}
	long, _ := json.Marshal(list{[]model.QuarantineEntry{{Name: strings.Repeat("n", maxText+1)}}})
	many, _ := json.Marshal(list{slices.Repeat([]model.QuarantineEntry{{Name: "n"}}, maxListed+1)})
	for name, bad := range map[string]string{
		"no JSON": "name", "no name": `{"quarantined":[{"suite":"s"}]}`, "a long name": string(long), "too many": string(many), "too large": strings.Repeat(" ", maxListBytes+1),
	} {
		if _, err := Read(strings.NewReader(bad)); err == nil {
			t.Errorf("%s was read", name)
		}
	}
	if _, err := Write(&bytes.Buffer{}, "yaml", nil, now); !errors.Is(err, ErrFormat) {
		t.Errorf("a format nobody knows: %v", err)
	}
}

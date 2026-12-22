package junit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type hostile struct{ head, unit, tail string }

func (h hostile) document(size int) []byte {
	n := max(1, (size-len(h.head)-len(h.tail))/len(h.unit))
	return []byte(h.head + strings.Repeat(h.unit, n) + h.tail)
}

type meter struct {
	io.Reader
	unread int
	live   uint64
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.Reader.Read(p)
	if m.unread -= n; m.unread <= 0 {
		m.unread = 256 << 10
		m.live = max(m.live, heap(true).HeapAlloc)
	}
	return n, err
}

func heap(collected bool) (s runtime.MemStats) {
	if collected {
		runtime.GC()
	}
	runtime.ReadMemStats(&s)
	return s
}

func parse(raw []byte) (cases []model.TestCase, live, total uint64, err error) {
	m := &meter{Reader: bytes.NewReader(raw)}
	before := heap(true)
	cases, err = ParseReport(m)
	return cases, max(m.live, before.HeapAlloc) - before.HeapAlloc, heap(false).TotalAlloc - before.TotalAlloc, err
}

func TestARepeatedElementNeverGrowsPastTheBudget(t *testing.T) {
	const (
		size       = 2 << 20
		liveBudget = 24 << 20
		jsonBudget = 64 << 20
	)
	jest := `{"testResults":[{"name":"/w/a.test.ts","assertionResults":[`
	for name, h := range map[string]hostile{
		"jest files":            {`{"testResults":[`, `{},`, `{}]}`},
		"jest failed files":     {`{"testResults":[`, `{"status":"failed"},`, `{}]}`},
		"jest assertions":       {jest, `{},`, `{}]}]}`},
		"jest messages":         {jest + `{"failureMessages":[`, `"",`, `""]}]}]}`},
		"jest titles":           {jest + `{"ancestorTitles":[`, `"",`, `""]}]}]}`},
		"jest lines":            {jest + `{"status":"failed","failureMessages":["`, `a\n`, `"]}]}]}`},
		"jest nested":           {`{"testResults":`, `[`, ``},
		"junit suites":          {`<testsuites>`, `<testsuite/>`, `</testsuites>`},
		"junit cases":           {`<testsuite>`, `<testcase/>`, `</testsuite>`},
		"junit failures":        {`<testsuite><testcase>`, `<failure/>`, `</testcase></testsuite>`},
		"junit attributes":      {`<testsuite `, `a="" `, `/>`},
		"junit case attributes": {`<testsuite><testcase `, `a="" `, `/></testsuite>`},
		"junit nested":          {``, `<a>`, ``},
		"junit nested in case":  {`<testsuite><testcase>`, `<a>`, ``},
		"trx results":           {`<TestRun>`, `<UnitTestResult/>`, `</TestRun>`},
		"trx units":             {`<TestRun>`, `<UnitTest/>`, `</TestRun>`},
		"trx attributes":        {`<TestRun><UnitTestResult `, `a="" `, `/></TestRun>`},
		"trx nested":            {`<TestRun><UnitTestResult>`, `<a>`, ``},
		"trx lines":             {`<TestRun><UnitTestResult outcome="Failed"><Output><ErrorInfo><Message>`, "a\n", `</Message></ErrorInfo></Output></UnitTestResult></TestRun>`},
		"tap points":            {"TAP version 13\n", "ok 1\n", ""},
		"tap yaml":              {"TAP version 13\nnot ok 1\n---\n", "a\n", ""},
		"libtest lines":         {`{"type":"test","event":"failed","name":"a","stdout":"` + strings.Repeat(`a\n`, 1<<19) + `"}` + "\n", `{"type":"test","event":"ok","name":"a"}` + "\n", ""},
	} {
		raw := h.document(size)
		cases, live, total, _ := parse(raw)
		t.Logf("%-22s %4d MB live, %4d MB in all, %d cases", name, live>>20, total>>20, len(cases))
		if live > liveBudget || (raw[0] == '{' && total > jsonBudget) {
			t.Errorf("%s: %d MB held and %d MB allocated for a document of %d MB", name, live>>20, total>>20, len(raw)>>20)
		}
	}
}

func TestDeepSubtestsKeepTheirSuiteShort(t *testing.T) {
	var b strings.Builder
	b.WriteString("TAP version 13\n")
	for i := range 1500 {
		fmt.Fprintf(&b, "%s# Subtest: level %d\n", strings.Repeat(" ", i), i)
	}
	for i := range 200 {
		fmt.Fprintf(&b, "%sok %d - case %d\n", strings.Repeat(" ", 1500), i, i)
	}
	cases, _, total, err := parse([]byte(b.String()))
	if total > 64<<20 {
		t.Errorf("%d MB allocated", total>>20)
	}
	if err != nil || len(cases) == 0 {
		t.Fatalf("%d cases, %v", len(cases), err)
	}
	for _, c := range cases {
		if len(c.Suite) > maxText || !strings.HasPrefix(c.Suite, "level 0/level 1/level 2/") {
			t.Fatalf("suite = %q", c.Suite)
		}
	}
}

func TestOversizedXMLIsNamed(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"deep":       strings.Repeat("<a>", 100000),
		"attributes": "<testsuite " + strings.Repeat(`a="" `, 100000) + "/>",
		"deep trx":   "<TestRun><UnitTestResult>" + strings.Repeat("<a>", 100000),
	} {
		if _, err := ParseReport(strings.NewReader(doc)); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

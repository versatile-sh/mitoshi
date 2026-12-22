package replay

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

func TestSelectorsReadLikeTheTest(t *testing.T) {
	for selector, want := range map[string]string{
		"":                                                  "",
		"button.pay":                                        `locator('button.pay')`,
		`internal:role=button[name="Pay"i]`:                 `getByRole('button', { name: 'Pay' })`,
		`internal:role=button[name="It's"s]`:                `getByRole('button', { name: 'It\'s', exact: true })`,
		"internal:role=alert":                               `getByRole('alert')`,
		`internal:testid=[data-testid="cart"s]`:             `getByTestId('cart')`,
		`internal:attr=[placeholder="City"i]`:               `getByPlaceholder('City')`,
		`internal:label="Email"s`:                           `getByLabel('Email', { exact: true })`,
		`internal:text="a >> b"i >> nth=0`:                  `getByText('a >> b').first()`,
		`li >> internal:has-text="two"i >> nth=-1 >> nth=3`: `locator('li').filter({ hasText: 'two' }).last().nth(3)`,
		`#pay >> internal:control=enter-frame >> internal:role=button`: `locator('#pay').contentFrame().getByRole('button')`,
		`internal:has="something new"`:                                 `internal:has="something new"`,
		`internal:role=button[name="Pay"i][pressed=true]`:              `internal:role=button[name="Pay"i][pressed=true]`,
		`css=a["x\" >> y"] >> internal:text="z"i`:                      `locator('css=a["x\\" >> y"]').getByText('z')`,
	} {
		if got := locatorOf(selector); got != want {
			t.Errorf("%s\n got %s\nwant %s", selector, got, want)
		}
	}
}

func TestCallsAreNamedForAPerson(t *testing.T) {
	for name, c := range map[string]struct {
		call        call
		name, about string
	}{
		"a title with its target":  {call{id: "pw:api@1", method: "step", title: `Navigate to "/cart"`}, "Navigate", "/cart"},
		"an old name of a call":    {call{id: "pw:api@1", method: "pw:api", api: "locator.dblclick", given: params{selector: "b"}}, "Double click", "locator('b')"},
		"an old check":             {call{id: "expect@1", method: "expect", api: "expect.toBeVisible"}, `Expect "toBeVisible"`, ""},
		"a request of the context": {call{id: "pw:api@1", method: "pw:api", api: "apiRequestContext.post", given: params{url: "https://shop.example/a"}}, "POST", "https://shop.example/a"},
		"a title of one's own":     {call{id: "test.step@1", method: "step", title: `Navigate to "the past"`}, `Navigate to "the past"`, ""},
		"a call of the library":    {call{library: true, class: "Frame", method: "waitForSelector", given: params{selector: "a"}}, "Wait for selector", "locator('a')"},
	} {
		if got, target := c.call.label(nil); got != c.name || target != c.about {
			t.Errorf("%s: %q | %q", name, got, target)
		}
	}
}

func TestConsoleLinesReadAsTheBrowserPrintsThem(t *testing.T) {
	for _, c := range []struct {
		format string
		values []string
		want   string
	}{
		{"Payment %s sent", []string{"pay_1042"}, "Payment pay_1042 sent"},
		{"%c[store]%c saved %d of %i", []string{"color: red", "", "3", "7", "extra"}, "[store] saved 3 of 7 extra"},
		{"100% of %s, %q", nil, "100% of %s, %q"},
		{"50%% done %O", []string{"{a: 1}"}, "50% done {a: 1}"},
		{"%", []string{"x"}, "% x"},
	} {
		if got := printed(c.format, c.values); got != c.want {
			t.Errorf("printed(%q, %q) = %q, want %q", c.format, c.values, got, c.want)
		}
	}
}

func TestAddressesAndKinds(t *testing.T) {
	if got := address("data:image/png;base64," + strings.Repeat("A", 500)); len(got) > maxInlined+10 {
		t.Errorf("an inline address has %d bytes", len(got))
	}
	if got := address("https://shop.example/?token=abcdefghijklmnop&a=1"); strings.Contains(got, "abcdefghijklmnop") {
		t.Errorf("a token stays in %s", got)
	}
	for in, want := range map[[2]string]string{
		{"xhr", ""}: "fetch", {"stylesheet", ""}: "stylesheet", {"", "text/javascript; charset=utf-8"}: "script", {"", "application/font-woff"}: "font", {"", "image/png"}: "image",
		{"other", "application/json"}: "fetch", {"<b>", "x"}: "other", {"", "text/html"}: "document", {"", "video/mp4"}: "media",
	} {
		if got := requestKind(in[0], in[1]); got != want {
			t.Errorf("%v is %s", in, got)
		}
	}
}

func TestFilesAreNamedFromTheRootOfTheTest(t *testing.T) {
	paths := []string{"/home/runner/work/shop/shop/tests/a.spec.ts", "/home/runner/work/shop/shop/lib/page.ts", "/opt/other/deep/down/x.ts", `C:\work\y.ts`}
	for spec, want := range map[string]string{
		"tests/a.spec.ts": "tests/a.spec.ts lib/page.ts deep/down/x.ts C:/work/y.ts",
		"a.spec.ts":       "a.spec.ts shop/lib/page.ts deep/down/x.ts C:/work/y.ts",
		"":                "shop/tests/a.spec.ts shop/lib/page.ts deep/down/x.ts C:/work/y.ts",
	} {
		var given []string
		for _, p := range paths {
			given = append(given, slashed(p))
		}
		if got := strings.Join(shorten(given, spec), " "); got != want {
			t.Errorf("%q: %s", spec, got)
		}
	}
}

func FuzzTrace(f *testing.F) {
	s := newSample().call(1, nil).page(1, "after", inBody("text"), nil).end(1, "fault")
	f.Add(lines(f, s.events))
	f.Add(`{"type":"context-options","version":7}` + "\n" + `{"type":"before","callId":"a","startTime":-1,"stack":[{"file":7}]}` + "\n" + `{"type":"screencast-frame","sha1":7}`)
	f.Add(`{"version":8,"type":"context-options"}` + "\n" + `{"type":"before","callId":1,"parentId":"b"}` + "\n" + `{"type":"frame-snapshot","snapshot":{"html":[[-1,-1]]}}`)
	f.Fuzz(func(t *testing.T, events string) {
		r, err := Open(t.Context(), zipfetch.Bytes(zipped(t, map[string]string{"0-trace.trace": events, "test.trace": events, "0-trace.network": events, "0-trace.stacks": events})), Options{Dir: t.TempDir()})
		if err != nil {
			return
		}
		defer func() { _ = r.Close() }()
		m := r.Replay()
		for i, s := range m.Steps {
			if s.Parent > i || s.Before > len(m.Pages) || s.After > len(m.Pages) || s.EndMS < s.StartMS {
				t.Errorf("step %d of %d: %+v", i+1, len(m.Steps), s)
			}
		}
		for n := range m.Pages {
			_, _ = r.Page(n + 1)
		}
	})
}

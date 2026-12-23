package notify

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

const useRecipe = `
const [secret, at, signature, body] = process.argv.slice(1)
console.log(fromMitoshi(secret, { 'x-versatile-timestamp': at, 'x-versatile-signature': signature }, Buffer.from(body)), fromMitoshi(secret, {}, body))
`

func TestTheRecipeOfTheGuideKnowsAMessageOfMitoshi(t *testing.T) {
	t.Parallel()
	if os.Getenv("MITOSHI_SKIP_NODE") != "" {
		t.Skip("MITOSHI_SKIP_NODE is set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("this test runs the snippet of the guide: install node or set MITOSHI_SKIP_NODE=1: %v", err)
	}
	recipes := map[string]bool{}
	for _, page := range []string{"docs/guide/08-configuration.md", "docs/pt-br/guide/08-configuration.md"} {
		text, err := os.ReadFile("../../" + page)
		if err != nil {
			t.Fatal(err)
		}
		_, rest, found := strings.Cut(string(text), "```js\n")
		recipe, _, _ := strings.Cut(rest, "```\n")
		if recipes[recipe] = true; !found || len(recipes) != 1 {
			t.Fatalf("%s has no recipe, or another one", page)
		}
	}
	const secret, body = "a secret", `{"event":"failure"}`
	now, old := strconv.FormatInt(time.Now().Unix(), 10), strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)
	for recipe := range recipes {
		for name, c := range map[string]struct{ at, signature, body, want string }{
			"a message":         {now, Sign([]byte(secret), now, []byte(body)), body, "true"},
			"another body":      {now, Sign([]byte(secret), now, []byte(body)), body + " ", "false"},
			"another secret":    {now, Sign([]byte("another"), now, []byte(body)), body, "false"},
			"one from long ago": {old, Sign([]byte(secret), old, []byte(body)), body, "false"},
		} {
			out, err := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", recipe+useRecipe, secret, c.at, c.signature, c.body).CombinedOutput()
			if err != nil || string(out) != c.want+" false\n" {
				t.Errorf("%s: %v, %q, want %s", name, err, out, c.want)
			}
		}
	}
}

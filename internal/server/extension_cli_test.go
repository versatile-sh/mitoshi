package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func extensionCommand(args ...string) (code int, out, errs string) {
	var stdout, stderr strings.Builder
	code = MainExtension(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestAnExtensionIsWrittenCheckedAndListed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("MITOSHI_EXT_OUR_SINK_URL", "")
	live := filepath.Join(home, "mitoshi", "extensions")
	t.Chdir(t.TempDir())
	if _, out, _ := extensionCommand("list"); !strings.Contains(out, "There is no extension in "+live) {
		t.Errorf("an empty folder: %s", out)
	}
	for kind, want := range map[string]string{
		"detector": "medium   Installing the packages takes too long", "test-reader": "failed   cart › adds up the total, 0.34 s: expected 12, got 11",
		"sink": "sink chat would send a POST to the address in MITOSHI_EXT_OUR_SINK_URL:\n  {\n    \"text\": \"CI of acme/shop", "panel": "on home and repository: duration_p95 of runs by workflow over 14 days, as rank.",
		"prices": "$0.024 on build-16-cores", "link": "logs, on a job: https://logs.example.com/search?q=acme%2Fshop%2041877",
	} {
		name := "our-" + kind
		if code, out, errs := extensionCommand("new", kind, name); code != 0 || !strings.Contains(out, "Move it to "+live) {
			t.Fatalf("new %s: exit %d, %s%s", kind, code, out, errs)
		}
		if code, out, errs := extensionCommand("check", name); code != 0 || errs != "" || !strings.Contains(out, want) || !strings.HasSuffix(out, "Nothing is wrong with it.\n") {
			t.Errorf("check %s: exit %d, %s\n%s", kind, code, errs, out)
		}
	}
	if code, out, _ := extensionCommand("new", "link", "there", "--dir", live); code != 0 || !strings.Contains(out, "It is where mitoshi serve looks") {
		t.Errorf("exit %d, %s", code, out)
	}
	if code, _, errs := extensionCommand("new", "link", "there", "--dir", live); code != 1 || !strings.Contains(errs, "is there already") {
		t.Errorf("a second one of the same name: exit %d, %s", code, errs)
	}
	bad := filepath.Join(live, "torn")
	if err := os.MkdirAll(bad, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "extension.yaml"), []byte("{\"schema\":\"mitoshi.extension/1\",\"name\":\"torn\",\"version\":\"1\",\"description\":\"red \\u001b[31mred\\u202e\",\n\"links\":[{\"id\":\"x\",\"title\":\"X\",\"on\":[\"run\"],\"url\":\"nowhere\"}]}"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := extensionCommand("list")
	if code != 0 || !strings.Contains(out, "there 0.1.0\n") || !strings.Contains(out, "torn 1, broken\n  red [31mred\n") || !strings.Contains(out, "extension.yaml:2: link x: url must start with https://") {
		t.Errorf("list: exit %d, %q", code, out)
	}
	var doc struct {
		Dir        string
		Extensions []struct{ Name, Digest string }
	}
	if _, out, _ := extensionCommand("list", "--format", "json"); json.Unmarshal([]byte(out), &doc) != nil || doc.Dir != live || len(doc.Extensions) != 2 || !strings.HasPrefix(doc.Extensions[0].Digest, "sha256:") {
		t.Errorf("list as JSON: %s", out)
	}
	if code, out, _ := extensionCommand("check", bad); code != 1 || !strings.Contains(out, "What is wrong:\n  extension.yaml:2: link x") {
		t.Errorf("check of a broken one: exit %d, %s", code, out)
	}
	if err := os.WriteFile("mine.json", []byte(`{"suites":[{"tests":[{"title":"one\u001b[2J","outcome":"ok"}]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := extensionCommand("check", "our-test-reader", "--sample", "mine.json"); code != 0 || !strings.Contains(out, "reads 1 result in mine.json:\n  passed   one[2J\n") {
		t.Errorf("check with a report: exit %d, %q", code, out)
	}
}

func TestAWrongExtensionCommandSaysWhatToType(t *testing.T) {
	t.Parallel()
	for args, want := range map[string]string{
		"":                             "say what to do",
		"make":                         "there is no mitoshi extension make",
		"new sink":                     "it is mitoshi extension new <kind> <name>.",
		"check":                        "it is mitoshi extension check <folder>.",
		"list all":                     "it is mitoshi extension list",
		"list --sample x":              "mitoshi extension list has no flag --sample.",
		"check --format yaml anywhere": "--format is text or json",
	} {
		code, out, errs := extensionCommand(strings.Fields(args)...)
		if code != 2 || out != "" || !strings.Contains(errs, want) || !strings.Contains(errs, "mitoshi extension --help") {
			t.Errorf("%q: exit %d, %s%s", args, code, out, errs)
		}
	}
}

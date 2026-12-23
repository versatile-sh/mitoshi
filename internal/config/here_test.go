package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const namesThings = `detectors:
  - { exec: ./here.sh, id: "EXT:here" }
  - exec: ./gone.sh
    id: "EXT:gone"
sinks:
  - { type: slack, url_env: TEAM_CHAT_URL, name: chat }
  - { type: generic, url_env: OTHER_URL }
  - { type: webhook, url_env: HOOK_URL }
  - { type: slack, url_env: PLAIN_URL }
exports:
  otlp: { endpoint_env: OTLP_URL, traces: true }
`

func TestTheFileSaysWhatThisMachineDoesNotHave(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "mitoshi.yaml")
	for name, text := range map[string]string{path: namesThings, filepath.Join(dir, "here.sh"): "#!/bin/sh\n"} {
		if err := os.WriteFile(name, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{"TEAM_CHAT_URL": "https://chat.example/x", "HOOK_URL": "https://hook.example/x", "PLAIN_URL": "http://chat.example/x"}
	c, err := Load(path, func(name string) string { return env[name] })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, err := range c.Missing(func(name string) string { return env[name] }) {
		got = append(got, strings.TrimPrefix(err.Error(), path))
	}
	want := []string{
		":3: detector EXT:gone: there is no program ./gone.sh",
		":7: sink generic-2: environment variable OTHER_URL is empty",
		":8: sink webhook-3: webhook sinks are signed; set the secret in HOOK_URL_SECRET",
		":9: sink slack-4: PLAIN_URL: must be https (http is accepted only for loopback)",
		":10: otlp: environment variable OTLP_URL is empty",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("missing:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	here, missing := c.SinksHere(func(name string) string { return env[name] })
	if len(here) != 1 || here[0].Name != "chat" || len(missing) != 3 {
		t.Errorf("sinks that are here: %+v, missing: %v", here, missing)
	}
}

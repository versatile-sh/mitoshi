package repohygiene

import (
	"bufio"
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestTheTreeHoldsNoSymlink(t *testing.T) {
	out, err := exec.Command("git", "-C", "../..", "ls-files", "-s").Output()
	if err != nil {
		t.Skipf("git ls-files unavailable: %v", err)
	}
	var links []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		mode, rest, ok := strings.Cut(sc.Text(), " ")
		if !ok || mode != "120000" {
			continue
		}
		if _, path, ok := strings.Cut(rest, "\t"); ok {
			links = append(links, path)
		}
	}
	if len(links) > 0 {
		t.Fatalf("symlinks are committed, which breaks the action download and can leak local paths: %v", links)
	}
}

//go:build unix

package main

import (
	"os/exec"
	"testing"
)

const pressTab = `
mitoshi() { printf '%s\tits text\n' "$1/$#/$2/$3" "a word"; }
COMP_WORDS=(mitoshi analyze --fo later)
COMP_CWORD=2
_mitoshi
printf '%s\n' "${COMPREPLY[@]}"
COMP_WORDS=(mitoshi "")
COMP_CWORD=1
_mitoshi
printf '%s\n' "${COMPREPLY[@]}"
complete -p mitoshi
`

func TestBashAsksForTheWordsUpToTheCursor(t *testing.T) {
	t.Parallel()
	script, err := scripts.ReadFile("completion/mitoshi.bash")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), "bash", "--noprofile", "--norc", "-c", string(script)+pressTab).CombinedOutput()
	want := "__complete/3/analyze/--fo\na word\n__complete/2//\na word\ncomplete -o bashdefault -o default -F _mitoshi mitoshi\n"
	if err != nil || string(out) != want {
		t.Errorf("%v, bash offers\n%s\nwant\n%s", err, out, want)
	}
}

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	installer = "../../install.sh"
	noRelease = `case "$*" in *releases/latest*) echo https://github.com/versatile-sh/mitoshi/releases; exit ;; esac
while [ $# -gt 1 ]; do [ "$1" = -o ] && to=$2; shift; done
cp "$SERVED/${1##*/}" "$to"
`
	fakeGo = `[ "$1" = env ] && { echo go1.21.0; exit; }
[ -s web/static/index.html ] || { echo "the program was built before its pages" >&2; exit 1; }
while [ $# -gt 1 ]; do [ "$1" = -o ] && to=$2; shift; done
printf 'the program with %s\n' "$(cat web/static/index.html)" > "$to"
`
	fakePnpm = `case $1 in
--version) echo 9.12.0 ;;
install) [ -s pnpm-lock.yaml ] ;;
build) mkdir -p static && echo pages > static/index.html ;;
esac
`
)

type laptop struct{ home, tools, served string }

func newLaptop(t *testing.T, programs map[string]string) laptop {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the installer is for Linux and macOS")
	}
	l := laptop{home: t.TempDir(), tools: t.TempDir(), served: t.TempDir()}
	for _, name := range []string{"sh", "awk", "cat", "chmod", "cmp", "cp", "cut", "dd", "grep", "gzip", "head", "mkdir", "mktemp", "mv", "rm", "sed", "sha256sum", "shasum", "tail", "tar", "tr", "uname"} {
		if path, err := exec.LookPath(name); err == nil {
			if err := os.Symlink(path, filepath.Join(l.tools, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, script := range programs {
		if err := os.WriteFile(filepath.Join(l.tools, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func (l laptop) serve(t *testing.T, name string, files map[string]string) {
	t.Helper()
	var raw bytes.Buffer
	zipped := gzip.NewWriter(&raw)
	w := tar.NewWriter(zipped)
	for path, text := range files {
		if err := w.WriteHeader(&tar.Header{Name: path, Mode: 0o644, Size: int64(len(text)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.served, name), raw.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	sums := fmt.Sprintf("%x  %s\n", sha256.Sum256(raw.Bytes()), name)
	if err := os.WriteFile(filepath.Join(l.served, "checksums.txt"), []byte(sums), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (l laptop) install(t *testing.T, args ...string) (said, program string, ok bool) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", append([]string{installer}, args...)...)
	cmd.Env = []string{"HOME=" + l.home, "PATH=" + l.tools, "SERVED=" + l.served, "TMPDIR=" + l.home, "MITOSHI_INSTALL_UNAME_S=Linux", "MITOSHI_INSTALL_UNAME_M=x86_64"}
	out, err := cmd.CombinedOutput()
	left, _ := filepath.Glob(filepath.Join(l.home, "mitoshi-install.*"))
	if len(left) != 0 {
		t.Errorf("it left %q behind", left)
	}
	installed, _ := os.ReadFile(filepath.Join(l.home, ".local", "bin", "mitoshi"))
	return string(out), string(installed), err == nil
}

func holds(t *testing.T, said string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(said, want) {
			t.Errorf("no %q in\n%s", want, said)
		}
	}
}

func TestWithoutAReleaseTheInstallerBuildsTheProgramWithItsPages(t *testing.T) {
	t.Parallel()
	const throughNpm = `[ "$1 $2" = "--yes pnpm@9" ] && shift 2 || exit 1
`
	for name, c := range map[string]struct {
		has     map[string]string
		program string
		said    []string
	}{
		"with pnpm": {
			map[string]string{"pnpm": fakePnpm, "gh": "exit 1\n"}, "the program with pages\n",
			[]string{"2/3 building the pages", "ok installed mitoshi to ~/.local/bin", "is not on your PATH", "next: mitoshi serve --open\n", "sign in first with gh auth login"},
		},
		"with an old pnpm": {
			map[string]string{"pnpm": "echo 8.15.9\n", "npx": throughNpm + fakePnpm, "gh": ""}, "the program with pages\n",
			[]string{"next: mitoshi serve --open\n"},
		},
		"without room": {
			map[string]string{"pnpm": "[ $1 = --version ] && echo 9.12.0 || { echo the disk is full; exit 1; }\n"}, "",
			[]string{"the disk is full\nerror 2/3 building the pages did not work", "Nothing was installed"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			programs := map[string]string{"curl": noRelease, "go": fakeGo, "node": ""}
			maps.Copy(programs, c.has)
			l := newLaptop(t, programs)
			l.serve(t, "main.tar.gz", map[string]string{"mitoshi-main/go.mod": "module m\n", "mitoshi-main/web/pnpm-lock.yaml": "lock\n"})
			said, program, ok := l.install(t)
			if program != c.program || ok != (c.program != "") {
				t.Errorf("installed %q, exit well %v\n%s", program, ok, said)
			}
			holds(t, said, c.said...)
		})
	}
}

func TestTheInstallerNamesEverythingThatIsMissingBeforeItDownloads(t *testing.T) {
	t.Parallel()
	const asks = `case "$*" in *releases/latest*) echo https://github.com/versatile-sh/mitoshi/releases ;; *) echo "downloads $*" ;; esac
`
	for name, c := range map[string]struct {
		has     map[string]string
		missing string
	}{
		"go and node": {nil, "that needs Go 1.21 or later (https://go.dev/dl) and Node 22.18, 24.11, 26 or later (https://nodejs.org). Install"},
		"a newer go":  {map[string]string{"go": "echo go1.19.8\n", "node": "", "pnpm": fakePnpm}, "that needs Go 1.21 or later (https://go.dev/dl). Install"},
		"a new node":  {map[string]string{"go": fakeGo, "node": "exit 1\n", "npx": ""}, "that needs Node 22.18, 24.11, 26 or later (https://nodejs.org). Install"},
		"npm":         {map[string]string{"go": fakeGo, "node": ""}, "that needs npm, which comes with Node from https://nodejs.org. Install"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			programs := map[string]string{"curl": asks}
			maps.Copy(programs, c.has)
			said, program, ok := newLaptop(t, programs).install(t)
			if ok || program != "" || strings.Contains(said, "downloads") {
				t.Errorf("it went on, installed %q", program)
			}
			holds(t, said, "error there is no published release yet", c.missing)
		})
	}
}

func TestTheInstallerSaysWhyGitHubDoesNotConfirmARelease(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		gh   string
		ok   bool
		want string
	}{
		"confirmed":     {"", true, "ok build provenance attested"},
		"not confirmed": {"[ $1 = auth ] || { echo 'Error: no attestations found'; exit 1; }\n", false, "Error: no attestations found\nerror GitHub does not confirm"},
		"an old gh":     {"[ $1 = auth ] || { echo 'unknown command \"attestation\" for \"gh\"'; exit 1; }\n", true, "gh 2.49 or later can"},
		"signed out":    {"exit 1\n", true, "gh is missing or not signed in"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLaptop(t, map[string]string{"curl": noRelease, "gh": c.gh})
			l.serve(t, "mitoshi_0.1.0_linux_amd64.tar.gz", map[string]string{"mitoshi_0.1.0_linux_amd64/mitoshi": "a release"})
			said, program, ok := l.install(t, "v0.1.0")
			if ok != c.ok || (program == "a release") != c.ok {
				t.Errorf("installed %q, exit well %v", program, ok)
			}
			holds(t, said, "checksum ok", c.want)
		})
	}
}

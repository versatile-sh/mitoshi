package local

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitInfo is what the working directory says about its repository.
type GitInfo struct {
	Repo   string
	Branch string
	SHA    string
}

type gitRunner func(dir string, args ...string) (string, error)

func execGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func safeName(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
			b.WriteRune(c)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.ToLower(strings.Trim(b.String(), ".-"))
	if out == "" || len(out) > 100 {
		return "workspace"
	}
	return out
}

// NormalizeRepo lowercases a local/ repository name, the form the file store keeps; other repositories are returned unchanged.
func NormalizeRepo(repo string) string {
	if len(repo) > len(Provider) && strings.EqualFold(repo[:len(Provider)+1], Provider+"/") {
		return strings.ToLower(repo)
	}
	return repo
}

func detectGit(dir string, git gitRunner) GitInfo {
	info := GitInfo{Repo: Provider + "/" + safeName(filepath.Base(dir))}
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil || top == "" {
		return info
	}
	info.Repo = Provider + "/" + safeName(filepath.Base(top))
	if b, err := git(dir, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && b != "HEAD" {
		info.Branch = b
	}
	if s, err := git(dir, "rev-parse", "HEAD"); err == nil {
		info.SHA = s
	}
	return info
}

// DetectGit names the local repository after the git toplevel directory, falling back to dir.
func DetectGit(dir string) GitInfo {
	if dir == "" {
		dir, _ = os.Getwd()
	}
	return detectGit(dir, execGit)
}

package detect_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func helperMode() string {
	for i, a := range os.Args {
		if a == "--" && i+1 < len(os.Args) {
			return os.Args[i+1]
		}
	}
	return ""
}

func TestExternalHelperProcess(t *testing.T) {
	mode := helperMode()
	if mode == "" {
		return
	}
	switch mode {
	case "ok":
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		var in detect.ExternalInput
		if err := json.Unmarshal([]byte(line), &in); err != nil || in.Schema != detect.ExternalSchema {
			os.Exit(7)
		}
		fmt.Printf(`{"detector":"MINE001","target":"%s","title":"seen run %d","severity":"low","source":"user","links":["http://x"]}`+"\n", in.Run.Repo, in.Run.ID)
		fmt.Println(`{"detector":"bad id!","target":"t2","title":"second","severity":"high"}`)
	case "env":
		fmt.Printf(`{"target":"t","title":"%s","severity":"info"}`+"\n", strings.Join(os.Environ(), ","))
	case "sleep":
		time.Sleep(10 * time.Second)
	case "garbage":
		fmt.Println(`{"target":"t","title":"ok","severity":"low"}`)
		fmt.Println("not json")
	case "badseverity":
		fmt.Println(`{"target":"t","title":"x","severity":"apocalyptic"}`)
	case "unknownfield":
		fmt.Println(`{"target":"t","title":"x","severity":"low","extra":1}`)
	case "huge":
		chunk := strings.Repeat("a", 1000)
		for i := 0; i < 1300; i++ {
			fmt.Println(chunk)
		}
	case "grandchild":
		child := exec.Command("sleep", "30")
		_ = child.Start()
		_ = os.WriteFile(os.Args[len(os.Args)-1], []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		time.Sleep(10 * time.Second)
	case "exit3":
		os.Exit(3)
	}
	os.Exit(0)
}

func externalDetector(t *testing.T, mode string, budget time.Duration) *detect.External {
	t.Helper()
	e, err := detect.NewExternal("EXT:test", os.Args[0], []string{"-test.run=TestExternalHelperProcess", "--", mode}, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	return e.WithBudget(budget)
}

func TestExternalFindingsAreTaggedAndSanitized(t *testing.T) {
	t.Parallel()
	r := ruleRun()
	fs := externalDetector(t, "ok", 5*time.Second).Detect(model.Input{Run: r, Now: r.ObservedAt})
	if len(fs) != 2 {
		t.Fatalf("findings = %+v", fs)
	}
	if fs[0].Detector != "MINE001" || fs[0].Title != "seen run 1" || fs[0].Source != "external" || fs[0].Links != nil || fs[0].ID == "" {
		t.Errorf("first = %+v", fs[0])
	}
	if fs[1].Detector != "EXT:test" || fs[1].Source != "external" || fs[1].Evidence == nil {
		t.Errorf("second = %+v", fs[1])
	}
}

func TestExternalEnvironmentIsScrubbed(t *testing.T) {
	t.Setenv("MITOSHI_SECRET_TOKEN", "hunter2")
	t.Setenv("GITHUB_TOKEN", "ghs_x")
	r := ruleRun()
	fs := externalDetector(t, "env", 5*time.Second).Detect(model.Input{Run: r, Now: r.ObservedAt})
	if len(fs) != 1 {
		t.Fatalf("findings = %+v", fs)
	}
	if strings.Contains(fs[0].Title, "hunter2") || strings.Contains(fs[0].Title, "ghs_x") || !strings.Contains(fs[0].Title, "MITOSHI_EXTERNAL=1") {
		t.Errorf("environment seen by the program: %s", fs[0].Title)
	}
}

func TestExternalFailuresBecomeOneInfoFinding(t *testing.T) {
	t.Parallel()
	r := ruleRun()
	tests := []struct {
		mode, want string
		budget     time.Duration
	}{
		{"sleep", "no answer within", 50 * time.Millisecond},
		{"garbage", "invalid output at line 2", 5 * time.Second},
		{"badseverity", "severity", 5 * time.Second},
		{"unknownfield", "not a finding object", 5 * time.Second},
		{"huge", "output above", 5 * time.Second},
		{"exit3", "exit status 3", 5 * time.Second},
	}
	for _, tc := range tests {
		fs := externalDetector(t, tc.mode, tc.budget).Detect(model.Input{Run: r, Now: r.ObservedAt})
		if len(fs) != 1 {
			t.Errorf("%s: findings = %+v", tc.mode, fs)
			continue
		}
		f := fs[0]
		if f.Severity != model.SeverityInfo || f.Source != "external" || f.Detector != "EXT:test" || !strings.Contains(f.Happened, tc.want) {
			t.Errorf("%s: finding = %+v", tc.mode, f)
		}
	}
}

func TestExternalMissingProgramFails(t *testing.T) {
	t.Parallel()
	e, err := detect.NewExternal("EXT:gone", "/nonexistent/mitoshi-detector", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := ruleRun()
	fs := e.Detect(model.Input{Run: r, Now: r.ObservedAt})
	if len(fs) != 1 || !strings.Contains(fs[0].Happened, "could not start") {
		t.Fatalf("findings = %+v", fs)
	}
}

func TestNewExternalValidatesID(t *testing.T) {
	t.Parallel()
	if _, err := detect.NewExternal("bad id", "/x", nil, nil); err == nil {
		t.Error("an id with a space must fail")
	}
	if _, err := detect.NewExternal("EXT:x", "", nil, nil); err == nil {
		t.Error("an empty exec must fail")
	}
	if got := detect.ExternalID("./bin/My Detector"); got != "EXT:My_Detector" {
		t.Errorf("ExternalID = %q", got)
	}
}

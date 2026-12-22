package e2e

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func deployFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("../../../deploy/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func chartNumber(t *testing.T, pattern string) int {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(deployFile(t, "helm/mitoshi/values.yaml"))
	if m == nil {
		t.Fatalf("values.yaml has no %s", pattern)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTheChartLeavesMemoryOutsideTheGoRuntime(t *testing.T) {
	t.Parallel()
	heap, pod := chartNumber(t, `(?m)^goMemLimit: (\d+)MiB$`), chartNumber(t, `(?m)^  limits:\n    memory: (\d+)Mi$`)
	if 4*heap > 3*pod {
		t.Errorf("GOMEMLIMIT is %d MiB in a pod of %d MiB", heap, pod)
	}
}

func TestTheChartHasDiskForTheScratchFiles(t *testing.T) {
	t.Parallel()
	const reading = 8
	need := reading + (mediaSlots+1)*maxContainer>>30
	if got := chartNumber(t, `(?m)^tmp:\n  sizeLimit: (\d+)Gi$`); got <= need {
		t.Errorf("/tmp has %d GiB, the server can use %d", got, need)
	}
	if strings.Contains(deployFile(t, "helm/mitoshi/templates/deployment.yaml"), "medium: Memory") {
		t.Error("a volume of the pod is in memory, which counts in the memory limit")
	}
}

func TestComposeHasDiskForTheScratchFiles(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"docker-compose.yml", "docker-compose.ha.yml"} {
		if file := deployFile(t, "compose/"+name); strings.Contains(file, "tmpfs") || !strings.Contains(file, "\n      - tmp:/tmp\n") {
			t.Errorf("%s: /tmp of the server is not a volume on disk", name)
		}
	}
}

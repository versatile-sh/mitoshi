package tuning

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	jobIDPattern    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,99}$`)
	branchPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	artifactPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
)

func jobID(id string) string {
	if jobIDPattern.MatchString(id) {
		return id
	}
	return "your-job"
}

func jobIDs(ids []string) string {
	safe := make([]string, len(ids))
	for i, id := range ids {
		safe[i] = jobID(id)
	}
	return "[" + strings.Join(safe, ", ") + "]"
}

func lines(l ...string) string { return strings.Join(l, "\n") + "\n" }

func shardYAML(job string, n int) string {
	list := make([]string, n)
	for i := range list {
		list[i] = strconv.Itoa(i + 1)
	}
	return lines(
		"jobs:",
		"  "+jobID(job)+":",
		"    strategy:",
		"      fail-fast: false",
		"      matrix:",
		"        shard: ["+strings.Join(list, ", ")+"]",
		"    steps:",
		"      # Keep your steps and give the test command its share, for example:",
		"      - run: npx playwright test --shard=${{ matrix.shard }}/"+strconv.Itoa(n),
	)
}

type toolCache struct {
	words []string
	path  string
	key   string
}

var toolCaches = []toolCache{
	{[]string{"pnpm"}, "~/.local/share/pnpm/store", "**/pnpm-lock.yaml"},
	{[]string{"yarn"}, "~/.cache/yarn", "**/yarn.lock"},
	{[]string{"npm", "node"}, "~/.npm", "**/package-lock.json"},
	{[]string{"go mod", "setup go", "setup-go", "golang"}, "~/go/pkg/mod", "**/go.sum"},
	{[]string{"pip", "python", "poetry"}, "~/.cache/pip", "**/requirements*.txt"},
	{[]string{"gradle"}, "~/.gradle/caches", "**/*.gradle*"},
	{[]string{"maven", "mvn"}, "~/.m2/repository", "**/pom.xml"},
	{[]string{"cargo", "rust"}, "~/.cargo/registry", "**/Cargo.lock"},
	{[]string{"bundle", "ruby", "gem"}, "vendor/bundle", "**/Gemfile.lock"},
	{[]string{"playwright", "browser"}, "~/.cache/ms-playwright", "**/package-lock.json"},
}

func toolOf(step string) toolCache {
	step = strings.ToLower(step)
	for _, t := range toolCaches {
		if slices.ContainsFunc(t.words, func(w string) bool { return strings.Contains(step, w) }) {
			return t
		}
	}
	return toolCache{path: "path/to/your/packages", key: "**/your-lock-file"}
}

func installOf(j Job) string {
	best := Step{}
	for _, s := range j.slowest().Steps {
		if gain := s.cacheGain(); gain > best.cacheGain() || (best.Name == "" && gain > 0) {
			best = s
		}
	}
	return best.Name
}

func cacheStep(step string) []string {
	t := toolOf(step)
	return []string{
		"      - uses: actions/cache@v4",
		"        with:",
		"          path: " + t.path,
		"          key: ${{ runner.os }}-${{ hashFiles('" + t.key + "') }}",
		"          restore-keys: ${{ runner.os }}-",
	}
}

func cacheYAML(job, step string) string {
	return lines(append([]string{"jobs:", "  " + jobID(job) + ":", "    steps:", "      # Before the step that installs:"}, cacheStep(step)...)...)
}

func shareYAML(step string) string {
	return lines(append([]string{"# In every job that repeats the step, before it:", "    steps:"}, cacheStep(step)...)...)
}

func needsYAML(job string, needs []string, without string) string {
	left := slices.DeleteFunc(slices.Clone(needs), func(n string) bool { return n == without })
	out := []string{"jobs:", "  " + jobID(job) + ":"}
	if len(left) == 0 {
		return lines(append(out, "    # Remove the needs line: the job then starts with the run.")...)
	}
	return lines(append(out, "    needs: "+jobIDs(left))...)
}

func splitYAML(job string, needs []string) string {
	out := []string{"jobs:", "  " + jobID(job) + "-2:"}
	if len(needs) > 0 {
		out = append(out, "    needs: "+jobIDs(needs))
	}
	return lines(append(out,
		"    runs-on: ubuntu-latest",
		"    steps:",
		"      - uses: actions/checkout@v4",
		"      # The setup this step needs, then the step you moved out of "+jobID(job)+".",
	)...)
}

func mergeYAML(into string) string {
	return lines(
		"jobs:",
		"  "+jobID(into)+":",
		"    steps:",
		"      # Your steps, then the ones of the other job. Remove that job and point the needs lines here.",
	)
}

func runnerYAML(job, class string) string {
	label, note := "ubuntu-latest", ""
	switch {
	case class == "linux-arm":
		label = "ubuntu-24.04-arm"
	case class == "windows":
		label = "windows-latest"
	case class != "linux":
		size, _ := sizeOf(class)
		label, note = "your-"+strconv.Itoa(size.Cores)+"-core-runner", " # the label your organization gave to its "+strconv.Itoa(size.Cores)+"-core runner"
	}
	return lines("jobs:", "  "+jobID(job)+":", "    runs-on: "+label+note)
}

func concurrencyYAML(branch string) string {
	if !branchPattern.MatchString(branch) {
		branch = "main"
	}
	return lines(
		"# At the top level of the workflow file:",
		"concurrency:",
		"  group: ${{ github.workflow }}-${{ github.ref }}",
		"  cancel-in-progress: ${{ github.ref != 'refs/heads/"+branch+"' }}",
	)
}

func docsYAML() string {
	return lines("on:", "  pull_request:", "    paths-ignore:", "      - '**.md'", "      - 'docs/**'")
}

func retentionYAML(name string) string {
	name = strings.Trim(strings.ReplaceAll(name, "*", ""), "-_/")
	if !artifactPattern.MatchString(name) {
		name = "your-artifact"
	}
	return lines(
		"      - uses: actions/upload-artifact@v4",
		"        with:",
		"          name: "+name,
		"          retention-days: "+strconv.Itoa(goodRetentionDays),
	)
}

func cacheScopeYAML() string {
	return lines(
		"    steps:",
		"      - uses: actions/cache/restore@v4 # every run reads",
		"        with:",
		"          path: ~/.npm",
		"          key: ${{ runner.os }}-${{ hashFiles('**/package-lock.json') }}",
		"          restore-keys: ${{ runner.os }}-",
		"      # Your steps, then only the default branch writes:",
		"      - uses: actions/cache/save@v4",
		"        if: github.ref_name == github.event.repository.default_branch",
		"        with:",
		"          path: ~/.npm",
		"          key: ${{ runner.os }}-${{ hashFiles('**/package-lock.json') }}",
	)
}

package support

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	askTimeout  = 10 * time.Second
	maxMetrics  = 4 << 20
	healthPath  = "/healthz"
	readyPath   = "/readyz"
	metricsPath = "/metrics"
)

var (
	sample = regexp.MustCompile(`^([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{(.*)\})? (\S+)$`)
	label  = regexp.MustCompile(`([a-zA-Z_]\w*)="((?:[^"\\]|\\.)*)"`)
	plain  = wordSet("route code result dir op kind status state le quantile reason role type")
	hidden = wordSet("stream identity replica")
)

type answer struct {
	Path   string `json:"path"`
	Status int    `json:"status"`
	Millis int64  `json:"ms"`
	body   []byte
}

func (c *collector) ask(ctx context.Context, path string) (answer, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.in.Address, "/")+path, nil)
	if err != nil {
		return answer{}, err
	}
	if path == metricsPath && c.in.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.in.Token)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMetrics))
	return answer{Path: path, Status: resp.StatusCode, Millis: time.Since(start).Milliseconds(), body: body}, err
}

func (c *collector) server(ctx context.Context) {
	if c.in.Address == "" {
		c.check("server", stateSkipped, "no address")
		return
	}
	var seen []answer
	for _, path := range []string{healthPath, readyPath, metricsPath} {
		a, err := c.ask(ctx, path)
		if err != nil {
			c.failed("server", err)
			return
		}
		seen = append(seen, a)
	}
	c.json("server.json", "The answers of the running server to its health checks.", seen)
	if seen[0].Status != http.StatusOK || seen[1].Status != http.StatusOK {
		c.check("server", stateProblem, fmt.Sprintf("%s answered %d and %s answered %d", healthPath, seen[0].Status, readyPath, seen[1].Status))
	} else {
		c.check("server", stateOK, "")
	}
	if seen[2].Status != http.StatusOK {
		c.check("metrics", stateSkipped, fmt.Sprintf("answered %d; they need an API token with the scope metrics", seen[2].Status))
		return
	}
	text, kept, gone := metrics(string(seen[2].body))
	c.add("metrics.txt", "The figures of the server about itself. The ones about repositories, workflows and runners are left out.", []byte(text))
	c.check("metrics", stateOK, fmt.Sprintf("%d kept, %d about your repositories left out", kept, gone))
}

func metrics(text string) (string, int, int) {
	var out strings.Builder
	aliases := map[string]string{}
	kept, gone := 0, 0
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		m := sample.FindStringSubmatch(line)
		if m == nil || !strings.HasPrefix(m[1], "mitoshi_") {
			continue
		}
		labels, ok := cleanLabels(m[2], aliases)
		if !ok {
			gone++
			continue
		}
		kept++
		out.WriteString(m[1] + labels + " " + m[3] + "\n")
	}
	return out.String(), kept, gone
}

func cleanLabels(text string, aliases map[string]string) (string, bool) {
	if text == "" {
		return "", true
	}
	var out []string
	for _, l := range label.FindAllStringSubmatch(text, -1) {
		name, value := l[1], l[2]
		switch {
		case hidden[name]:
			if aliases[name+value] == "" {
				aliases[name+value] = strconv.Itoa(len(aliases) + 1)
			}
			value = aliases[name+value]
		case !plain[name], !known[value] && !number.MatchString(value) && !routeForm.MatchString(value) && !ordinary.MatchString(strings.ReplaceAll(value, "_", "-")) && value != "+Inf":
			return "", false
		}
		out = append(out, name+`="`+value+`"`)
	}
	return "{" + strings.Join(out, ",") + "}", true
}

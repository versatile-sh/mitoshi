package support

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

const (
	maxLines    = 5000
	maxLineSize = 256 << 10
)

func (c *collector) log() {
	if c.in.Log == nil {
		c.check("log", stateSkipped, "no file was given")
		return
	}
	var lines [][]byte
	skipped := 0
	r := bufio.NewReaderSize(c.in.Log, maxLineSize)
	for {
		raw, tooLong, err := r.ReadLine()
		if len(raw) > 0 {
			clean, ok := c.line(raw)
			if ok && !tooLong {
				lines = append(lines, clean)
			} else {
				skipped++
			}
		}
		if len(lines) == 2*maxLines {
			lines = slices.Clone(lines[maxLines:])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			c.failed("log", err)
			return
		}
	}
	lines = lines[max(0, len(lines)-maxLines):]
	c.add("log.jsonl", "The last lines of the log: time, level, message, route, numbers and the kind of error.", append(bytes.Join(lines, []byte("\n")), '\n'))
	c.check("log", stateOK, fmt.Sprintf("%d lines kept, %d that are not JSON left out", len(lines), skipped))
}

func (c *collector) line(raw []byte) ([]byte, bool) {
	var in map[string]any
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, false
	}
	message, ok := in["msg"].(string)
	if !ok {
		return nil, false
	}
	out := map[string]any{"msg": sentence(message, true, c.names)}
	for key, value := range in {
		if key == "msg" || !ordinary.MatchString(strings.ReplaceAll(key, "_", "-")) || c.names[key] {
			continue
		}
		out[key] = c.value(key, value)
	}
	body, err := json.Marshal(out)
	return body, err == nil
}

func (c *collector) value(key string, value any) any {
	switch v := value.(type) {
	case bool:
		return v
	case float64:
		if strings.HasSuffix(key, "id") {
			return left
		}
		return v
	case string:
		_, notTime := time.Parse(time.RFC3339Nano, v)
		switch {
		case key == "time" && notTime == nil, key == "level" && ordinary.MatchString(strings.ToLower(v)), key == "route" && routeForm.MatchString(v):
			return v
		case key == "err" || key == "error":
			return sentence(v, false, c.names)
		case known[v] || number.MatchString(v):
			return v
		}
	}
	return left
}

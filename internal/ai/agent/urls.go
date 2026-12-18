package agent

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	linkRemoved = "[link removed]"
	maxHeld     = 4096
	trimTail    = ".,;:!?)]}'\""
)

var (
	urlPattern   = regexp.MustCompile(`(?i)(?:\b[a-z][a-z0-9+.-]*://[^\s<>"'` + "`" + `\\]+|\bwww\.[^\s<>"'` + "`" + `\\]+|\b(?:data|javascript|vbscript):[^\s<>"'` + "`" + `\\)]+)`)
	jsonUnescape = strings.NewReplacer(`&`, "&", `<`, "<", `>`, ">", `\/`, "/")
)

type urlSet map[string]bool

func (u urlSet) addText(s string) {
	for _, m := range urlPattern.FindAllString(jsonUnescape.Replace(s), -1) {
		u[strings.TrimRight(m, trimTail)] = true
	}
}

func (u urlSet) addEnvelope(content string) {
	var doc struct {
		Data string `json:"data"`
	}
	if json.Unmarshal([]byte(content), &doc) == nil && doc.Data != "" {
		u.addText(doc.Data)
		return
	}
	u.addText(content)
}

type urlFilter struct {
	allowed urlSet
	held    strings.Builder
}

func (f *urlFilter) clean(s string) string {
	return urlPattern.ReplaceAllStringFunc(s, func(m string) string {
		if f.allowed[strings.TrimRight(m, trimTail)] {
			return m
		}
		return linkRemoved
	})
}

func (f *urlFilter) write(chunk string) string {
	f.held.WriteString(chunk)
	s := f.held.String()
	end := 0
	if i := strings.LastIndexFunc(s, unicode.IsSpace); i >= 0 {
		_, size := utf8.DecodeRuneInString(s[i:])
		end = i + size
	} else if len(s) >= maxHeld {
		end = len(s)
	}
	if end == 0 {
		return ""
	}
	f.held.Reset()
	f.held.WriteString(s[end:])
	return f.clean(s[:end])
}

func (f *urlFilter) flush() string {
	s := f.held.String()
	f.held.Reset()
	return f.clean(s)
}

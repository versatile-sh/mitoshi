package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	teamsLimit  = 28_000
	cardType    = "application/vnd.microsoft.card.adaptive"
	cardSchema  = "http://adaptivecards.io/schemas/adaptive-card.json"
	cardVersion = "1.2"
)

type cardAction struct {
	Type  string `json:"type"`
	Title string `json:"title,omitempty"`
	URL   string `json:"url"`
}

type cardText struct {
	Type   string      `json:"type"`
	Text   string      `json:"text"`
	Size   string      `json:"size,omitempty"`
	Weight string      `json:"weight,omitempty"`
	Subtle bool        `json:"isSubtle,omitempty"`
	Select *cardAction `json:"selectAction,omitempty"`
}

type cardBlock struct {
	Type    string     `json:"type"`
	Spacing string     `json:"spacing,omitempty"`
	Inlines []cardText `json:"inlines"`
}

type adaptiveCard struct {
	Schema   string            `json:"$schema"`
	Type     string            `json:"type"`
	Version  string            `json:"version"`
	Speak    string            `json:"speak"`
	Fallback string            `json:"fallbackText"`
	Teams    map[string]string `json:"msteams"`
	Body     []cardBlock       `json:"body"`
	Actions  []cardAction      `json:"actions,omitempty"`
}

type cardAttachment struct {
	ContentType string       `json:"contentType"`
	ContentURL  *string      `json:"contentUrl"`
	Content     adaptiveCard `json:"content"`
}

type teamsMessage struct {
	Type        string           `json:"type"`
	Attachments []cardAttachment `json:"attachments"`
}

func (s Spec) checkURL(raw string) error {
	if err := CheckURL(raw); err != nil || s.Type != TypeTeams {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("is not a usable URL")
	}
	if host := strings.ToLower(u.Hostname()); strings.HasSuffix(host, ".webhook.office.com") || host == "outlook.office.com" || host == "outlook.office365.com" {
		return errors.New("is the address of an Office 365 connector, which Microsoft retired: create a webhook in the Workflows app of Teams")
	}
	return nil
}

func openURL(title, address string) *cardAction {
	if !strings.HasPrefix(address, "https://") {
		return nil
	}
	return &cardAction{Type: "Action.OpenUrl", Title: title, URL: address}
}

func block(spacing string, texts ...cardText) cardBlock {
	for i := range texts {
		texts[i].Type = "TextRun"
	}
	return cardBlock{Type: "RichTextBlock", Spacing: spacing, Inlines: texts}
}

func headline(p Payload) string {
	switch {
	case p.Event == EventTest:
		return testNote
	case p.Followed != nil:
		return endHeadline(p)
	case p.BrokenTests != nil:
		return plural(p.BrokenTests.Total, "test broke", "tests broke") + " in " + p.Run.Repo
	case p.FlakyRate != nil:
		return fmt.Sprintf("The flaky rate of %s is %s%%, above %d%%", p.Run.Repo, percent(p.FlakyRate.Percent), p.FlakyRate.Above)
	case p.Event == EventRegression:
		return "A run of " + p.Run.Repo + " has a regression"
	case p.Event == EventFinding:
		return "A run of " + p.Run.Repo + " has " + plural(len(p.Findings), "finding", "findings")
	}
	return "A run failed in " + p.Run.Repo
}

func cardLines(p Payload) (head []cardBlock, lines []cardBlock, more int) {
	where := fmt.Sprintf("#%d %s", p.Run.ID, clip(p.Run.Workflow, 100))
	if p.Run.Branch != "" {
		where += " on " + clip(p.Run.Branch, 100)
	}
	if p.Run.Conclusion != "" {
		where += ", " + clip(p.Run.Conclusion, 30)
	}
	head = []cardBlock{block("", cardText{Text: headline(p), Size: "medium", Weight: "bolder"})}
	if p.Event == EventTest {
		return head, nil, 0
	}
	head = append(head, block("none", cardText{Text: where, Subtle: true}))
	if p.FindingsUnread && p.BrokenTests == nil && p.FlakyRate == nil {
		head = append(head, block("", cardText{Text: unreadNote}))
	}
	say, tests, more := testLines(p)
	if p.FlakyRate != nil {
		head = append(head, block("", cardText{Text: say}))
	}
	for _, t := range tests {
		lines = append(lines, block("small", cardText{Text: t.name, Select: openURL("", t.url)}, cardText{Text: ", " + t.note, Subtle: true}))
	}
	for i, f := range p.Findings {
		if i == maxTests {
			more = len(p.Findings) - maxTests
			break
		}
		what, happened := f.said()
		lines = append(lines, block("small", cardText{Text: clip(f.Severity, 20) + " " + clip(f.Detector, 40) + ": ", Weight: "bolder"}, cardText{Text: clip(what, 300)}))
		if happened != "" {
			lines = append(lines, block("none", cardText{Text: clip(happened, 300), Subtle: true}))
		}
	}
	return head, lines, more
}

func cardParts(p Payload) (head, lines []cardBlock, more int, actions []cardAction) {
	if p.Followed != nil {
		head, actions = cardEnd(p)
		return head, nil, 0, actions
	}
	head, lines, more = cardLines(p)
	if a := openURL("Open the run", p.Run.URL); a != nil {
		actions = append(actions, *a)
	}
	return head, lines, more, actions
}

func teamsBody(p Payload) ([]byte, error) {
	head, lines, more, actions := cardParts(p)
	card := adaptiveCard{
		Schema: cardSchema, Type: "AdaptiveCard", Version: cardVersion, Speak: headline(p), Fallback: headline(p), Teams: map[string]string{"width": "Full"},
		Actions: actions,
	}
	for {
		card.Body = append(append([]cardBlock{}, head...), lines...)
		if more > 0 {
			card.Body = append(card.Body, block("small", cardText{Text: fmt.Sprintf("and %d more", more), Subtle: true}))
		}
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(teamsMessage{Type: "message", Attachments: []cardAttachment{{ContentType: cardType, Content: card}}}); err != nil {
			return nil, err
		}
		if b.Len() <= teamsLimit || len(lines) == 0 {
			return bytes.TrimSpace(b.Bytes()), nil
		}
		lines, more = lines[:len(lines)-1], more+1
	}
}

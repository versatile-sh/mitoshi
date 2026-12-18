package tui

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const maxOSC52 = 100000

func osc52(payload []byte, tmux bool) (string, error) {
	enc := base64.StdEncoding.EncodeToString(payload)
	if len(enc) > maxOSC52 {
		return "", errors.New("analysis is too large for the clipboard escape")
	}
	seq := "\x1b]52;c;" + enc + "\x07"
	if tmux {
		seq = "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	return seq, nil
}

func analysisJSON(a model.Analysis) ([]byte, error) {
	return json.MarshalIndent(a, "", "  ")
}

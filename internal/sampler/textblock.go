package sampler

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	blockOpen    = "<!-- va:samples "
	blockClose   = " -->"
	maxTextChars = 60000
	suiteShare   = 4
	maxDecoded   = 64 << 20
)

// EncodeText packs samples into a check-run text block of at most limit characters, halving the point count until it fits.
// The newest sample always stays when it says where a browser suite stands, which may take a quarter of the text.
func EncodeText(samples []model.Sample, limit int) (string, error) {
	if limit <= 0 {
		limit = maxTextChars
	}
	var newest []model.Sample
	if last := len(samples) - 1; last >= 0 && samples[last].Progress != nil && samples[last].Progress.Suite != nil {
		s, err := light(samples[last], limit/suiteShare)
		if err != nil {
			return "", err
		}
		samples, newest = samples[:last], []model.Sample{s}
	}
	points := len(samples)
	for {
		text, err := encodeBlock(append(Downsample(samples, points), newest...))
		if err != nil {
			return "", err
		}
		if len(text) <= limit {
			return text, nil
		}
		if points <= 2 {
			return "", errors.New("sampler: one sample exceeds the text limit")
		}
		points /= 2
	}
}

func light(s model.Sample, limit int) (model.Sample, error) {
	for {
		text, err := encodeBlock([]model.Sample{s})
		suite := *s.Progress.Suite
		rows, running, ended := len(suite.Trouble), len(suite.Running), len(suite.Finished)
		if err != nil || len(text) <= limit || rows+running+ended == 0 {
			return s, err
		}
		suite.Trouble, suite.TroubleMore = suite.Trouble[:rows/2], suite.TroubleMore+rows-rows/2
		suite.Running, suite.Finished = suite.Running[:running/2], suite.Finished[ended-ended/2:]
		s = suited(s, &suite)
	}
}

func encodeBlock(samples []model.Sample) (string, error) {
	var raw bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&raw, gzip.BestCompression)
	enc := json.NewEncoder(zw)
	for i := range samples {
		if err := enc.Encode(&samples[i]); err != nil {
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return blockOpen + base64.StdEncoding.EncodeToString(raw.Bytes()) + blockClose, nil
}

// DecodeText extracts the samples of a text produced by EncodeText; text without a block yields none.
func DecodeText(text string) ([]model.Sample, error) {
	_, rest, ok := strings.Cut(text, blockOpen)
	if !ok {
		return nil, nil
	}
	payload, _, ok := strings.Cut(rest, blockClose)
	if !ok {
		return nil, errors.New("sampler: unterminated sample block")
	}
	gz, err := base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return ReadNDJSON(io.LimitReader(zr, maxDecoded))
}

// ReadNDJSON decodes one model.Sample per line, stopping with the samples read so far at the first malformed one.
func ReadNDJSON(r io.Reader) ([]model.Sample, error) {
	var out []model.Sample
	dec := json.NewDecoder(r)
	for {
		var s model.Sample
		err := dec.Decode(&s)
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out = append(out, s)
		if len(out) >= maxRunSamples {
			return out, nil
		}
	}
}

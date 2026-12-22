package e2ereport

import (
	"path"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var mediaTypes = map[string]struct{ kind, mime string }{
	".png":  {model.E2EMediaImage, "image/png"},
	".jpg":  {model.E2EMediaImage, "image/jpeg"},
	".jpeg": {model.E2EMediaImage, "image/jpeg"},
	".webp": {model.E2EMediaImage, "image/webp"},
	".gif":  {model.E2EMediaImage, "image/gif"},
	".webm": {model.E2EMediaVideo, "video/webm"},
	".mp4":  {model.E2EMediaVideo, "video/mp4"},
}

func newMedia(name, contentType, file string, embedded bool) model.E2EMedia {
	file = strings.ReplaceAll(file, `\`, "/")
	ext := strings.ToLower(path.Ext(file))
	m := model.E2EMedia{Kind: model.E2EMediaOther, Name: line(name), Loc: model.E2EMediaLoc{Entry: file}}
	if t, ok := mediaTypes[ext]; ok {
		m.Kind, m.ContentType, m.Inline = t.kind, t.mime, true
	} else {
		for _, t := range mediaTypes {
			if t.mime == contentType {
				m.Kind, m.ContentType, m.Inline = t.kind, t.mime, true
				break
			}
		}
	}
	switch base := strings.ToLower(path.Base(file)); {
	case isRecording(base):
		m.Kind, m.ContentType = model.E2EMediaReplay, "application/x-ndjson"
	case base == "trace.zip", name == "trace" && (ext == ".zip" || contentType == "application/zip"):
		m.Kind, m.ContentType = model.E2EMediaTrace, "application/zip"
	}
	if m.Name == "" || (!strings.Contains(m.Name, ".") && file != "" && len(path.Base(file)) < 40) {
		m.Name = line(path.Base(file))
	}
	stem := strings.TrimSuffix(line(name), path.Ext(line(name)))
	for _, role := range []string{model.E2ERoleExpected, model.E2ERoleActual, model.E2ERoleDiff} {
		if base, ok := strings.CutSuffix(stem, "-"+role); ok && base != "" && m.Kind == model.E2EMediaImage {
			m.Group, m.Role = base, role
		}
	}
	if embedded {
		m.Reason = model.E2EMediaEmbedded
	}
	return m
}

func isRecording(name string) bool { return strings.HasSuffix(name, ".replay.ndjson") }

func internalAttachment(name string) bool { return strings.HasPrefix(name, "_") }

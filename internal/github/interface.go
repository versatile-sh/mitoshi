package github

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"slices"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

const (
	cacheKindInterface = "artifact-interface-1"
	maxInterfaceReads  = 64
)

var (
	interfaceGlobs = []string{"*interface*", "*a11y*", "*accessib*", "*axe*", "*pa11y*"}

	_ model.UISource = (*DiagSource)(nil)
)

// UIReport reads what the tests of one run attempt left about the interface: the files of the collectors and the results of accessibility tools, from the
// artifacts whose names match globs or say interface, a11y, accessibility, axe or pa11y. What an artifact held is cached by its id.
func (d *DiagSource) UIReport(ctx context.Context, run model.Run, globs []string) (model.UIReport, error) {
	base, err := repoPath(run.Repo)
	if err != nil {
		return model.UIReport{}, err
	}
	list, left, err := d.listArtifacts(ctx, base, run.ID)
	if err != nil {
		return model.UIReport{}, err
	}
	globs = append(slices.Clone(globs), interfaceGlobs...)
	uploads, _, err := d.uploadsOf(ctx, run, slices.DeleteFunc(list, func(a wireRunArtifact) bool { return !MatchArtifact(globs, a.Name) }))
	if err != nil {
		return model.UIReport{}, err
	}
	var parts []*uicover.Artifact
	var unread []model.CoverageNote
	reads := 0
	for _, a := range uploads {
		if err := ctx.Err(); err != nil {
			return model.UIReport{}, err
		}
		part, reason := d.interfaceOf(ctx, run.Repo, base, a.wireRunArtifact, &reads)
		if part != nil {
			part.Name = a.Name
			parts = append(parts, part)
		}
		if reason != "" {
			unread = append(unread, model.CoverageNote{Reason: reason, Artifact: a.Name, Count: 1})
		}
	}
	rep := uicover.Report(parts)
	if left > 0 {
		rep.Notes = append(rep.Notes, model.CoverageNote{Reason: model.SkipTooManyArtifacts, Count: left})
	}
	for _, n := range unread {
		if mayHoldInterface(n, rep) {
			rep.Notes = append(rep.Notes, n)
		}
	}
	return rep, ctx.Err()
}

func mayHoldInterface(n model.CoverageNote, rep model.UIReport) bool {
	if MatchArtifact(interfaceGlobs, n.Artifact) {
		return true
	}
	plain := func(name string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) {
				return -1
			}
			return r
		}, name)
	}
	likeOne := func(source string) bool { return plain(source) == plain(n.Artifact) }
	return !rep.Empty() && (n.Reason == model.SkipFailed || slices.ContainsFunc(rep.Sources, likeOne))
}

func (d *DiagSource) interfaceOf(ctx context.Context, repo, base string, a wireRunArtifact, reads *int) (part *uicover.Artifact, skipped string) {
	if part, ok := d.savedInterface(ctx, repo, a.ID); ok {
		return part, ""
	}
	switch {
	case a.Expired:
		return nil, model.SkipExpired
	case a.Size > MaxE2EArtifact:
		return nil, model.SkipTooLarge
	case *reads >= maxInterfaceReads:
		return nil, model.SkipTooManyArtifacts
	}
	*reads++
	t := turn{slots: e2eSeats}
	defer t.free()
	got, err := d.artifactTests(ctx, repo, base, a, &t)
	if err != nil {
		return got.UI, skipReason(err)
	}
	return got.UI, ""
}

func (d *DiagSource) savedInterface(ctx context.Context, repo string, id int64) (*uicover.Artifact, bool) {
	raw, ok := d.c.Saved(ctx, cacheKindInterface, d.testsKey(repo, id))
	if !ok {
		return nil, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	var got uicover.Artifact
	if json.UnmarshalRead(zr, &got, savedJSON) != nil {
		return nil, false
	}
	return &got, true
}

func (d *DiagSource) saveInterface(ctx context.Context, repo string, id int64, got *uicover.Artifact) {
	var out bytes.Buffer
	zw, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil || json.MarshalWrite(zw, got, savedJSON) != nil || zw.Close() != nil || out.Len() > maxSavedArtifact {
		return
	}
	d.c.Save(ctx, cacheKindInterface, d.testsKey(repo, id), out.Bytes())
}

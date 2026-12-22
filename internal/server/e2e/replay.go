package e2e

import (
	"context"
	"errors"
	"os"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	maxRecording = 512 << 20
	fetchedWhole = 32 << 20
)

// ErrNoReplay reports a test, or an attempt of it, that has no trace and no recording.
var ErrNoReplay = errors.New("e2e: the attempt was not recorded")

// LastRecorded asks for the last attempt that has a recording.
const LastRecorded = -1

// ReplayOf names the recording to open: an item among the media of the test or, without Media, the one of attempt Retry.
type ReplayOf struct {
	Test, Media string
	Retry       int
}

func recorded(m model.E2EMedia) bool {
	return m.Kind == model.E2EMediaTrace || m.Kind == model.E2EMediaReplay
}

func replayable(m model.E2EMedia) bool {
	return recorded(m) && (m.Available || m.Reason == model.E2EMediaTooLarge && m.SizeBytes <= maxRecording)
}

func recordingOf(d model.E2ETestDetail, of ReplayOf) (m model.E2EMedia, retry int, ok bool) {
	for _, a := range slices.Backward(d.Attempts) {
		for _, m := range a.Media {
			if recorded(m) && (m.ID == of.Media || of.Media == "" && (of.Retry == LastRecorded || of.Retry == a.Retry)) {
				return m, a.Retry, true
			}
		}
	}
	return model.E2EMedia{}, 0, false
}

func (s *Service) unopenable(m model.E2EMedia) error {
	reason := s.refusal(m)
	if reason == model.E2EMediaTooLarge && m.SizeBytes <= maxRecording {
		return nil
	}
	return refused(reason)
}

// Replay opens the recording of one attempt of a test, or shares it while it is open. The answer is ErrOpening when ctx ends before the recording is here.
func (s *Service) Replay(ctx context.Context, run model.Run, of ReplayOf) (*Replay, error) {
	key := func(media string) string { return keyOf(run.RunRef) + "\x00" + of.Test + "\x00" + media }
	if r := s.replays.held(key(of.Media)); r != nil {
		if err := s.unopenable(r.Media); err != nil {
			r.Release()
			return nil, err
		}
		return r, nil
	}
	d, ok, err := s.detail(ctx, run, of.Test)
	if err != nil {
		return nil, err
	}
	asked, retry, found := recordingOf(d, of)
	if !ok || !found {
		return nil, ErrNoReplay
	}
	m, src, err := s.item(ctx, run, asked.ID)
	if err == nil {
		err = s.unopenable(m)
	}
	if err != nil {
		return nil, err
	}
	return s.replays.get(ctx, key(m.ID), func(ctx context.Context) (*Replay, error) {
		f, err := s.media.recording(ctx, src, run.Repo, m.Loc)
		if err != nil {
			return nil, unopened(err)
		}
		reader, err := replay.Open(ctx, f, replay.Options{Dir: s.media.parent, Spec: d.Test.Spec})
		if err != nil {
			return nil, err
		}
		return &Replay{Reader: reader, Media: m, Retry: retry}, nil
	})
}

type inPlace struct {
	zipfetch.File
	archive zipfetch.File
}

func (f inPlace) Close() error { return errors.Join(f.File.Close(), f.archive.Close()) }

func (c *mediaCache) recording(ctx context.Context, src model.E2ESource, repo string, loc model.E2EMediaLoc) (zipfetch.File, error) {
	if err := os.MkdirAll(c.parent, 0o700); err != nil {
		return nil, err
	}
	key := cacheKey(repo, loc.ArtifactID, loc.Entry, loc.Inner)
	if f := c.held(key); f != nil {
		return whole(f)
	}
	archive, err := src.OpenArtifact(ctx, repo, loc.ArtifactID, loc.ArtifactSize)
	if err != nil {
		return nil, err
	}
	holder, name, f, err := inside(archive, loc)
	if err == nil && f != nil && f.Size() > fetchedWhole {
		return inPlace{f, archive}, nil
	}
	defer func() { _ = archive.Close() }()
	if err != nil {
		return nil, err
	}
	if holder == nil {
		got, err := c.unpack(ctx, src, repo, loc, maxRecording)
		if err != nil {
			return nil, err
		}
		return whole(got)
	}
	got, err := c.fetch(ctx, key, func(ctx context.Context) error {
		return c.working(ctx, func() error { return c.member(holder, name, key, maxRecording) })
	})
	if err != nil {
		return nil, err
	}
	return whole(got)
}

func inside(archive zipfetch.File, loc model.E2EMediaLoc) (holder zipfetch.File, name string, f zipfetch.File, err error) {
	x, err := zipfetch.NewIndex(archive)
	if err != nil {
		return nil, "", nil, err
	}
	f, stored := x.Stored(loc.Entry)
	if loc.Inner == "" {
		return archive, loc.Entry, f, nil
	}
	if !stored {
		return nil, "", nil, nil
	}
	if x, err = zipfetch.NewIndex(f); err != nil {
		return nil, "", nil, err
	}
	inner, _ := x.Stored(loc.Inner)
	return f, loc.Inner, inner, nil
}

func whole(f *os.File) (zipfetch.File, error) {
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return sized{f, info.Size()}, nil
}

package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	traceID     = "11111111111111111111111111111111"
	recordingID = "22222222222222222222222222222222"
	padding     = 40 << 20
)

type entry struct {
	name   string
	body   []byte
	method uint16
}

func archiveOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: e.method})
		if err == nil {
			_, err = w.Write(e.body)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "replay", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func grown(t *testing.T, trace []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(trace), int64(len(trace)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, e := range zr.File {
		if i == len(zr.File)/2 {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: "resources/film", Method: zip.Store})
			if err == nil {
				_, err = w.Write(make([]byte, padding))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Copy(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type ranged struct {
	model.Source
	sources.DiagSource
	archive []byte
	loc     model.E2EMediaLoc
	opens   atomic.Int32
	bytes   atomic.Int64
}

func (r *ranged) E2EReport(_ context.Context, run model.Run, _ []string) (model.E2ERecord, error) {
	media := func(id, kind string, loc model.E2EMediaLoc) model.E2EMedia {
		loc.ArtifactID, loc.ArtifactSize = 9, int64(len(r.archive))
		return model.E2EMedia{ID: id, Kind: kind, Name: kind, Available: true, SizeBytes: 200 << 20, Loc: loc}
	}
	t := model.E2ETest{ID: "t", Spec: "tests/checkout.spec.ts", TitlePath: []string{"pays"}, Outcome: model.E2EFailed}
	return model.E2ERecord{Ref: run.RunRef, Runs: []model.E2ERunRecord{{
		Run: model.E2ERun{Framework: "playwright", Tests: []model.E2ETest{t}},
		Tests: []model.E2ETestRecord{{Test: t, Attempts: []model.E2EAttempt{
			{Retry: 0, Media: []model.E2EMedia{media("a", model.E2EMediaImage, model.E2EMediaLoc{Entry: "a.png"}), media(traceID, model.E2EMediaTrace, r.loc)}},
			{Retry: 1, Media: []model.E2EMedia{media("b", model.E2EMediaImage, model.E2EMediaLoc{Entry: "b.png"})}},
		}}},
	}}}, nil
}

func (r *ranged) OpenArtifact(ctx context.Context, _ string, _, size int64) (model.ArtifactFile, error) {
	r.opens.Add(1)
	return zipfetch.NewRemote(ctx, size, func(ctx context.Context, from, to int64) ([]byte, error) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		r.bytes.Add(to - from + 1)
		return bytes.Clone(r.archive[from : to+1]), nil
	}), nil
}

func steppedThrough(t *testing.T, s *Service, of ReplayOf) {
	t.Helper()
	r, err := s.Replay(t.Context(), run(model.StatusCompleted, time.Now()), of)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Release()
	doc := r.Replay()
	if len(doc.Steps) != 18 || doc.Failed != 18 || r.Retry != 0 || r.Media.ID != traceID || doc.Files[0].Path != "tests/checkout.spec.ts" {
		t.Fatalf("%d steps, failed %d, retry %d, media %s, files %+v", len(doc.Steps), doc.Failed, r.Retry, r.Media.ID, doc.Files)
	}
	page, err := r.Page(doc.Steps[doc.Failed-1].Before)
	if err != nil || !strings.Contains(string(page), "Payment pending") {
		t.Fatalf("the page of the failed step: %d bytes, %v", len(page), err)
	}
}

func TestALargeTraceIsNotDownloadedToShowAStep(t *testing.T) {
	t.Parallel()
	trace := fixture(t, "checkout-1.zip")
	large := grown(t, trace)
	film := entry{"resources/film.webm", bytes.Repeat([]byte("film"), padding/4), zip.Store}
	for name, tc := range map[string]struct {
		archive []byte
		loc     model.E2EMediaLoc
		most    int64
	}{
		"a trace in an artifact that is not compressed": {
			archiveOf(t, entry{"results/trace.zip", large, zip.Store}), model.E2EMediaLoc{Entry: "results/trace.zip"}, 3 << 20,
		},
		"a trace in a report in such an artifact": {
			archiveOf(t, entry{"report-1.zip", archiveOf(t, film, entry{"resources/abc.zip", large, zip.Store}), zip.Store}),
			model.E2EMediaLoc{Entry: "report-1.zip", Inner: "resources/abc.zip"}, 3 << 20,
		},
		"a trace that the report compressed again": {
			archiveOf(t, entry{"report-1.zip", archiveOf(t, film, entry{"resources/abc.zip", trace, zip.Deflate}), zip.Store}),
			model.E2EMediaLoc{Entry: "report-1.zip", Inner: "resources/abc.zip"}, 3 << 20,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := &ranged{archive: tc.archive, loc: tc.loc}
			s, _ := setup(t, &source{}, nil)
			s.cfg.Source = src
			steppedThrough(t, s, ReplayOf{Test: "t", Media: traceID})
			if got := src.bytes.Load(); got > tc.most || len(tc.archive) < padding {
				t.Errorf("%d of %d bytes were fetched", got, len(tc.archive))
			}
		})
	}
}

func TestARecordingInACompressedArtifactIsFetchedOnce(t *testing.T) {
	t.Parallel()
	report := archiveOf(t, entry{"resources/abc.zip", fixture(t, "checkout-1.zip"), zip.Deflate})
	src := &ranged{archive: archiveOf(t, entry{"report-1.zip", report, zip.Deflate}), loc: model.E2EMediaLoc{Entry: "report-1.zip", Inner: "resources/abc.zip"}}
	s, _ := setup(t, &source{}, nil)
	s.cfg.Source = src
	steppedThrough(t, s, ReplayOf{Test: "t", Media: traceID})
	steppedThrough(t, s, ReplayOf{Test: "t", Retry: LastRecorded})
	opens := src.opens.Load()
	s.replays.mu.Lock()
	for len(s.replays.open) > 0 {
		s.replays.drop(0)
	}
	s.replays.mu.Unlock()
	steppedThrough(t, s, ReplayOf{Test: "t", Media: traceID})
	if src.opens.Load() != opens {
		t.Errorf("the artifact was opened %d times, then %d", opens, src.opens.Load())
	}
}

func TestOnlyARecordedAttemptOpens(t *testing.T) {
	t.Parallel()
	src := &ranged{archive: archiveOf(t, entry{"trace.zip", []byte("PK\x03\x04 cut"), zip.Store}, entry{"a.png", []byte("x"), zip.Store}), loc: model.E2EMediaLoc{Entry: "trace.zip"}}
	s, _ := setup(t, &source{}, nil)
	s.cfg.Source = src
	r := run(model.StatusCompleted, time.Now())
	for name, tc := range map[string]struct {
		of   ReplayOf
		want error
	}{
		"another test":                {ReplayOf{Test: "x", Media: traceID}, ErrNoReplay},
		"an attempt without one":      {ReplayOf{Test: "t", Retry: 1}, ErrNoReplay},
		"a picture":                   {ReplayOf{Test: "t", Media: "a"}, ErrNoReplay},
		"an id of nothing":            {ReplayOf{Test: "t", Media: recordingID}, ErrNoReplay},
		"a file that is not a trace":  {ReplayOf{Test: "t", Media: traceID}, replay.ErrDamaged},
		"the same file asked in turn": {ReplayOf{Test: "t", Retry: 0}, replay.ErrDamaged},
	} {
		if got, err := s.Replay(t.Context(), r, tc.of); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	d, _, err := s.Test(t.Context(), r, "t")
	if err != nil {
		t.Fatal(err)
	}
	if m := d.Attempts[0].Media; m[0].Replay || !m[1].Replay || m[1].Available || m[1].Reason != model.E2EMediaTooLarge {
		t.Errorf("a trace of 200 MB opens step by step and is not a download: %+v", m)
	}
	s.cfg.Media = func() bool { return false }
	if _, err := s.Replay(t.Context(), r, ReplayOf{Test: "t", Media: traceID}); !errors.Is(err, ErrMediaDisabled) {
		t.Errorf("with media turned off: %v", err)
	}
}

const smallRecording = `{"type":"replay","format":"mitoshi.replay/1","tool":"webdriverio"}
{"type":"step","id":1,"at":0,"kind":"action","name":"open"}
{"type":"end","id":1,"at":5}
{"type":"done","at":5}
`

type closing struct {
	zipfetch.File
	closed *atomic.Int32
}

func (c closing) Close() error {
	c.closed.Add(1)
	return c.File.Close()
}

func opener(closed *atomic.Int32, before func(ctx context.Context) error) openFunc {
	return func(ctx context.Context) (*Replay, error) {
		if before != nil {
			if err := before(ctx); err != nil {
				return nil, err
			}
		}
		r, err := replay.Open(ctx, closing{zipfetch.Bytes([]byte(smallRecording)), closed}, replay.Options{})
		if err != nil {
			return nil, err
		}
		return &Replay{Reader: r}, nil
	}
}

func opened(t *testing.T, c *replays, key string, open openFunc) *Replay {
	t.Helper()
	r, err := c.get(t.Context(), key, open)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAnOpenRecordingIsSharedAndClosedWhenNobodyUsesIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var closed atomic.Int32
		c := newReplays(discard())
		first := opened(t, c, "a", opener(&closed, nil))
		second := opened(t, c, "a", opener(&closed, func(context.Context) error { return errors.New("opened again") }))
		if first != second {
			t.Error("two readers of one recording")
		}
		first.Release()
		time.Sleep(2 * replayIdle)
		synctest.Wait()
		if closed.Load() != 0 || c.held("a") == nil {
			t.Fatal("closed while it is used")
		}
		second.Release()
		time.Sleep(replayIdle - time.Second)
		if closed.Load() != 0 {
			t.Fatal("closed too early")
		}
		second.Release()
		time.Sleep(replayIdle + time.Second)
		synctest.Wait()
		if closed.Load() != 1 || c.held("a") != nil {
			t.Errorf("closed %d times", closed.Load())
		}
	})
}

func TestTheRecordingUsedLongestAgoMakesRoom(t *testing.T) {
	t.Parallel()
	var closed atomic.Int32
	c := newReplays(discard())
	defer c.close()
	names := []string{"a", "b", "c", "d"}
	busy := opened(t, c, names[0], opener(&closed, nil))
	for _, name := range names[1:] {
		opened(t, c, name, opener(&closed, nil)).Release()
	}
	opened(t, c, "e", opener(&closed, nil)).Release()
	if len(c.open) != openReplays || c.held("a") != nil || closed.Load() != 0 {
		t.Fatalf("%d open, %d closed: the one in use must stay readable", len(c.open), closed.Load())
	}
	busy.Release()
	opened(t, c, "f", opener(&closed, nil)).Release()
	if closed.Load() != 2 {
		t.Errorf("%d closed", closed.Load())
	}
	c.close()
	if closed.Load() != 6 {
		t.Errorf("%d closed at the end", closed.Load())
	}
	if _, err := c.get(t.Context(), "g", opener(&closed, nil)); !errors.Is(err, ErrOpening) {
		t.Errorf("after the end: %v", err)
	}
}

func TestASlowRecordingAnswersLater(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var closed, calls atomic.Int32
		c := newReplays(discard())
		slow := opener(&closed, func(ctx context.Context) error {
			calls.Add(1)
			time.Sleep(time.Minute)
			return ctx.Err()
		})
		for range 2 {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			if _, err := c.get(ctx, "a", slow); !errors.Is(err, ErrOpening) {
				t.Errorf("err = %v", err)
			}
			cancel()
		}
		opened(t, c, "a", slow).Release()
		if calls.Load() != 1 {
			t.Errorf("fetched %d times", calls.Load())
		}
		stuck := func(ctx context.Context) error {
			<-ctx.Done()
			return nil
		}
		if _, err := c.get(t.Context(), "b", opener(&closed, stuck)); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("a recording that never comes: %v", err)
		}
		c.close()
		synctest.Wait()
		if closed.Load() != 2 {
			t.Errorf("%d closed", closed.Load())
		}
	})
}

func TestAPanicOfTheReaderIsADamagedRecording(t *testing.T) {
	t.Parallel()
	c := newReplays(discard())
	defer c.close()
	if _, err := c.get(t.Context(), "a", func(context.Context) (*Replay, error) { panic("boom") }); !errors.Is(err, replay.ErrDamaged) {
		t.Errorf("err = %v", err)
	}
	if _, err := c.get(t.Context(), "a", func(context.Context) (*Replay, error) { return nil, io.ErrUnexpectedEOF }); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("err = %v", err)
	}
}

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

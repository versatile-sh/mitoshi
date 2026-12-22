package sampler

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/progress"
)

type loop struct {
	col      Collector
	file     *os.File
	w        *bufio.Writer
	enc      *json.Encoder
	relay    Relay
	tail     *progress.Tailer
	jobID    int64
	seq      int64
	stopFile string
	markFile string
	now      func() time.Time
	warn     io.Writer
	writeBad bool
	self     func() *model.Overhead
}

func (l *loop) tick() {
	s := l.col.Collect(l.now())
	s.JobID, s.Seq = l.jobID, l.seq
	l.seq++
	s.Step = readMark(l.markFile)
	if l.tail != nil {
		s.Progress = l.tail.Poll()
	}
	if tr, ok := l.relay.(TestsRelay); ok && l.tail != nil {
		if b := l.tail.Tests(); b != nil {
			b.JobID = l.jobID
			tr.PushTests(*b)
		}
	}
	if l.self != nil {
		s.Overhead = l.self()
	}
	if err := l.write(s); err != nil && !l.writeBad {
		l.writeBad = true
		warnf(l.warn, "cannot write samples: %v", err)
	}
	l.relay.Push(l.withSuite(s))
}

func (l *loop) withSuite(s model.Sample) model.Sample {
	if _, batches := l.relay.(TestsRelay); batches || s.Progress == nil {
		return s
	}
	p := *s.Progress
	p.Suite = l.tail.Suite()
	s.Progress = &p
	return s
}

func (l *loop) write(s model.Sample) error {
	if err := l.enc.Encode(&s); err != nil {
		return err
	}
	return l.w.Flush()
}

func (l *loop) stopRequested() bool {
	if l.stopFile == "" {
		return false
	}
	_, err := os.Stat(l.stopFile)
	return err == nil
}

func (l *loop) run(ctx context.Context, ticks <-chan time.Time) {
	l.tick()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			if l.stopRequested() {
				return
			}
			l.tick()
		}
	}
}

func (l *loop) finish(ctx context.Context) {
	l.tick()
	_ = l.w.Flush()
	_ = l.file.Sync()
	_ = l.file.Close()
	_ = l.col.Close()
	l.relay.Close(ctx)
}

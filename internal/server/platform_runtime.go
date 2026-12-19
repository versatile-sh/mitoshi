package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	workerCount    = 2
	workerBacklog  = 256
	ingestAttempts = 4
	ingestWait     = 15 * time.Second
	sealIdleAfter  = time.Hour
	sealEvery      = 15 * time.Minute
	blobSweepEvery = time.Hour
	taskTimeout    = 2 * time.Minute
)

// PlatformRuntime is the team-platform services behind the handlers: the blob store, the job log index and the sealing of finished jobs' samples. A nil runtime means none of them is configured.
type PlatformRuntime struct {
	Blobs    blob.Store
	Counters *blob.Counters
	Logs     *logs.Service
	Presign  PresignSettings

	Queue queue.Queue

	AfterIngest func(repo string)

	sealer  store.SampleSealer
	sweeper *blob.Sweeper
	source  func(repo string) (diagSource, bool)
	log     *slog.Logger
	tasks   chan func(context.Context)
	sealed  atomic.Uint64
	dropped atomic.Uint64
	wg      sync.WaitGroup
}

// PresignSettings bound presigned downloads: the lifetime of a signed URL and the size above which a download may be redirected to the store.
type PresignSettings struct {
	TTL           time.Duration
	ProxyMaxBytes int64
}

func newPlatformRuntime(ctx context.Context, cfg Config, st model.Store, q queue.Queue, getenv func(string) string, source func(repo string) (diagSource, bool), log *slog.Logger) (*PlatformRuntime, error) {
	p := &PlatformRuntime{log: log, source: source, Queue: q, tasks: make(chan func(context.Context), workerBacklog)}
	if s, ok := st.(store.SampleSealer); ok {
		p.sealer = s
	}
	b := cfg.Platform.Blobs
	if b.enabled() {
		raw, err := b.open(ctx, getenv)
		if err != nil {
			return nil, fmt.Errorf("blobs: %w", err)
		}
		p.Counters = blob.NewCounters()
		p.Blobs = blob.Metered(raw, p.Counters)
		p.Presign = PresignSettings{TTL: b.presignTTL(), ProxyMaxBytes: b.proxyMax()}
		refs, hasRefs := store.BlobRefs(st)
		idx, hasIdx := store.LogIndex(st)
		if hasRefs {
			p.sweeper = &blob.Sweeper{Store: p.Blobs, Refs: refs}
		}
		if mode := cfg.Platform.logMode(); hasIdx && mode != logs.ModeOff {
			p.Logs = &logs.Service{Blobs: p.Blobs, Index: idx, Mode: mode, Retention: days(cfg.Retention.LogsDays)}
		}
	}
	if p.sealer == nil && p.Blobs == nil {
		return nil, nil
	}
	if err := p.registerHandlers(); err != nil {
		return nil, err
	}
	return p, nil
}

func chainCompleted(fns ...func(model.RunView)) func(model.RunView) {
	var live []func(model.RunView)
	for _, f := range fns {
		if f != nil {
			live = append(live, f)
		}
	}
	switch len(live) {
	case 0:
		return nil
	case 1:
		return live[0]
	}
	return func(v model.RunView) {
		for _, f := range live {
			f(v)
		}
	}
}

// Completed returns base followed by the platform's work for a settled run: sealing its samples and storing its job logs.
func (p *PlatformRuntime) Completed(base func(model.RunView)) func(model.RunView) {
	if p == nil {
		return base
	}
	return chainCompleted(base, p.onCompleted)
}

func (p *PlatformRuntime) submit(fn func(context.Context)) {
	select {
	case p.tasks <- fn:
	default:
		p.dropped.Add(1)
	}
}

func (p *PlatformRuntime) onCompleted(v model.RunView) {
	run := v.Run
	if p.sealer != nil {
		p.dispatch(kindSealRun, run.Repo, sealKey(run.RunRef), sealPayload{Ref: run.RunRef}, func(ctx context.Context) { _ = p.sealRun(ctx, run.RunRef) })
	}
	if p.Logs == nil {
		return
	}
	for _, job := range run.Jobs {
		if !p.Logs.Mode.Wants(job) {
			continue
		}
		p.dispatchFetch(run, job)
	}
}

func (p *PlatformRuntime) dispatchFetch(run model.Run, job model.Job) {
	slim := run
	slim.Jobs = nil
	p.dispatch(kindFetchLog, run.Repo, fetchKey(run.RunRef, job.ID), fetchPayload{Run: slim, Job: job}, func(ctx context.Context) { p.fetchAndStoreInline(ctx, run, job) })
}

func (p *PlatformRuntime) sealRun(ctx context.Context, ref model.RunRef) error {
	n, err := p.sealer.SealRun(ctx, ref)
	p.sealed.Add(uint64(n))
	if err != nil {
		p.log.WarnContext(ctx, "seal samples failed", "repo", ref.Repo, "run", ref.ID, "err", err.Error())
	}
	return err
}

func (p *PlatformRuntime) fetchOnce(ctx context.Context, run model.Run, job model.Job) error {
	src, ok := p.source(run.Repo)
	if !ok {
		return nil
	}
	jl, err := src.JobLog(ctx, run.Repo, job.ID, true)
	switch {
	case err == nil:
		return p.storeLog(ctx, run, job, jl)
	case errors.Is(err, model.ErrLogGone):
		return nil
	}
	return err
}

func (p *PlatformRuntime) fetchAndStoreInline(ctx context.Context, run model.Run, job model.Job) {
	for attempt := 1; ; attempt++ {
		err := p.fetchOnce(ctx, run, job)
		switch {
		case err == nil, attempt >= ingestAttempts, ctx.Err() != nil:
			return
		case !errors.Is(err, model.ErrLogNotReady):
			p.log.WarnContext(ctx, "job log fetch failed", "repo", run.Repo, "job", job.ID, "err", err.Error())
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(ingestWait):
		}
	}
}

func (p *PlatformRuntime) storeLog(ctx context.Context, run model.Run, job model.Job, jl model.JobLog) error {
	stored, err := p.Logs.Ingest(ctx, run, job, jl)
	if err != nil {
		p.log.WarnContext(ctx, "store job log failed", "repo", run.Repo, "job", job.ID, "err", err.Error())
	}
	if stored && p.AfterIngest != nil {
		p.AfterIngest(run.Repo)
	}
	return err
}

// StoreLater stores a log that a request just fetched from the source, off the request path. With the queue on it enqueues a fetch of the same job (the client cache serves it); otherwise it drops the work when the backlog is full.
func (p *PlatformRuntime) StoreLater(run model.Run, job model.Job, jl model.JobLog) {
	if p == nil || p.Logs == nil || !p.Logs.Mode.Wants(job) {
		return
	}
	if p.Queue != nil {
		p.dispatchFetch(run, job)
		return
	}
	p.submit(func(ctx context.Context) { _ = p.storeLog(ctx, run, job, jl) })
}

// Run starts the workers and the periodic sealing and sweeping, and returns when ctx ends and the workers have finished.
func (p *PlatformRuntime) Run(ctx context.Context) {
	if p == nil {
		return
	}
	for range workerCount {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case fn := <-p.tasks:
					tctx, cancel := context.WithTimeout(ctx, taskTimeout+ingestAttempts*ingestWait)
					fn(tctx)
					cancel()
				}
			}
		}()
	}
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		p.maintain(ctx)
	}()
	p.wg.Wait()
}

func (p *PlatformRuntime) maintain(ctx context.Context) {
	seal := time.NewTicker(sealEvery)
	defer seal.Stop()
	sweep := time.NewTicker(blobSweepEvery)
	defer sweep.Stop()
	p.tickSeal(ctx)
	p.tickSweep(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-seal.C:
			p.tickSeal(ctx)
		case <-sweep.C:
			p.tickSweep(ctx)
		}
	}
}

func (p *PlatformRuntime) tickSeal(ctx context.Context) {
	if p.sealer == nil {
		return
	}
	if p.Queue != nil {
		p.enqueue(ctx, queue.SystemTenant, kindSealIdle, bucketKey("seal", sealEvery), struct{}{})
		return
	}
	_ = p.sealIdle(ctx)
}

func (p *PlatformRuntime) tickSweep(ctx context.Context) {
	if p.sweeper == nil {
		return
	}
	if p.Queue != nil {
		p.enqueue(ctx, queue.SystemTenant, kindSweepBlobs, bucketKey("sweep", blobSweepEvery), struct{}{})
		return
	}
	_ = p.sweepBlobs(ctx)
}

func (p *PlatformRuntime) sealIdle(ctx context.Context) error {
	n, err := p.sealer.SealIdle(ctx, time.Now(), sealIdleAfter)
	p.sealed.Add(uint64(n))
	if err != nil && ctx.Err() == nil {
		p.log.WarnContext(ctx, "seal idle samples failed", "err", err.Error())
	}
	return err
}

func (p *PlatformRuntime) sweepBlobs(ctx context.Context) error {
	swept, err := p.sweeper.Sweep(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		p.log.WarnContext(ctx, "blob sweep failed", "err", err.Error())
	case swept.Expired+swept.Orphans > 0:
		p.log.InfoContext(ctx, "blob sweep", "expired", swept.Expired, "orphans", swept.Orphans)
	}
	return err
}

func (p *PlatformRuntime) writeMetrics(w io.Writer) {
	if p == nil {
		return
	}
	if p.Counters != nil {
		p.Counters.WriteProm(w)
	}
	var b strings.Builder
	b.WriteString("# HELP mitoshi_samples_sealed_total Jobs whose samples were sealed into one compressed chunk.\n")
	b.WriteString("# TYPE mitoshi_samples_sealed_total counter\n")
	fmt.Fprintf(&b, "mitoshi_samples_sealed_total %d\n", p.sealed.Load())
	b.WriteString("# HELP mitoshi_platform_tasks_dropped_total Background tasks dropped because the backlog was full.\n")
	b.WriteString("# TYPE mitoshi_platform_tasks_dropped_total counter\n")
	fmt.Fprintf(&b, "mitoshi_platform_tasks_dropped_total %d\n", p.dropped.Load())
	_, _ = io.WriteString(w, b.String())
}

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
)

const (
	kindSealRun    = "samples.seal_run"
	kindSealIdle   = "samples.seal_idle"
	kindFetchLog   = "logs.fetch_store"
	kindSweepBlobs = "blobs.sweep"

	enqueueTimeout = 5 * time.Second
)

type sealPayload struct {
	Ref model.RunRef `json:"ref"`
}

type fetchPayload struct {
	Run model.Run `json:"run"`
	Job model.Job `json:"job"`
}

func sealKey(ref model.RunRef) string {
	return fmt.Sprintf("seal:%s/%s/%d/%d", ref.Provider, ref.Repo, ref.ID, ref.Attempt)
}

func fetchKey(ref model.RunRef, jobID int64) string {
	return fmt.Sprintf("log:%s/%s/%d/%d/%d", ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID)
}

func bucketKey(name string, every time.Duration) string {
	return fmt.Sprintf("%s:%d", name, time.Now().Unix()/int64(every.Seconds()))
}

func (p *PlatformRuntime) registerHandlers() error {
	if p.Queue == nil {
		return nil
	}
	handlers := map[string]queue.Handler{kindSealRun: p.handleSealRun, kindSealIdle: p.handleSealIdle, kindFetchLog: p.handleFetchLog, kindSweepBlobs: p.handleSweep}
	for kind, h := range handlers {
		if err := p.Queue.Handle(kind, h); err != nil {
			return fmt.Errorf("platform jobs: %w", err)
		}
	}
	return nil
}

func (p *PlatformRuntime) dispatch(kind, repo, dedupe string, payload any, inline func(context.Context)) {
	if p.Queue != nil {
		tenant, err := logs.TenantOf(repo)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), enqueueTimeout)
			defer cancel()
			if p.enqueue(ctx, tenant, kind, dedupe, payload) {
				return
			}
		}
	}
	p.submit(inline)
}

func (p *PlatformRuntime) enqueue(ctx context.Context, tenant, kind, dedupe string, payload any) bool {
	raw, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	if _, err := p.Queue.Enqueue(ctx, queue.Spec{Tenant: tenant, Kind: kind, Payload: raw, DedupeKey: dedupe}); err != nil {
		if !errors.Is(err, queue.ErrPayloadTooLarge) {
			p.log.WarnContext(ctx, "enqueue platform job failed", "kind", kind, "err", err.Error())
		}
		return false
	}
	return true
}

func (p *PlatformRuntime) handleSealRun(ctx context.Context, j queue.Job) error {
	var in sealPayload
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return queue.Permanent(err)
	}
	if p.sealer == nil {
		return nil
	}
	return p.sealRun(ctx, in.Ref)
}

func (p *PlatformRuntime) handleSealIdle(ctx context.Context, _ queue.Job) error {
	if p.sealer == nil {
		return nil
	}
	return p.sealIdle(ctx)
}

func (p *PlatformRuntime) handleSweep(ctx context.Context, _ queue.Job) error {
	if p.sweeper == nil {
		return nil
	}
	return p.sweepBlobs(ctx)
}

func (p *PlatformRuntime) handleFetchLog(ctx context.Context, j queue.Job) error {
	var in fetchPayload
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return queue.Permanent(err)
	}
	if p.Logs == nil {
		return nil
	}
	return p.fetchOnce(ctx, in.Run, in.Job)
}

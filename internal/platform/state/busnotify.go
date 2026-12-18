package state

import (
	"context"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/platform/bus"
)

const busKindPrefix = "state."

type busNotifier struct {
	bus   bus.Bus
	ctx   context.Context
	local Notifier
	mu    sync.Mutex
	known map[string]bool
}

// NewBusNotifier returns a Notifier over the platform bus: ids only, and a bus resync is delivered as AllIDs on every topic with a subscriber.
func NewBusNotifier(ctx context.Context, b bus.Bus) Notifier {
	n := &busNotifier{bus: b, ctx: ctx, local: NewLocalNotifier(), known: map[string]bool{}}
	events := b.Subscribe(ctx)
	go n.pump(events)
	return n
}

func (n *busNotifier) pump(events <-chan bus.Event) {
	for ev := range events {
		if ev.Resync {
			n.mu.Lock()
			topics := make([]string, 0, len(n.known))
			for t := range n.known {
				topics = append(topics, t)
			}
			n.mu.Unlock()
			for _, t := range topics {
				n.local.Publish(t, AllIDs)
			}
			continue
		}
		if len(ev.Kind) > len(busKindPrefix) && ev.Kind[:len(busKindPrefix)] == busKindPrefix {
			n.local.Publish(ev.Kind[len(busKindPrefix):], ev.ID)
		}
	}
}

func (n *busNotifier) Publish(topic, id string) {
	_ = n.bus.Publish(n.ctx, nil, bus.Event{Kind: busKindPrefix + topic, ID: id})
}

func (n *busNotifier) Subscribe(topic string, fn func(string)) func() {
	n.mu.Lock()
	n.known[topic] = true
	n.mu.Unlock()
	return n.local.Subscribe(topic, fn)
}

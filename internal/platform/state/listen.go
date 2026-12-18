package state

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const (
	notifyChannel = "mitoshi_state"
	maxNotifyBody = 4000
)

type notification struct {
	Topic  string `json:"t"`
	ID     string `json:"i"`
	Origin string `json:"o"`
}

// PGNotifier fans notifications out through Postgres NOTIFY; ids only, never a secret, and always a hint.
type PGNotifier struct {
	db     *pg.Pool
	log    *slog.Logger
	origin string
	local  Notifier
}

// NewPGNotifier returns a Notifier whose Publish also reaches the other replicas listening through Run.
func NewPGNotifier(db *pg.Pool, log *slog.Logger) *PGNotifier {
	return &PGNotifier{db: db, log: log, origin: randomOrigin(), local: NewLocalNotifier()}
}

// Publish delivers to this replica at once and notifies the others on a best-effort basis.
func (n *PGNotifier) Publish(topic, id string) {
	n.local.Publish(topic, id)
	raw, err := json.Marshal(notification{Topic: topic, ID: id, Origin: n.origin})
	if err != nil || len(raw) > maxNotifyBody {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := n.db.Raw().Exec(ctx, `SELECT pg_notify($1, $2)`, notifyChannel, string(raw)); err != nil {
		n.log.Warn("state notify failed", "topic", topic, "err", err.Error())
	}
}

// Subscribe registers fn for a topic.
func (n *PGNotifier) Subscribe(topic string, fn func(id string)) func() {
	return n.local.Subscribe(topic, fn)
}

// Run listens until ctx ends and reconnects with backoff; after a reconnect it tells every subscriber to drop everything it cached.
func (n *PGNotifier) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		if err := n.listen(ctx); err != nil && ctx.Err() == nil {
			n.log.Warn("state listener lost", "err", err.Error())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (n *PGNotifier) listen(ctx context.Context) error {
	conn, err := n.db.Direct(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{notifyChannel}.Sanitize()); err != nil {
		return err
	}
	for _, topic := range []string{TopicSession, TopicPermissions, TopicSettings} {
		n.local.Publish(topic, AllIDs)
	}
	for {
		msg, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var note notification
		if json.Unmarshal([]byte(msg.Payload), &note) != nil || note.Origin == n.origin {
			continue
		}
		n.local.Publish(note.Topic, note.ID)
	}
}

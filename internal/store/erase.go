package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// ErrErasureUnsupported reports an erasure scope the backend cannot carry out safely.
var ErrErasureUnsupported = errors.New("store: this backend cannot erase that scope")

const erasedActorPrefix = "erased:"

// ErasureReport counts what an erasure removed, or would remove in a dry run, per table.
// BlobKeys lists the objects of a repository that no other repository of its tenant still uses.
type ErasureReport struct {
	Rows     map[string]int `json:"rows"`
	BlobKeys []string       `json:"-"`
}

// Total is the number of rows across tables.
func (r ErasureReport) Total() int {
	n := 0
	for _, v := range r.Rows {
		n += v
	}
	return n
}

// Tables returns the table names of the report in sorted order.
func (r ErasureReport) Tables() []string {
	out := make([]string, 0, len(r.Rows))
	for k := range r.Rows {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (r *ErasureReport) add(table string, n int) {
	if r.Rows == nil {
		r.Rows = map[string]int{}
	}
	r.Rows[table] += n
}

// Eraser removes a repository or a whole tenant from the store; a dry run only counts.
// Both run outside a tenant scope and are safe to repeat after a partial failure.
type Eraser interface {
	EraseRepo(ctx context.Context, repo string, dry bool) (ErasureReport, error)
	EraseTenant(ctx context.Context, tenant string, dry bool) (ErasureReport, error)
}

// ActorEraser pseudonymises the audit trail and the other actor columns of a person while the audit chain stays verifiable.
type ActorEraser interface {
	EraseActors(ctx context.Context, who model.ActorMatch, dry bool) (ErasureReport, error)
}

// PreferencesEraser deletes one user's personal document and reports whether one existed.
type PreferencesEraser interface {
	ErasePreferences(ctx context.Context, user string) (bool, error)
}

// ErasedActor is the label an audit row shows once its actor was erased; ref is the row's actor reference.
func ErasedActor(ref string) string {
	if len(ref) > 16 {
		ref = ref[:16]
	}
	return erasedActorPrefix + ref
}

// ActorRef is the pseudonym of actor under a per-actor random salt; deleting the salt makes the pseudonym unlinkable.
func ActorRef(salt []byte, actor string) string {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte{0})
	h.Write([]byte(actor))
	return hex.EncodeToString(h.Sum(nil))
}

func newSalt() []byte {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return b
}

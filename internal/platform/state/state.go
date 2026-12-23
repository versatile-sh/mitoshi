// Package state is the home of identity and connection state that must be shared by every replica: sessions, pending sign-ins, identity links, revocations, MCP sessions, webhook de-duplication and device flows.
// Each concern is a port with a memory adapter (local mode) and a Postgres adapter; identifiers cross the ports raw and are stored hashed.
package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// ErrLinkConflict reports an identity link that contradicts an existing one.
var ErrLinkConflict = errors.New("state: identity link conflict")

// The two ways to contradict a link; both are an ErrLinkConflict.
var (
	ErrLoginTaken    = fmt.Errorf("%w: the login belongs to another person", ErrLinkConflict)
	ErrSubjectLinked = fmt.Errorf("%w: the person has another login", ErrLinkConflict)
)

// HashID returns the hex SHA-256 of a raw identifier; adapters store and publish only this form.
func HashID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

// Session is one signed-in browser or CLI session; Token is the user's GitHub token, Hint the ID token of the sign-in, and both are sealed at rest.
// Provider and ProviderSID name the session at the identity provider that this one ends with; a copy made for an API token has neither.
type Session struct {
	ID          string
	Login       string
	Sub         string
	Email       string
	Token       string
	Data        []byte
	Exp         time.Time
	Seen        time.Time
	Provider    string
	ProviderSID string
	Opened      time.Time
	Hint        string
}

// Selector picks the sessions of one person: by GitHub login, or by IDP subject or email; both compare lower-cased.
type Selector struct {
	Login   string
	Subject string
}

// ProviderEnd is a sign-out that an identity provider reports: the sessions of Provider under SID, or every one of Subject when SID is empty.
// A session without a SID of its own ends by Subject, and one opened after Before stays.
type ProviderEnd struct {
	Provider string
	SID      string
	Subject  string
	Before   time.Time
}

func (e ProviderEnd) matches(s Session) bool {
	if e.Provider == "" || s.Provider != e.Provider || s.Opened.After(e.Before) {
		return false
	}
	if e.SID != "" && s.ProviderSID == e.SID {
		return true
	}
	return e.Subject != "" && s.Sub == e.Subject && (e.SID == "" || s.ProviderSID == "")
}

// Sessions stores sessions by raw id.
type Sessions interface {
	Put(ctx context.Context, s Session) error
	Get(ctx context.Context, id string, now time.Time) (Session, bool, error)
	Touch(ctx context.Context, id string, seen time.Time) error
	Update(ctx context.Context, s Session) (bool, error)
	Rotate(ctx context.Context, oldID string, next Session, graceUntil time.Time) (bool, error)
	Delete(ctx context.Context, id string) (Session, bool, error)
	DeleteBy(ctx context.Context, sel Selector) ([]Session, error)
	EndAtProvider(ctx context.Context, end ProviderEnd) ([]Session, error)
	List(ctx context.Context, now time.Time) ([]Session, error)
	Sweep(ctx context.Context, now time.Time) (int, error)
}

// LoginState is a pending sign-in: the PKCE verifier, nonce and the session a link flow belongs to; Target is where a pending sign-out goes on to.
type LoginState struct {
	Kind     string
	Verifier string
	Nonce    string
	SID      string
	Provider string
	Target   string
}

// LoginStates stores pending sign-ins until their callback or expiry.
type LoginStates interface {
	Put(ctx context.Context, id string, st LoginState, exp time.Time) error
	Take(ctx context.Context, id string, now time.Time) (LoginState, bool, error)
	Sweep(ctx context.Context, now time.Time) (int, error)
}

// Link is the pair of a person at an identity provider and a GitHub login; a subject alone is unique only at its issuer.
type Link struct {
	Issuer  string
	Subject string
	Login   string
	Since   time.Time
}

// LinkQuery picks links: Issuer and Login are exact, Text is a part of the login or of the subject, and an empty field asks for nothing.
type LinkQuery struct {
	Issuer string
	Login  string
	Text   string
	Limit  int
}

func (q LinkQuery) clean() LinkQuery {
	q.Login, q.Text = strings.ToLower(strings.TrimSpace(q.Login)), strings.ToLower(strings.TrimSpace(q.Text))
	return q
}

// Links pins the one-to-one pairing of a person at an identity provider and a GitHub login.
// Find reads them, the newest first; Release takes one away when it still pairs the two that l names.
type Links interface {
	Bind(ctx context.Context, l Link) error
	Find(ctx context.Context, q LinkQuery) ([]Link, error)
	Release(ctx context.Context, l Link) (bool, error)
	Forget(ctx context.Context, sub, login string, dry bool) (int, error)
}

// Revocations remembers deprovisioned subjects so a live IDP session cannot sign them back in.
type Revocations interface {
	Revoke(ctx context.Context, subject string, until time.Time) error
	Revoked(ctx context.Context, subjects []string, now time.Time) (bool, error)
	Clear(ctx context.Context, subject string) error
	Sweep(ctx context.Context, now time.Time) (int, error)
}

// MCPSession is one MCP HTTP session; the id is raw at the port.
type MCPSession struct {
	ID          string
	Owner       string
	Client      string
	Version     string
	Protocol    string
	ConnectedAt time.Time
	LastCallAt  *time.Time
	LastTool    string
	Calls       int
	Seen        time.Time
}

// MCPSessions stores MCP sessions under one global cap.
type MCPSessions interface {
	Open(ctx context.Context, s MCPSession, limit int, idle time.Duration) (bool, error)
	Touch(ctx context.Context, id, owner string, tools []string, now time.Time, idle time.Duration) (MCPSession, bool, error)
	Close(ctx context.Context, id, owner string) (MCPSession, bool, error)
	CloseOwners(ctx context.Context, who model.ActorMatch, dry bool) (int, error)
}

// Deliveries de-duplicates webhook deliveries across replicas.
type Deliveries interface {
	Claim(ctx context.Context, id string, now time.Time) (fresh bool, err error)
	Prune(ctx context.Context, before time.Time) (int, error)
}

// DeviceFlow is one GitHub device flow; Code is the device code and is sealed at rest.
type DeviceFlow struct {
	Code     string
	Interval time.Duration
	Expires  time.Time
	Next     time.Time
}

// DeviceGate says what a poll may do.
type DeviceGate int

// Outcomes of DeviceFlows.Gate.
const (
	DeviceGone DeviceGate = iota
	DeviceOpen
	DeviceSlow
)

// DeviceFlows stores device flows by raw handle.
type DeviceFlows interface {
	Put(ctx context.Context, handle string, f DeviceFlow, now time.Time) error
	Gate(ctx context.Context, handle string, now time.Time, slowStep time.Duration) (DeviceFlow, DeviceGate, error)
	Settle(ctx context.Context, handle string, interval time.Duration, now time.Time, done bool) error
	Sweep(ctx context.Context, now time.Time) (int, error)
}

// Stores bundles every port and the notifier that keeps replicas' caches coherent.
type Stores struct {
	Sessions    Sessions
	Logins      LoginStates
	Links       Links
	Revocations Revocations
	MCP         MCPSessions
	Deliveries  Deliveries
	Devices     DeviceFlows
	Directory   Directory
	Notify      Notifier
	Shared      bool
}

func lower(s string) string { return strings.ToLower(s) }

// Sweep drops every expired row of every port and de-duplication ids older than 48 hours; it is idempotent, so every replica may run it.
func (s *Stores) Sweep(ctx context.Context, now time.Time) error {
	var errs []error
	for _, fn := range []func() (int, error){
		func() (int, error) { return s.Sessions.Sweep(ctx, now) },
		func() (int, error) { return s.Logins.Sweep(ctx, now) },
		func() (int, error) { return s.Revocations.Sweep(ctx, now) },
		func() (int, error) { return s.Devices.Sweep(ctx, now) },
		func() (int, error) { return s.Deliveries.Prune(ctx, now.Add(-deliveryKeep)) },
	} {
		if _, err := fn(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Run sweeps every minute until ctx ends.
func (s *Stores) Run(ctx context.Context, now func() time.Time, onErr func(error)) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Sweep(ctx, now()); err != nil && onErr != nil {
				onErr(err)
			}
		}
	}
}

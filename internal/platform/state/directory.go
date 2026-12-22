package state

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	// ErrDirExists reports a user name or group display name that another entry already holds.
	ErrDirExists = errors.New("state: directory entry exists")
	// ErrDirStale reports an update made against a version that is no longer current.
	ErrDirStale = errors.New("state: directory version conflict")
	// ErrDirMissing reports an entry that does not exist.
	ErrDirMissing = errors.New("state: directory entry missing")
)

// DirEmail is one email address of a directory user.
type DirEmail struct {
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary,omitempty"`
}

// DirUser is a person provisioned through SCIM; Blocked holds the sign-in subjects blocked while Active is false, so reactivation can lift them; Version is the optimistic-lock counter and starts at 1.
type DirUser struct {
	ID          string
	UserName    string
	ExternalID  string
	DisplayName string
	GivenName   string
	FamilyName  string
	Emails      []DirEmail
	Active      bool
	Blocked     []string
	Version     int
	Created     time.Time
	Modified    time.Time
}

// Keys lists the lower-cased identifiers a sign-in can be matched against: the user name and every email.
func (u DirUser) Keys() []string {
	out := []string{strings.ToLower(u.UserName)}
	for _, e := range u.Emails {
		if k := strings.ToLower(e.Value); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// DirGroup is a SCIM group; Members are user ids.
type DirGroup struct {
	ID          string
	DisplayName string
	ExternalID  string
	Members     []string
	Version     int
	Created     time.Time
	Modified    time.Time
}

// DirFilter selects entries whose Field equals Value, compared case-insensitively; every filter must match.
type DirFilter struct {
	Field string
	Value string
}

// Directory fields a DirFilter may name.
const (
	DirFieldID         = "id"
	DirFieldUserName   = "userName"
	DirFieldExternalID = "externalId"
	DirFieldDisplay    = "displayName"
	DirFieldEmail      = "emails.value"
)

// Directory stores the users and groups provisioned through SCIM. Create sets Version 1; Update needs the Version the caller read and returns ErrDirStale when it moved.
// Mark is the same number on every replica until a write changes the directory.
type Directory interface {
	CreateUser(ctx context.Context, u DirUser) (DirUser, error)
	UpdateUser(ctx context.Context, u DirUser) (DirUser, error)
	GetUser(ctx context.Context, id string) (DirUser, bool, error)
	ListUsers(ctx context.Context, f []DirFilter, offset, limit int) ([]DirUser, int, error)
	DeleteUser(ctx context.Context, id string) (bool, error)
	CreateGroup(ctx context.Context, g DirGroup) (DirGroup, error)
	UpdateGroup(ctx context.Context, g DirGroup) (DirGroup, error)
	GetGroup(ctx context.Context, id string) (DirGroup, bool, error)
	ListGroups(ctx context.Context, f []DirFilter, offset, limit int) ([]DirGroup, int, error)
	DeleteGroup(ctx context.Context, id string) (bool, error)
	GroupNamesOf(ctx context.Context, identities []string) ([]string, error)
	Mark(ctx context.Context) (uint64, error)
}

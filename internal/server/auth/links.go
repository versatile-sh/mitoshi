package auth

import (
	"context"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

// ActionRelease is the audit action of a released link; its target is the GitHub account.
const ActionRelease = "access.release"

// ReleaseDetail is what the audit log keeps of a released link beside its GitHub account.
func ReleaseDetail(l state.Link) string {
	return "issuer=" + l.Issuer + " subject=" + strconv.Quote(l.Subject)
}

// ReleaseLink takes l away in st and ends the sessions of its GitHub account; ok is false when st does not hold l.
// The sessions end after the link, so a sign-in between the two does not keep one.
func ReleaseLink(ctx context.Context, st *state.Stores, l state.Link) (sessions int, ok bool, err error) {
	if ok, err = st.Links.Release(ctx, l); err != nil || !ok {
		return 0, ok, err
	}
	gone, err := st.Sessions.DeleteBy(ctx, state.Selector{Login: l.Login})
	return len(gone), true, err
}

// Links lists the links whose GitHub account or subject holds text, the newest first, and says if there are more than limit.
func (a *Auth) Links(ctx context.Context, text string, limit int) (list []state.Link, more bool, err error) {
	a.Init()
	ctx, cancel := a.stateCtx(ctx)
	defer cancel()
	list, err = a.State.Links.Find(ctx, state.LinkQuery{Text: text, Limit: limit + 1})
	return list[:min(len(list), limit)], len(list) > limit, err
}

// ProviderOf is the name of the configured provider whose people come from issuer, and empty when there is none.
func (a *Auth) ProviderOf(issuer string) string {
	for _, p := range a.Providers {
		if issuer != "" && p.Issuer == issuer {
			return p.DisplayName
		}
	}
	return ""
}

// HasLink reports whether l is still the link of its person and its GitHub account.
func (a *Auth) HasLink(ctx context.Context, l state.Link) (bool, error) {
	a.Init()
	ctx, cancel := a.stateCtx(ctx)
	defer cancel()
	list, err := a.State.Links.Find(ctx, state.LinkQuery{Login: l.Login})
	return len(list) == 1 && list[0].Issuer == l.Issuer && list[0].Subject == l.Subject, err
}

// Release is ReleaseLink on this server, which also ends the API tokens of the account and forgets its permissions.
func (a *Auth) Release(ctx context.Context, l state.Link) (int, bool, error) {
	a.Init()
	ctx, cancel := a.stateCtx(ctx)
	defer cancel()
	n, ok, err := ReleaseLink(ctx, a.State, l)
	if ok {
		a.PurgeUser(l.Login)
		a.loginEnded(l.Login)
	}
	return n, ok, err
}

package github

import (
	"context"
	"errors"
	"time"
)

const (
	loginGap   = 24 * time.Hour
	maxLogin   = 100
	loginAskIn = 5 * time.Second
)

// Login returns the account the token belongs to. It is kept for that token, so a page or a start that takes a held answer does not wait for it.
func (c *Client) Login(ctx context.Context) (string, error) {
	return keep(ctx, c, kept[string]{key: "login|" + tokenID("login\x00"+c.token), every: loginGap, young: true, ask: func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, loginAskIn)
		defer cancel()
		var u struct {
			Login string `json:"login"`
		}
		if err := c.GetJSON(ctx, "/user", &u); err != nil {
			return "", err
		}
		if u.Login == "" || len(u.Login) > maxLogin {
			return "", errors.New("github: the account of the token has no usable name")
		}
		return u.Login, nil
	}})
}

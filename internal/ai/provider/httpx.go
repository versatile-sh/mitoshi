package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Client posts JSON for an adapter and turns failures into normalized errors that never carry the key.
type Client struct {
	Provider string
	HTTP     *http.Client
	Base     string
	Headers  map[string]string
	Scrub    Scrubber
}

// Post sends body to base+path and returns the open response; the caller closes it. A non-200 status becomes an *Error.
func (c *Client) Post(ctx context.Context, path string, body any, extract func(raw string) string) (*http.Response, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Provider: c.Provider, Kind: ErrInvalidRequest, Message: "request could not be encoded"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+path, bytes.NewReader(b))
	if err != nil {
		return nil, &Error{Provider: c.Provider, Kind: ErrInvalidRequest, Message: c.Scrub(err.Error())}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/json")
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	hc := *c.HTTP
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return nil, c.NetworkError(ctx, err)
	}
	if resp.StatusCode != http.StatusOK {
		defer func() { _ = resp.Body.Close() }()
		raw := ReadErrorBody(resp)
		msg := raw
		if extract != nil {
			msg = extract(raw)
		}
		return nil, &Error{
			Provider: c.Provider, Kind: KindForStatus(resp.StatusCode), Status: resp.StatusCode,
			Message: c.Scrub(msg), RetryAfter: ParseRetryAfter(resp.Header),
		}
	}
	return resp, nil
}

// NetworkError normalizes a transport failure; a cancelled context stays the context error.
func (c *Client) NetworkError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return &Error{Provider: c.Provider, Kind: ErrNetwork, Message: c.Scrub(err.Error())}
}

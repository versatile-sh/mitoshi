package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

const graphQLRateLimited = "RATE_LIMITED"

// GraphQLError is one entry of the errors array of a GraphQL reply.
type GraphQLError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Path    []any  `json:"path"`
}

type graphQLRateLimit struct {
	Cost      int       `json:"cost"`
	Remaining int       `json:"remaining"`
	ResetAt   time.Time `json:"resetAt"`
}

func (c *Client) graphQLURL() string {
	if c.base == defaultAPI {
		return defaultAPI + "/graphql"
	}
	if root, ok := strings.CutSuffix(c.base, "/api/v3"); ok {
		return root + "/api/graphql"
	}
	return c.base + "/graphql"
}

// GraphQL runs a read query and decodes data into out, logging the rateLimit block when the query asks for one.
// It returns the partial errors of the reply; a reply with errors and no data, or a rate-limit error, is an error.
func (c *Client) GraphQL(ctx context.Context, query string, vars map[string]any, out any) ([]GraphQLError, error) {
	raw, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return nil, errors.New("github: encoding request failed")
	}
	resp, err := c.do(ctx, http.MethodPost, c.graphQLURL(), raw, "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, c.failure(resp)
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []GraphQLError  `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&env); err != nil {
		return nil, errors.New("github: decoding response failed")
	}
	for i, e := range env.Errors {
		env.Errors[i].Message = string(withoutToken(resp, []byte(e.Message)))
		if e.Type == graphQLRateLimited {
			reset := c.now().Add(secondaryDelay)
			c.pause(requestTokenID(resp), reset)
			return nil, &RateLimitError{Reset: reset}
		}
	}
	hasData := len(env.Data) > 0 && string(env.Data) != "null"
	if !hasData {
		msg := "graphql reply without data"
		if len(env.Errors) > 0 {
			msg = env.Errors[0].Message
		}
		return nil, &APIError{Status: resp.StatusCode, Message: msg}
	}
	var meta struct {
		RateLimit *graphQLRateLimit `json:"rateLimit"`
	}
	if json.Unmarshal(env.Data, &meta) == nil && meta.RateLimit != nil {
		slog.Debug("github graphql", "cost", meta.RateLimit.Cost, "remaining", meta.RateLimit.Remaining, "reset_at", meta.RateLimit.ResetAt)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return nil, errors.New("github: decoding response failed")
	}
	if strings.Contains(query, "pullRequest") {
		c.noteRight(rightPulls, !slices.ContainsFunc(env.Errors, func(e GraphQLError) bool { return strings.HasPrefix(e.Message, notAccessible) }))
	}
	return env.Errors, nil
}

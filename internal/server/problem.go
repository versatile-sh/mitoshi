package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	requestIDHeader = "X-Request-Id"
	problemType     = "application/problem+json"
)

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

func newRequestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if !requestIDPattern.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r)
	})
}

func writeProblemCode(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	p := model.NewProblem(status, code, detail, r.URL.Path, w.Header().Get(requestIDHeader))
	if v := w.Header().Get("Retry-After"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			p.RetryAfterS = n
		}
	}
	h := w.Header()
	h.Set("Content-Type", problemType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	writeProblemCode(w, r, status, "", detail)
}

type rateLimitError interface {
	error
	RateLimitReset() time.Time
}

func (s *Server) upstreamProblem(w http.ResponseWriter, r *http.Request, err error, detail string) {
	var rl rateLimitError
	if errors.As(err, &rl) {
		wait := int(math.Ceil(rl.RateLimitReset().Sub(s.now()).Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(wait, 1)))
		writeProblem(w, r, http.StatusTooManyRequests, "upstream rate limit reached")
		return
	}
	var api *github.APIError
	if errors.As(err, &api) && api.Status == http.StatusNotFound {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	writeProblem(w, r, http.StatusBadGateway, detail)
}

type methodProblemWriter struct {
	http.ResponseWriter
	r       *http.Request
	swallow bool
}

func (m *methodProblemWriter) WriteHeader(code int) {
	if code == http.StatusMethodNotAllowed && strings.HasPrefix(m.Header().Get("Content-Type"), "text/plain") {
		m.swallow = true
		writeProblemCode(m.ResponseWriter, m.r, code, model.CodeBadRequest, "method not allowed")
		return
	}
	m.ResponseWriter.WriteHeader(code)
}

func (m *methodProblemWriter) Write(p []byte) (int, error) {
	if m.swallow {
		return len(p), nil
	}
	return m.ResponseWriter.Write(p)
}

func (m *methodProblemWriter) Unwrap() http.ResponseWriter { return m.ResponseWriter }

func methodProblems(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&methodProblemWriter{ResponseWriter: w, r: r}, r)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, limit int64, strict bool, v any, invalid string) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if strict {
		dec.DisallowUnknownFields()
	}
	err := dec.Decode(v)
	if err == nil && strict && dec.More() {
		err = errors.New("trailing data")
	}
	if err == nil {
		return true
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeProblem(w, r, http.StatusRequestEntityTooLarge, "body too large")
		return false
	}
	writeProblem(w, r, http.StatusBadRequest, invalid)
	return false
}

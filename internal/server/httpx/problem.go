package httpx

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

// RequestIDHeader is the header that carries the request ID.
const RequestIDHeader = "X-Request-Id"

// ProblemType is the media type of problem responses (RFC 7807).
const ProblemType = "application/problem+json"

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

func newRequestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// WithRequestID keeps a well-formed incoming request ID or generates one, and echoes it in the response header.
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !requestIDPattern.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r)
	})
}

// WriteProblemCode writes a problem response with a machine code, taking Retry-After from the response header when set.
// A failure of the server after the time of the request is over says so, with status 504, and for a read also when to ask again.
func WriteProblemCode(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	limit, late := lateFailure(r, status)
	if late {
		status, code, detail = http.StatusGatewayTimeout, "", overdueDetail(r, limit)
		w.Header().Del("Retry-After")
		if reads(r) {
			w.Header().Set("Retry-After", strconv.Itoa(againInS))
		}
	}
	p := model.NewProblem(status, code, detail, r.URL.Path, w.Header().Get(RequestIDHeader))
	if late {
		p.Title = "This took too long"
	}
	if v := w.Header().Get("Retry-After"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			p.RetryAfterS = n
		}
	}
	h := w.Header()
	h.Set("Content-Type", ProblemType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// WriteProblem writes a problem response with no machine code.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	WriteProblemCode(w, r, status, "", detail)
}

// RateLimitError is an error that reports when the upstream rate limit resets.
type RateLimitError interface {
	error
	RateLimitReset() time.Time
}

// UpstreamProblem maps an upstream error to 429 with Retry-After, 404 for a missing resource, or 502 with detail.
func UpstreamProblem(now func() time.Time, w http.ResponseWriter, r *http.Request, err error, detail string) {
	var rl RateLimitError
	if errors.As(err, &rl) {
		wait := int(math.Ceil(rl.RateLimitReset().Sub(now()).Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(wait, 1)))
		h := w.Header()
		h.Set("Content-Type", ProblemType)
		w.WriteHeader(http.StatusTooManyRequests)
		p := model.NewProblem(http.StatusTooManyRequests, "", "GitHub rate limit reached", r.URL.Path, h.Get(RequestIDHeader))
		p.RetryAfterS = max(wait, 1)
		p.PausedUntil = rl.RateLimitReset().UTC().Format(time.RFC3339)
		_ = json.NewEncoder(w).Encode(p)
		return
	}
	var api *github.APIError
	if errors.As(err, &api) && api.Status == http.StatusNotFound {
		WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	WriteProblem(w, r, http.StatusBadGateway, detail)
}

type methodProblemWriter struct {
	http.ResponseWriter
	r       *http.Request
	swallow bool
}

func (m *methodProblemWriter) WriteHeader(code int) {
	if code == http.StatusMethodNotAllowed && strings.HasPrefix(m.Header().Get("Content-Type"), "text/plain") {
		m.swallow = true
		WriteProblemCode(m.ResponseWriter, m.r, code, model.CodeBadRequest, "method not allowed")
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

// MethodProblems turns plain-text 405 responses from next into problem responses.
func MethodProblems(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&methodProblemWriter{ResponseWriter: w, r: r}, r)
	})
}

// DecodeJSON decodes at most limit bytes into v, rejecting unknown fields and trailing data when strict, and writes the problem response and returns false on failure.
func DecodeJSON(w http.ResponseWriter, r *http.Request, limit int64, strict bool, v any, invalid string) bool {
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
		WriteProblem(w, r, http.StatusRequestEntityTooLarge, "body too large")
		return false
	}
	WriteProblem(w, r, http.StatusBadRequest, invalid)
	return false
}

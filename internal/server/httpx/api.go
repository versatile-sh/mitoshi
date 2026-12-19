package httpx

import (
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// FailFunc writes a failure response with the given status code and message.
type FailFunc func(w http.ResponseWriter, r *http.Request, code int, msg string)

// PlainFail writes msg as a problem response with the given status code.
func PlainFail(w http.ResponseWriter, r *http.Request, code int, msg string) {
	WriteProblem(w, r, code, msg)
}

// ProblemFail writes a problem response whose code and title derive from the HTTP status.
func ProblemFail(w http.ResponseWriter, r *http.Request, code int, msg string) {
	DiagProblem(w, r, code, model.ProblemCodeFor(code), http.StatusText(code), msg, 0)
}

// IntParam reads an integer query parameter clamped to [lo, hi], returning def when absent and false when it is not an integer.
func IntParam(r *http.Request, name string, def, lo, hi int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return min(max(v, lo), hi), true
}

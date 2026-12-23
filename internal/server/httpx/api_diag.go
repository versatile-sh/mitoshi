package httpx

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func requestID(w http.ResponseWriter, r *http.Request) string {
	if id := w.Header().Get("X-Request-Id"); id != "" {
		return id
	}
	id := r.Header.Get("X-Request-Id")
	if id == "" || len(id) > 64 || strings.ContainsAny(id, "\r\n ") {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id = hex.EncodeToString(b)
	}
	w.Header().Set("X-Request-Id", id)
	return id
}

// DiagProblem writes a problem response with a custom title and a Retry-After header when retryAfter is positive.
func DiagProblem(w http.ResponseWriter, r *http.Request, status int, code, title, detail string, retryAfter int) {
	if _, late := lateFailure(r, status); late {
		WriteProblem(w, r, status, detail)
		return
	}
	p := model.NewProblem(status, code, detail, r.URL.Path, requestID(w, r))
	p.Title = title
	if retryAfter > 0 {
		p.RetryAfterS = retryAfter
		p.PausedUntil = time.Now().Add(time.Duration(retryAfter) * time.Second).UTC().Format(time.RFC3339)
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	w.Header().Set("Content-Type", ProblemType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

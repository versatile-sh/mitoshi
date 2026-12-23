package answers

import (
	"maps"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	msgNotHeld = "not everything this answer needs is held"
	noStore    = "no-store"
)

// Whole gives a page that reads ahead all of an answer or the problem not_held, never a part of one: as soon as something is missing nothing more is read for it.
// No browser keeps such an answer: the click after it has to ask whether what is held is current.
func Whole(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(Header) != Ahead || r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		outer := r.Context()
		ctx, end := ahead.Bind(outer)
		*r = *r.WithContext(ctx)
		defer func() {
			end()
			*r = *r.WithContext(outer)
		}()
		whole := &wholeWriter{ResponseWriter: w, r: r, before: w.Header().Clone()}
		next.ServeHTTP(whole, r)
		whole.finish()
	})
}

type wholeWriter struct {
	http.ResponseWriter
	r       *http.Request
	before  http.Header
	began   bool
	refused bool
}

func (w *wholeWriter) missed() bool { return ahead.Missed(w.r.Context()) }

func (w *wholeWriter) refuse() {
	w.began, w.refused = true, true
	h := w.Header()
	clear(h)
	maps.Copy(h, w.before)
	h.Set("Cache-Control", noStore)
	httpx.WriteProblemCode(w.ResponseWriter, w.r, http.StatusPreconditionFailed, model.CodeNotHeld, msgNotHeld)
}

// WriteHeader sends the header of a whole answer, or the refusal in its place.
func (w *wholeWriter) WriteHeader(code int) {
	switch {
	case w.refused:
	case w.began || code < http.StatusOK:
		w.ResponseWriter.WriteHeader(code)
	case w.missed():
		w.refuse()
	default:
		w.began = true
		w.Header().Set("Cache-Control", noStore)
		w.ResponseWriter.WriteHeader(code)
	}
}

// Write implements io.Writer.
func (w *wholeWriter) Write(p []byte) (int, error) {
	if !w.began {
		w.WriteHeader(http.StatusOK)
	}
	if w.refused {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

// FlushError sends what was written so far.
func (w *wholeWriter) FlushError() error {
	if !w.began {
		w.WriteHeader(http.StatusOK)
	}
	if w.refused {
		return nil
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap gives the writer below to http.ResponseController.
func (w *wholeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *wholeWriter) finish() {
	switch {
	case w.refused || !w.missed():
	case !w.began:
		w.refuse()
	default:
		panic(http.ErrAbortHandler)
	}
}

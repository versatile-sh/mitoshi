package httpx

import (
	"encoding/json"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// ValidationProblem is the 422 body: a problem with one error per rejected field.
type ValidationProblem struct {
	model.Problem
	Errors []FieldError `json:"errors"`
}

// WriteValidation writes a 422 problem listing every rejected field.
func WriteValidation(w http.ResponseWriter, r *http.Request, detail string, errs []FieldError) {
	pr := model.NewProblem(http.StatusUnprocessableEntity, model.CodeBadRequest, detail, r.URL.Path, w.Header().Get(RequestIDHeader))
	w.Header().Set("Content-Type", ProblemType)
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(ValidationProblem{Problem: pr, Errors: errs})
}

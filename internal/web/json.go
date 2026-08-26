package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"muralwitness/internal/application"
	"muralwitness/internal/domain"
	"muralwitness/internal/persistence"
)

const maxBody = 1 << 20

type problem struct {
	Error            string `json:"error"`
	Message          string `json:"message"`
	Field            string `json:"field,omitempty"`
	ExpectedRevision int64  `json:"expected_revision,omitempty"`
	ActualRevision   int64  `json:"actual_revision,omitempty"`
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return errors.New("请求正文只能包含一个 JSON 对象")
	}
	return nil
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeProblem(w http.ResponseWriter, status int, code, msg string, p *problem) {
	if p == nil {
		p = &problem{}
	}
	p.Error = code
	p.Message = msg
	writeJSON(w, status, p)
}
func handleError(w http.ResponseWriter, err error) {
	var v *domain.Violation
	if errors.As(err, &v) {
		status := http.StatusUnprocessableEntity
		if v.Code == "invalid_gate" || v.Code == "case_archived" {
			status = http.StatusConflict
		}
		writeProblem(w, status, v.Code, v.Message, &problem{Field: v.Field})
		return
	}
	var req *application.RequestError
	if errors.As(err, &req) {
		writeProblem(w, http.StatusBadRequest, "invalid_request", req.Message, &problem{Field: req.Field})
		return
	}
	var rev *application.RevisionConflict
	if errors.As(err, &rev) {
		writeProblem(w, http.StatusConflict, "revision_conflict", rev.Error(), &problem{ExpectedRevision: rev.Expected, ActualRevision: rev.Actual})
		return
	}
	var idem *persistence.IdempotencyConflict
	if errors.As(err, &idem) {
		writeProblem(w, http.StatusConflict, "idempotency_conflict", idem.Error(), nil)
		return
	}
	var busy *application.BusyError
	if errors.As(err, &busy) {
		writeProblem(w, http.StatusServiceUnavailable, "busy", busy.Error(), nil)
		return
	}
	if application.IsNotFound(err) {
		writeProblem(w, http.StatusNotFound, "not_found", err.Error(), nil)
		return
	}
	writeProblem(w, http.StatusInternalServerError, "internal_error", err.Error(), nil)
}
func writeCommand(w http.ResponseWriter, res application.CommandResult) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if res.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(res.Body)
}

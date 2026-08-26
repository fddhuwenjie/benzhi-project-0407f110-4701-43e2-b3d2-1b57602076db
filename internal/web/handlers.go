package web

import (
	"net/http"

	"muralwitness/internal/application"
)

func (s *Server) HandleListCases(w http.ResponseWriter, r *http.Request) {
	v, err := s.app.List()
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cases": v})
}
func (s *Server) HandleGetCase(w http.ResponseWriter, r *http.Request) {
	v, err := s.app.Get(r.PathValue("caseID"))
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
func (s *Server) HandleCaseIntegrity(w http.ResponseWriter, r *http.Request) {
	v, err := s.app.Integrity(r.PathValue("caseID"))
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
func (s *Server) HandleReviewDossier(w http.ResponseWriter, r *http.Request) {
	v, err := s.app.Review(r.PathValue("caseID"))
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
func (s *Server) HandleCreateCase(w http.ResponseWriter, r *http.Request) {
	var cmd application.CreateCommand
	if err := decode(w, r, &cmd); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	res, err := s.app.Create(cmd)
	if err != nil {
		handleError(w, err)
		return
	}
	writeCommand(w, res)
}
func (s *Server) HandleCaseAction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("caseID")
	action := r.PathValue("action")
	var res application.CommandResult
	var err error
	switch action {
	case "freeze-baseline":
		var cmd application.SimpleCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.FreezeBaseline(id, cmd)
	case "assess-risks":
		var cmd application.RiskCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.AssessRisks(id, cmd)
	case "freeze-plan":
		var cmd application.PlanCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.FreezePlan(id, cmd)
	case "start-treatment":
		var cmd application.SimpleCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.StartTreatmentContext(r.Context(), id, cmd)
	case "record-batch":
		var cmd application.BatchCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.RecordBatch(id, cmd)
	case "record-correction":
		var cmd application.CorrectionCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.Correct(id, cmd)
	case "retest":
		var cmd application.RetestCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.Retest(id, cmd)
	case "record-observation":
		var cmd application.ObservationCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.Observe(id, cmd)
	case "acceptance":
		var cmd application.AcceptanceCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.Accept(id, cmd)
	case "seal":
		var cmd application.SealCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		res, err = s.app.Seal(id, cmd)
	case "verify-archive":
		var cmd application.SimpleCommand
		if decodeErr := decode(w, r, &cmd); decodeErr != nil {
			writeProblem(w, 400, "invalid_json", decodeErr.Error(), nil)
			return
		}
		_ = cmd
		v, verifyErr := s.app.VerifyArchive(id)
		if verifyErr != nil {
			handleError(w, verifyErr)
			return
		}
		writeJSON(w, 200, v)
		return
	default:
		writeProblem(w, http.StatusNotFound, "unknown_action", "未知案件操作", nil)
		return
	}
	if err != nil {
		handleError(w, err)
		return
	}
	writeCommand(w, res)
}
func (s *Server) HandleDownloadArchive(w http.ResponseWriter, r *http.Request) {
	body, digest, err := s.app.DownloadArchive(r.PathValue("caseID"))
	if err != nil {
		handleError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=\"treatment-archive-"+r.PathValue("caseID")+".json\"")
	w.Header().Set("Digest", "sha-256="+digest)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

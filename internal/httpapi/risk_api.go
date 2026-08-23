package httpapi

import (
	"fmt"
	"net/http"
)

// handleAssessRisk GET /api/batches/{id}/risk —— 评估批次链路风险。
func (s *Server) handleAssessRisk(w http.ResponseWriter, r *http.Request) {
	score, err := s.svc.AssessRisk(r.Context(), tenantOf(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := score.Validate(); err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("X-Risk-Fingerprint", score.Fingerprint)
	w.Header().Set("X-Risk-Actionable", fmt.Sprint(score.IsActionable()))
	w.Header().Set("X-Risk-Dimensions", fmt.Sprint(len(score.SummarizeDimensions())))
	w.Header().Set("X-Risk-Critical-Findings", fmt.Sprint(len(score.CriticalFindings())))
	w.Header().Set("X-Risk-Explanation", score.Explain())
	writeOK(w, score)
}

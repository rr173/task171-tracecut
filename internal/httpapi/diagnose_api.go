package httpapi

import (
	"net/http"

	"task171-tracecut/internal/model"
)

// handleListDiagnostics GET /api/batches/{id}/diagnostics —— 批次诊断列表。
func (s *Server) handleListDiagnostics(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	diags, err := s.svc.ListDiagnostics(r.Context(), tenantOf(r), r.PathValue("id"),
		status, queryInt(r, "limit", 100), queryInt(r, "offset", 0))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, diags)
}

// handleGetDiagnostic GET /api/diagnostics/{id} —— 诊断详情（含证据）。
func (s *Server) handleGetDiagnostic(w http.ResponseWriter, r *http.Request) {
	d, err := s.svc.GetDiagnostic(r.Context(), tenantOf(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, d)
}

// confirmReq 是诊断确认请求体。
type confirmReq struct {
	By string `json:"by"`
}

// handleConfirmDiagnostic POST /api/diagnostics/{id}/confirm —— 确认诊断。
func (s *Server) handleConfirmDiagnostic(w http.ResponseWriter, r *http.Request) {
	var in confirmReq
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	if in.By == "" {
		in.By = "operator"
	}
	d, err := s.svc.ConfirmDiagnostic(r.Context(), tenantOf(r), r.PathValue("id"), in.By)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, d)
}

// handleRejectDiagnostic POST /api/diagnostics/{id}/reject —— 驳回诊断。
func (s *Server) handleRejectDiagnostic(w http.ResponseWriter, r *http.Request) {
	var in confirmReq
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	if in.By == "" {
		in.By = "operator"
	}
	d, err := s.svc.RejectDiagnostic(r.Context(), tenantOf(r), r.PathValue("id"), in.By)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, d)
}

// rulifyReq 是诊断规则化请求体。
type rulifyReq struct {
	RuleName string `json:"rule_name"`
	Reason   string `json:"reason"`
}

// handleRulifyDiagnostic POST /api/diagnostics/{id}/rulify —— 规则化诊断。
func (s *Server) handleRulifyDiagnostic(w http.ResponseWriter, r *http.Request) {
	var in rulifyReq
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	if in.RuleName == "" {
		in.RuleName = "auto-rule"
	}
	if in.Reason == "" {
		in.Reason = "confirmed by operator"
	}
	rule, d, err := s.svc.RulifyDiagnostic(r.Context(), tenantOf(r), r.PathValue("id"), in.RuleName, in.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"rule": rule, "diagnostic": d})
}

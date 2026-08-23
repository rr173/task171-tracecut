package httpapi

import (
	"net/http"

	"task171-tracecut/internal/model"
)

// spanInputReq 是批量 span 摄取的请求体。
type spanInputReq struct {
	Spans []*model.SpanInput `json:"spans"`
}

// handleCreatePolicy POST /api/policies —— 登记采样策略。
func (s *Server) handleCreatePolicy(w http.ResponseWriter, r *http.Request) {
	var in model.SamplingPolicy
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	p, err := s.svc.Policy.Create(r.Context(), tenantOf(r), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, p)
}

// handleListPolicies GET /api/policies —— 列出策略。
func (s *Server) handleListPolicies(w http.ResponseWriter, r *http.Request) {
	ps, err := s.svc.Policy.List(r.Context(), tenantOf(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, ps)
}

// handleGetPolicy GET /api/policies/{id} —— 策略详情。
func (s *Server) handleGetPolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.svc.Policy.Get(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if p.TenantID != tenantOf(r) {
		writeErr(w, model.Wrap(model.ErrCrossTenant, id, "policy does not belong to tenant"))
		return
	}
	writeOK(w, p)
}

// handleUpdatePolicy PUT /api/policies/{id} —— 更新策略。
func (s *Server) handleUpdatePolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in model.SamplingPolicy
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	p, err := s.svc.Policy.Update(r.Context(), id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, p)
}

// handleDeactivatePolicy POST /api/policies/{id}/deactivate —— 停用策略。
func (s *Server) handleDeactivatePolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.svc.Policy.Get(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if p.TenantID != tenantOf(r) {
		writeErr(w, model.Wrap(model.ErrCrossTenant, id, "policy does not belong to tenant"))
		return
	}
	if err := s.svc.Store.DeactivatePolicy(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"id": id, "status": "deactivated"})
}

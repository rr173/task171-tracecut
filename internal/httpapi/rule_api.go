package httpapi

import (
	"net/http"

	"task171-tracecut/internal/model"
)

// handleCreateRule POST /api/rules —— 手工登记规则例外。
func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var in model.RuleException
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	rule, err := s.svc.CreateRule(r.Context(), tenantOf(r), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, rule)
}

// handleListRules GET /api/rules —— 规则列表（可按 kind 过滤）。
func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.svc.ListRules(r.Context(), tenantOf(r), r.URL.Query().Get("kind"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, rules)
}

// handleGetRule GET /api/rules/{id} —— 规则详情。
func (s *Server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	rule, err := s.svc.GetRule(r.Context(), tenantOf(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, rule)
}

// handleDeleteRule DELETE /api/rules/{id} —— 删除规则。
func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeleteRule(r.Context(), tenantOf(r), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeNoContent(w)
}

// toggleReq 是规则启停请求体。
type toggleReq struct {
	Active bool `json:"active"`
}

// handleToggleRule POST /api/rules/{id}/toggle —— 启用/停用规则。
func (s *Server) handleToggleRule(w http.ResponseWriter, r *http.Request) {
	var in toggleReq
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	rule, err := s.svc.ToggleRule(r.Context(), tenantOf(r), r.PathValue("id"), in.Active)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, rule)
}

// handleMatchRule POST /api/rules/match —— 测试断点特征对规则库的匹配。
func (s *Server) handleMatchRule(w http.ResponseWriter, r *http.Request) {
	var in model.Breakpoint
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	res, err := s.svc.MatchRule(r.Context(), tenantOf(r), &in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

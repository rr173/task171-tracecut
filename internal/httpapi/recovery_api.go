package httpapi

import (
	"net/http"

	"task171-tracecut/internal/model"
)

// resumeReq 是恢复请求体。
type resumeReq struct {
	BatchID string `json:"batch_id,omitempty"`
}

// handleRecoveryStatus GET /api/recovery/status —— 恢复状态扫描。
func (s *Server) handleRecoveryStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.svc.RecoveryStatus(r.Context(), tenantOf(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, st)
}

// handleRecoveryResume POST /api/recovery/resume —— 恢复未完成批次。
func (s *Server) handleRecoveryResume(w http.ResponseWriter, r *http.Request) {
	var in resumeReq
	_ = decodeJSON(r, &in) // 空请求体也允许（恢复全部）
	res, err := s.svc.ResumeRecovery(r.Context(), tenantOf(r), in.BatchID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

// handleStats GET /api/stats —— 全局统计。
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	g, err := s.svc.GlobalStats(r.Context(), tenantOf(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, g)
}

// handleHealth GET /api/health —— 健康检查。
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	// 轻量连通性验证：统计一个计数即可确认 DB 可用。
	count, err := s.svc.Store.CountBatch(r.Context(), "health-check-sentinel")
	_ = count
	if err != nil {
		writeErr(w, model.Wrap(model.ErrNotFound, "health", "store unavailable"))
		return
	}
	writeOK(w, map[string]string{"status": "ok", "service": "task171-tracecut"})
}

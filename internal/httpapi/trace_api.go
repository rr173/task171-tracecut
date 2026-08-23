package httpapi

import (
	"net/http"
	"strings"

	"task171-tracecut/internal/model"
)

// handleGetTraceView GET /api/traces/{traceID} —— 全局按 traceID 查询链路。
// 需要在租户内定位 trace 所属批次（遍历批次）。
func (s *Server) handleGetTraceView(w http.ResponseWriter, r *http.Request) {
	traceID := r.PathValue("traceID")
	tenant := tenantOf(r)
	batches, err := s.svc.ListBatches(r.Context(), tenant, 500, 0)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, b := range batches {
		traces, err := s.svc.ListTraces(r.Context(), tenant, b.ID)
		if err != nil {
			continue
		}
		for _, t := range traces {
			if t == traceID {
				view, err := s.svc.ChainOfTrace(r.Context(), tenant, b.ID, traceID)
				if err != nil {
					writeErr(w, err)
					return
				}
				writeOK(w, view)
				return
			}
		}
	}
	writeErr(w, model.ErrNotFound)
}

// handleGetTraceViewInBatch GET /api/batches/{id}/traces/{traceID} ——
// 批次内按 trace 查询完整链路视图。
func (s *Server) handleGetTraceViewInBatch(w http.ResponseWriter, r *http.Request) {
	traceID := strings.TrimPrefix(r.PathValue("traceID"), "trace_")
	view, err := s.svc.ChainOfTrace(r.Context(), tenantOf(r), r.PathValue("id"), traceID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, view)
}

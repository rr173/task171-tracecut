package httpapi

import (
	"net/http"

	"task171-tracecut/internal/model"
)

// createBatchReq 是创建批次请求体。
type createBatchReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// handleCreateBatch POST /api/batches —— 创建追踪批次。
func (s *Server) handleCreateBatch(w http.ResponseWriter, r *http.Request) {
	var in createBatchReq
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	b, err := s.svc.CreateBatch(r.Context(), tenantOf(r), in.Name, in.Description)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, b)
}

// handleListBatches GET /api/batches —— 列出批次。
func (s *Server) handleListBatches(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 100)
	offset := queryInt(r, "offset", 0)
	bs, err := s.svc.ListBatches(r.Context(), tenantOf(r), limit, offset)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, bs)
}

// handleGetBatch GET /api/batches/{id} —— 批次详情。
func (s *Server) handleGetBatch(w http.ResponseWriter, r *http.Request) {
	b, err := s.svc.GetBatch(r.Context(), tenantOf(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, b)
}

// handleIngestSpans POST /api/batches/{id}/spans —— 流式写入 span。
func (s *Server) handleIngestSpans(w http.ResponseWriter, r *http.Request) {
	var in spanInputReq
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	res, err := s.svc.IngestSpans(r.Context(), tenantOf(r), r.PathValue("id"), in.Spans)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

// handleRegisterMessageLink POST /api/batches/{id}/messages —— 登记消息传播关联。
func (s *Server) handleRegisterMessageLink(w http.ResponseWriter, r *http.Request) {
	var in model.MessageLink
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, model.Wrap(model.ErrInvalidInput, "", err.Error()))
		return
	}
	if err := s.svc.RegisterMessageLink(r.Context(), tenantOf(r), r.PathValue("id"), &in); err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, in)
}

// handleRebuildBatch POST /api/batches/{id}/rebuild —— 触发因果链重建与分类。
func (s *Server) handleRebuildBatch(w http.ResponseWriter, r *http.Request) {
	summary, err := s.svc.RebuildAndClassify(r.Context(), tenantOf(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, summary)
}

// handleSealBatch POST /api/batches/{id}/seal —— 封存批次。
func (s *Server) handleSealBatch(w http.ResponseWriter, r *http.Request) {
	snap, err := s.svc.SealBatch(r.Context(), tenantOf(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, snap)
}

// handleListTraces GET /api/batches/{id}/traces —— 批次内 trace 列表。
func (s *Server) handleListTraces(w http.ResponseWriter, r *http.Request) {
	traces, err := s.svc.ListTraces(r.Context(), tenantOf(r), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, traces)
}

// handleListBreakpoints GET /api/batches/{id}/breakpoints —— 批次断点列表。
func (s *Server) handleListBreakpoints(w http.ResponseWriter, r *http.Request) {
	bps, err := s.svc.ListBreakpoints(r.Context(), r.PathValue("id"), queryInt(r, "limit", 200))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, bps)
}

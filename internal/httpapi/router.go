package httpapi

import (
	"log"
	"net/http"
	"time"

	"task171-tracecut/internal/service"
)

// Server 是 HTTP 服务的外观：持有业务服务与路由。
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// NewServer 构造 HTTP 服务并注册全部路由。
func NewServer(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回带中间件的根处理器。
func (s *Server) Handler() http.Handler {
	return s.recoverMW(s.logMW(s.mux))
}

// routes 注册全部 /api 路由。
func (s *Server) routes() {
	// 策略。
	s.mux.HandleFunc("POST /api/policies", s.handleCreatePolicy)
	s.mux.HandleFunc("GET /api/policies", s.handleListPolicies)
	s.mux.HandleFunc("GET /api/policies/{id}", s.handleGetPolicy)
	s.mux.HandleFunc("PUT /api/policies/{id}", s.handleUpdatePolicy)
	s.mux.HandleFunc("POST /api/policies/{id}/deactivate", s.handleDeactivatePolicy)

	// 批次。
	s.mux.HandleFunc("POST /api/batches", s.handleCreateBatch)
	s.mux.HandleFunc("GET /api/batches", s.handleListBatches)
	s.mux.HandleFunc("GET /api/batches/{id}", s.handleGetBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/spans", s.handleIngestSpans)
	s.mux.HandleFunc("POST /api/batches/{id}/messages", s.handleRegisterMessageLink)
	s.mux.HandleFunc("POST /api/batches/{id}/rebuild", s.handleRebuildBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/seal", s.handleSealBatch)
	s.mux.HandleFunc("GET /api/batches/{id}/traces", s.handleListTraces)
	s.mux.HandleFunc("GET /api/batches/{id}/breakpoints", s.handleListBreakpoints)
	s.mux.HandleFunc("GET /api/batches/{id}/diagnostics", s.handleListDiagnostics)
	s.mux.HandleFunc("GET /api/batches/{id}/risk", s.handleAssessRisk)

	// 链路。
	s.mux.HandleFunc("GET /api/traces/{traceID}", s.handleGetTraceView)
	s.mux.HandleFunc("GET /api/batches/{id}/traces/{traceID}", s.handleGetTraceViewInBatch)

	// 诊断。
	s.mux.HandleFunc("GET /api/diagnostics/{id}", s.handleGetDiagnostic)
	s.mux.HandleFunc("POST /api/diagnostics/{id}/confirm", s.handleConfirmDiagnostic)
	s.mux.HandleFunc("POST /api/diagnostics/{id}/reject", s.handleRejectDiagnostic)
	s.mux.HandleFunc("POST /api/diagnostics/{id}/rulify", s.handleRulifyDiagnostic)

	// 规则。
	s.mux.HandleFunc("POST /api/rules", s.handleCreateRule)
	s.mux.HandleFunc("GET /api/rules", s.handleListRules)
	s.mux.HandleFunc("GET /api/rules/{id}", s.handleGetRule)
	s.mux.HandleFunc("DELETE /api/rules/{id}", s.handleDeleteRule)
	s.mux.HandleFunc("POST /api/rules/{id}/toggle", s.handleToggleRule)
	s.mux.HandleFunc("POST /api/rules/match", s.handleMatchRule)

	// 恢复与统计。
	s.mux.HandleFunc("GET /api/recovery/status", s.handleRecoveryStatus)
	s.mux.HandleFunc("POST /api/recovery/resume", s.handleRecoveryResume)
	s.mux.HandleFunc("GET /api/stats", s.handleStats)
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
}

// logMW 输出请求日志。
func (s *Server) logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

// recoverMW 捕获 panic 并返回 500。
func (s *Server) recoverMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic recovered: %v", rec)
				writeErr(w, errPanic(rec))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type panicError struct{ v any }

func (p panicError) Error() string { return "internal server panic" }

func errPanic(v any) error { return panicError{v: v} }

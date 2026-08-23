// Package httpapi 提供 HTTP 服务层：路由注册、请求解析、
// 响应序列化与错误映射。所有业务路由统一以 /api 为前缀。
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"task171-tracecut/internal/model"
)

// APIError 是统一的错误响应体。
type APIError struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
	Code    int    `json:"code"`
}

// writeJSON 序列化响应并写入状态码。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode response: %v", err)
	}
}

// writeOK 写入 200 响应。
func writeOK(w http.ResponseWriter, v any) { writeJSON(w, http.StatusOK, v) }

// writeCreated 写入 201 响应。
func writeCreated(w http.ResponseWriter, v any) { writeJSON(w, http.StatusCreated, v) }

// writeNoContent 写入 204 响应。
func writeNoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// writeErr 依据领域错误映射 HTTP 状态码。
func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, model.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, model.ErrCrossTenant):
		status = http.StatusForbidden
	case errors.Is(err, model.ErrSealedAppend):
		status = http.StatusConflict
	case errors.Is(err, model.ErrBadState):
		status = http.StatusConflict
	case errors.Is(err, model.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, model.ErrInvalidInput):
		status = http.StatusBadRequest
	case errors.Is(err, model.ErrTimeInversion):
		status = http.StatusBadRequest
	case errors.Is(err, model.ErrMutualParent):
		status = http.StatusBadRequest
	case errors.Is(err, model.ErrAlreadyExists):
		status = http.StatusConflict
	default:
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, APIError{
		Error:   http.StatusText(status),
		Message: err.Error(),
		Code:    status,
	})
}

// decodeJSON 解析请求体为 JSON，校验必填字段。
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// tenantOf 从请求头 X-Tenant-ID 读取租户标识（缺失时用默认租户）。
func tenantOf(r *http.Request) string {
	if t := r.Header.Get("X-Tenant-ID"); t != "" {
		return t
	}
	return "default-tenant"
}

// queryInt 读取查询参数中的整数。
func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	var n int
	if _, err := json.Number(v).Int64(); err == nil {
		_ = json.Unmarshal([]byte(v), &n)
	}
	return n
}

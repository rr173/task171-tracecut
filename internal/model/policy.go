package model

import (
	"fmt"
	"regexp"
	"time"
)

// SamplingPolicy 描述某类 span（按服务与操作模式匹配）的采样策略。
// 解释规则：SampleRate 表示保留比例（0-100，按 trace 哈希稳定采样），
// KeepError 表示错误 span 必须保留（采样违例检测的核心依据）。
type SamplingPolicy struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	Name            string    `json:"name"`
	ServicePattern  string    `json:"service_pattern"`  // 前缀通配，如 "checkout-*"
	OperationPattern string   `json:"operation_pattern"` // 前缀通配，如 "payment.*"
	SampleRate      int       `json:"sample_rate"`      // 0-100
	KeepError       bool      `json:"keep_error"`
	Priority        int       `json:"priority"` // 值越大优先级越高
	Active          bool      `json:"active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// NewSamplingPolicy 构造采样策略。
func NewSamplingPolicy(tenantID, name, servicePattern, operationPattern string,
	sampleRate int, keepError bool, priority int) *SamplingPolicy {
	now := time.Now().UTC()
	return &SamplingPolicy{
		ID:               NewID("pol"),
		TenantID:         tenantID,
		Name:             name,
		ServicePattern:   servicePattern,
		OperationPattern: operationPattern,
		SampleRate:       sampleRate,
		KeepError:        keepError,
		Priority:         priority,
		Active:           true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

// Validate 校验策略字段。
func (p *SamplingPolicy) Validate() error {
	if p.Name == "" || p.ServicePattern == "" {
		return Wrap(ErrInvalidInput, p.ID, "name and service_pattern are required")
	}
	if p.SampleRate < 0 || p.SampleRate > 100 {
		return Wrap(ErrInvalidInput, p.ID, fmt.Sprintf("sample_rate out of range: %d", p.SampleRate))
	}
	return nil
}

// Matches 判断策略是否匹配给定 span 的服务与操作。
func (p *SamplingPolicy) Matches(service, operation string) bool {
	return prefixMatch(p.ServicePattern, service) && prefixMatch(p.OperationPattern, operation)
}

// ShouldKeep 判断某个 span 是否应被策略保留。
// 错误 span 且策略要求保留错误 → 必须保留；否则按哈希稳定采样。
func (p *SamplingPolicy) ShouldKeep(traceID, spanID string, isError bool) bool {
	if p.KeepError && isError {
		return true
	}
	if p.SampleRate >= 100 {
		return true
	}
	if p.SampleRate <= 0 {
		return false
	}
	h := stableBucket(traceID + "|" + spanID)
	return h < p.SampleRate
}

// prefixMatch 执行前缀通配匹配："checkout-*" 匹配 "checkout-svc"。
func prefixMatch(pattern, actual string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	if len(pattern) > 0 && pattern[len(pattern)-1] == '*' {
		return len(actual) >= len(pattern)-1 && actual[:len(pattern)-1] == pattern[:len(pattern)-1]
	}
	return pattern == actual
}

// stableBucket 把字符串稳定映射到 [0,100) 区间，用于可复现的采样决策。
func stableBucket(key string) int {
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return int(h % 100)
}

// safePattern 校验模式不包含非法字符。
var safePattern = regexp.MustCompile(`^[A-Za-z0-9_.\-:*]+$`)

// ValidatePattern 校验服务/操作模式语法。
func ValidatePattern(pattern string) error {
	if !safePattern.MatchString(pattern) {
		return Wrap(ErrInvalidInput, pattern, "pattern contains illegal characters")
	}
	return nil
}

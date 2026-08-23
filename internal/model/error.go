// Package model 定义分布式追踪因果链截断诊断服务的核心实体、
// 状态机与领域错误。所有实体均为纯数据对象，不持有存储或服务依赖，
// 保证可独立于具体持久化实现进行单元测试。
package model

import (
	"errors"
	"fmt"
)

// 领域错误集合。业务层通过这些哨兵错误区分不同的失败原因，
// HTTP 层据此映射为对应的 4xx/5xx 状态码。
var (
	// ErrNotFound 表示目标实体不存在。
	ErrNotFound = errors.New("entity not found")

	// ErrConflict 表示相同 span ID 携带不一致内容，禁止静默覆盖。
	ErrConflict = errors.New("span content conflict")

	// ErrCrossTenant 表示尝试关联不属于当前租户的 span/批次。
	ErrCrossTenant = errors.New("cross-tenant association rejected")

	// ErrMutualParent 表示两个 span 相互声明为对方的父节点，形成非法声明。
	ErrMutualParent = errors.New("mutual parent declaration rejected")

	// ErrTimeInversion 表示时间无限倒置：子 span 的结束时间早于父 span 的开始时间。
	ErrTimeInversion = errors.New("unbounded time inversion rejected")

	// ErrSealedAppend 表示向已封存批次追加数据，封存批次不可被新策略重新解释。
	ErrSealedAppend = errors.New("append to sealed batch rejected")

	// ErrBadState 表示实体当前状态不允许执行该操作（非法状态迁移）。
	ErrBadState = errors.New("illegal state transition")

	// ErrInvalidInput 表示请求载荷不满足基本校验（字段缺失、格式非法等）。
	ErrInvalidInput = errors.New("invalid input")

	// ErrAlreadyExists 表示同名/同键实体已存在。
	ErrAlreadyExists = errors.New("entity already exists")

	// ErrRebuildPending 表示重建尚未完成，无法读取链路结果。
	ErrRebuildPending = errors.New("rebuild not completed")

	// ErrNotRebuildable 表示批次证据不足，无法重建因果链。
	ErrNotRebuildable = errors.New("batch has insufficient evidence")
)

// 带上下文的领域错误，便于在日志与 API 响应中携带实体标识。
type DomainError struct {
	Kind    error
	Message string
	Subject string
}

func (e *DomainError) Error() string {
	if e.Subject != "" {
		return fmt.Sprintf("%s: %s (subject=%s)", e.Message, e.Kind, e.Subject)
	}
	return fmt.Sprintf("%s: %s", e.Message, e.Kind)
}

func (e *DomainError) Unwrap() error { return e.Kind }

// Wrap 把底层错误包装为带业务语境的领域错误。
func Wrap(kind error, subject, msg string) error {
	return &DomainError{Kind: kind, Message: msg, Subject: subject}
}

// IsDomainError 判断错误是否属于给定的哨兵错误类别。
func IsDomainError(err error, kind error) bool {
	return errors.Is(err, kind)
}

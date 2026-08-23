// Package rebuild 实现因果链重建模块：从一批乱序到达的 span 中恢复
// trace 的因果链（父子关系 + 消息传播边），发现截断断点并归类
// （孤儿 / 时间冲突 / 采样省略 / 传播缺失 / 环）。重建进度以游标
// 持久化，支持重启后从未完成处继续。
package rebuild

import (
	"context"
	"fmt"
	"sort"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// Service 是重建模块的外观。
type Service struct {
	store *store.Store
	bps   *BreakpointFinder
}

// NewService 构造重建服务。
func NewService(st *store.Store) *Service {
	return &Service{
		store: st,
		bps:   NewBreakpointFinder(st),
	}
}

// RebuildTrace 重建单个 trace 的因果链：
//  1. 读取全部 span（按到达序号稳定排序）；
//  2. 检测环；检测时间倒置；
//  3. 识别根与孤儿；
//  4. 发现断点（孤儿、时间冲突、传播缺失、采样省略）；
//  5. 更新 span 分类状态与重建游标。
func (s *Service) RebuildTrace(ctx context.Context, batch *model.Batch, traceID string) (*model.Chain, error) {
	spans, err := s.store.ListSpansByTrace(ctx, batch.ID, traceID)
	if err != nil {
		return nil, fmt.Errorf("list spans: %w", err)
	}
	if len(spans) == 0 {
		return nil, model.ErrNotFound
	}
	chain := model.NewChain(batch.ID, batch.TenantID, traceID)
	chain.Spans = spans

	// 1) 环检测：若存在环，链路为环状态，跳过其余诊断。
	if cycle := DetectCycle(spans); len(cycle) > 0 {
		chain.Status = model.ChainCyclic
		chain.RootSpanID = ""
		bp := model.NewBreakpoint(batch.ID, traceID, model.BpCycle, cycle[0], "",
			fmt.Sprintf("parent-child relation forms a cycle: %v", cycle),
			"span parent relation must be a DAG")
		chain.Breakpoints = append(chain.Breakpoints, bp)
		return s.finalize(ctx, batch, traceID, chain)
	}

	// 2) 构建父子索引并识别根。
	roots := findRoots(spans)
	chain.RootSpanID = roots[0]
	chain.Depth = computeDepth(spans, roots[0])

	// 3) 断点发现。
	breakpoints := s.bps.FindAll(ctx, batch, traceID, spans, chain)
	chain.Breakpoints = breakpoints

	// 4) 汇总状态。
	chain.MissingCount = len(breakpoints)
	if len(breakpoints) == 0 {
		chain.Status = model.ChainContinuous
	} else {
		chain.Status = model.ChainTruncated
	}
	// 持久化断点（幂等重写），供查询与诊断复用。
	if err := s.store.ReplaceBreakpoints(ctx, batch.ID, traceID, breakpoints); err != nil {
		return nil, fmt.Errorf("persist breakpoints: %w", err)
	}
	return s.finalize(ctx, batch, traceID, chain)
}

// RebuildBatch 重建批次内全部 trace，返回每条的链路结果。
func (s *Service) RebuildBatch(ctx context.Context, batch *model.Batch) ([]*model.Chain, error) {
	if !batch.AppendAllowed() && batch.Status == model.BatchSealed {
		return nil, model.Wrap(model.ErrSealedAppend, batch.ID, "sealed batch cannot be rebuilt")
	}
	traces, err := s.store.ListTracesByBatch(ctx, batch.ID)
	if err != nil {
		return nil, err
	}
	out := make([]*model.Chain, 0, len(traces))
	for _, t := range traces {
		ch, err := s.RebuildTrace(ctx, batch, t)
		if err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	// 批次推进到可重建或证据不足。
	if len(traces) == 0 {
		if err := batch.MarkInsufficient(); err != nil {
			return nil, err
		}
	} else {
		if err := batch.MarkRebuildable(); err != nil {
			return nil, err
		}
	}
	batch.BreakpointCount = totalBreakpoints(out)
	if err := s.store.UpdateBatch(ctx, batch); err != nil {
		return nil, err
	}
	return out, nil
}

// finalize 落盘 span 状态与重建游标。
func (s *Service) finalize(ctx context.Context, batch *model.Batch, traceID string, chain *model.Chain) (*model.Chain, error) {
	// 批量更新 span 分类状态。
	for _, sp := range chain.Spans {
		if err := s.store.SetSpanStatus(ctx, batch.ID, traceID, sp.SpanID, sp.Status); err != nil {
			return nil, err
		}
	}
	// 落盘游标。
	last, err := s.store.MaxArrivalSeq(ctx, batch.ID, traceID)
	if err != nil {
		return nil, err
	}
	cursor := model.NewRebuildCursor(batch.ID, traceID, last)
	cursor.SpanCount = len(chain.Spans)
	cursor.Done(chain.Status, len(chain.Breakpoints))
	if err := s.store.UpsertCursor(ctx, cursor); err != nil {
		return nil, err
	}
	return chain, nil
}

// findRoots 找出全部根 span（无父且未被其它 span 声明为父的候选，
// 实际以 ParentSpanID 为空为准；若没有声明根则取到达最早的 span）。
func findRoots(spans []*model.Span) []string {
	roots := make([]string, 0)
	byID := make(map[string]*model.Span, len(spans))
	for _, sp := range spans {
		byID[sp.SpanID] = sp
	}
	children := make(map[string]int)
	for _, sp := range spans {
		if sp.ParentSpanID != "" {
			children[sp.ParentSpanID]++
		}
	}
	for _, sp := range spans {
		if sp.ParentSpanID == "" {
			roots = append(roots, sp.SpanID)
		}
	}
	if len(roots) == 0 {
		// 无显式根：选择最早到达且无父在库中的 span 作为根。
		sorted := append([]*model.Span(nil), spans...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ArrivalSeq < sorted[j].ArrivalSeq })
		for _, sp := range sorted {
			if _, ok := byID[sp.ParentSpanID]; !ok && sp.ParentSpanID != "" {
				// 父在库中缺失 → 最接近根。
				roots = append(roots, sp.SpanID)
				break
			}
		}
		if len(roots) == 0 {
			roots = append(roots, sorted[0].SpanID)
		}
	}
	return roots
}

// computeDepth 计算链路深度（根为 1，沿父子关系递增）。
func computeDepth(spans []*model.Span, rootID string) int {
	children := make(map[string][]string)
	for _, sp := range spans {
		if sp.ParentSpanID != "" {
			children[sp.ParentSpanID] = append(children[sp.ParentSpanID], sp.SpanID)
		}
	}
	var walk func(id string, depth int) int
	walk = func(id string, depth int) int {
		max := depth
		for _, c := range children[id] {
			if d := walk(c, depth+1); d > max {
				max = d
			}
		}
		return max
	}
	return walk(rootID, 1)
}

// totalBreakpoints 统计全部链路的断点总数。
func totalBreakpoints(chains []*model.Chain) int {
	n := 0
	for _, c := range chains {
		n += len(c.Breakpoints)
	}
	return n
}

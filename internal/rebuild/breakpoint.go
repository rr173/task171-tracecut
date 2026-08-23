package rebuild

import (
	"context"
	"fmt"
	"sort"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// BreakpointFinder 负责发现链路中的截断断点。
type BreakpointFinder struct {
	store *store.Store
}

// NewBreakpointFinder 构造断点发现器。
func NewBreakpointFinder(st *store.Store) *BreakpointFinder {
	return &BreakpointFinder{store: st}
}

// FindAll 对给定 trace 的 span 集合执行全部断点检测：
//  1. 孤儿：非根 span 的父在库中缺失；
//  2. 时间冲突：父-子时间倒置（子开始早于父开始）或区间非法；
//  3. 传播缺失：存在消息消费关联但 span 未携带传播上下文（无父且非根）；
//  4. 采样省略：策略要求保留但子链缺失（由 policy 模块解释）。
//
// 返回按类型分组的断点列表。
func (f *BreakpointFinder) FindAll(ctx context.Context, batch *model.Batch,
	traceID string, spans []*model.Span, chain *model.Chain) []*model.Breakpoint {
	out := make([]*model.Breakpoint, 0)
	byID := make(map[string]*model.Span, len(spans))
	for _, sp := range spans {
		byID[sp.SpanID] = sp
	}
	childrenOf := make(map[string][]*model.Span)
	for _, sp := range spans {
		if sp.ParentSpanID != "" {
			childrenOf[sp.ParentSpanID] = append(childrenOf[sp.ParentSpanID], sp)
		}
	}

	// 1) 孤儿断点：非根 span 的父缺失。
	for _, sp := range spans {
		if sp.IsRoot {
			continue
		}
		if _, ok := byID[sp.ParentSpanID]; !ok {
			sp.Status = model.SpanOrphan
			out = append(out, model.NewBreakpoint(batch.ID, traceID, model.BpOrphan,
				sp.SpanID, sp.ParentSpanID,
				fmt.Sprintf("span %s has missing parent %s (service=%s op=%s)",
					sp.SpanID, sp.ParentSpanID, sp.Service, sp.Operation),
				"parent span should exist within the same trace unless root"))
		}
	}

	// 2) 时间冲突断点。
	for _, sp := range spans {
		if sp.ParentSpanID == "" {
			continue
		}
		parent, ok := byID[sp.ParentSpanID]
		if !ok {
			continue // 已在孤儿断点处理
		}
		if sp.StartUs < parent.StartUs {
			sp.Status = model.SpanTimeConflict
			out = append(out, model.NewBreakpoint(batch.ID, traceID, model.BpTimeConflict,
				sp.SpanID, sp.ParentSpanID,
				fmt.Sprintf("child %s starts at %d before parent %s starts at %d",
					sp.SpanID, sp.StartUs, parent.SpanID, parent.StartUs),
				"child span must start after its parent"))
		}
	}

	// 3) 传播缺失断点：span 存在消息消费关联（异步边界），但未携带
	//    传播上下文（无父 span）。即使其 ParentSpanID 为空（被误认为根），
	//    只要它是消息消费者，缺失父就构成上下文传播缺失。
	links, err := f.consumedLinks(ctx, batch.ID, traceID)
	if err == nil {
		for _, sp := range spans {
			topic, hasLink := links[sp.SpanID]
			if !hasLink {
				continue
			}
			// 有父且父在库中 → 传播正常。
			if sp.ParentSpanID != "" {
				if _, ok := byID[sp.ParentSpanID]; ok {
					continue
				}
			}
			sp.Status = model.SpanPropagationMissing
			out = append(out, model.NewBreakpoint(batch.ID, traceID, model.BpPropagationMissing,
				sp.SpanID, sp.ParentSpanID,
				fmt.Sprintf("consumer span %s (topic=%s) has no propagation context: "+
					"producer trace context was not carried across the message boundary",
					sp.SpanID, topic),
				"message consumers should receive trace context via propagated headers"))
		}
	}

	// 4) 采样省略断点：根存在、有子 span 声明但实际缺失（父 span 声明了不存在的子）。
	//    由声明缺失触发，配合策略解释（详见 diagnose 包做最终成因判定）。
	for _, sp := range spans {
		declared, ok := chainDeclaredChildren(sp)
		if !ok {
			continue
		}
		for _, childID := range declared {
			if _, present := byID[childID]; !present {
				out = append(out, model.NewBreakpoint(batch.ID, traceID, model.BpSamplingViolation,
					sp.SpanID, childID,
					fmt.Sprintf("span %s declares child %s that is absent from the trace",
						sp.SpanID, childID),
					"declared child span should exist; absence may indicate sampling or loss"))
			}
		}
	}

	// 排序保证输出稳定：类型 → spanID。
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].SpanID < out[j].SpanID
	})
	return out
}

// consumedLinks 汇总批次内 trace 的消费消息关联：spanID → topic。
func (f *BreakpointFinder) consumedLinks(ctx context.Context, batchID, traceID string) (map[string]string, error) {
	// 通过批次内 span 逐一反查较慢；这里直接查关联表按 trace 过滤。
	rows := f.store.QueryConsumedByTrace(ctx, batchID, traceID)
	out := make(map[string]string, len(rows))
	for _, l := range rows {
		out[l.SpanID] = l.Topic
	}
	return out, nil
}

// chainDeclaredChildren 读取 span 属性中声明的子 span 集合。
// 约定：span 属性 key="declared_children" 以逗号分隔子 span ID。
func chainDeclaredChildren(sp *model.Span) ([]string, bool) {
	for _, kv := range sp.Attributes {
		if kv.Key == "declared_children" && kv.Value != "" {
			return splitCSV(kv.Value), true
		}
	}
	return nil, false
}

// splitCSV 按逗号拆分字符串。
func splitCSV(s string) []string {
	out := make([]string, 0)
	cur := ""
	for _, r := range s {
		if r == ',' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

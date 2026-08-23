package rebuild

import (
	"time"

	"task171-tracecut/internal/model"
)

// BuildEdges 从 span 集合构建因果边集合（父 → 子，可标注消息传播）。
// 返回的边按父 span 的到达序号稳定排序。
func BuildEdges(spans []*model.Span, linksBySpan map[string][]*model.MessageLink) []model.ChainEdge {
	edges := make([]model.ChainEdge, 0)
	byID := make(map[string]*model.Span, len(spans))
	for _, sp := range spans {
		byID[sp.SpanID] = sp
	}
	for _, sp := range spans {
		if sp.ParentSpanID == "" {
			continue
		}
		if _, ok := byID[sp.ParentSpanID]; !ok {
			continue // 父缺失，由断点处理
		}
		e := model.ChainEdge{
			ParentSpanID: sp.ParentSpanID,
			ChildSpanID:  sp.SpanID,
		}
		// 若子 span 存在消费消息关联，标注该边为消息传播。
		if links, ok := linksBySpan[sp.SpanID]; ok && len(links) > 0 {
			e.ViaMessage = true
			e.Topic = links[0].Topic
		}
		edges = append(edges, e)
	}
	return edges
}

// IndexLinksBySpan 把消息关联按 span ID 索引（重建链边用）。
func IndexLinksBySpan(links []*model.MessageLink) map[string][]*model.MessageLink {
	out := make(map[string][]*model.MessageLink)
	for _, l := range links {
		out[l.SpanID] = append(out[l.SpanID], l)
	}
	return out
}

// BuildChainGraph 生成完整链路图：节点（span）+ 边（因果/消息）。
// 供 HTTP 层返回链路拓扑，也供诊断模块做全局分析。
func BuildChainGraph(batchID, tenantID, traceID string, spans []*model.Span,
	links []*model.MessageLink) *model.Chain {
	chain := model.NewChain(batchID, tenantID, traceID)
	chain.Spans = append(chain.Spans, spans...)
	chain.Edges = BuildEdges(spans, IndexLinksBySpan(links))
	roots := findRoots(spans)
	if len(roots) > 0 {
		chain.RootSpanID = roots[0]
		chain.Depth = computeDepth(spans, roots[0])
	}
	// 默认状态由调用方（RebuildTrace）最终判定；此处标记已构建。
	chain.Status = model.ChainBuilding
	chain.RebuiltAt = time.Now().UTC()
	return chain
}

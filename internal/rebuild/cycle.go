package rebuild

import "task171-tracecut/internal/model"

// DetectCycle 检测 span 父子关系是否成环，返回环上的 span ID 序列。
// 使用三色标记 DFS（0=未访问, 1=访问中, 2=已结束）。
// 返回 nil 表示无环。
func DetectCycle(spans []*model.Span) []string {
	byID := make(map[string]*model.Span, len(spans))
	for _, sp := range spans {
		byID[sp.SpanID] = sp
	}
	children := make(map[string][]string)
	for _, sp := range spans {
		if sp.ParentSpanID != "" {
			if _, ok := byID[sp.ParentSpanID]; ok {
				children[sp.ParentSpanID] = append(children[sp.ParentSpanID], sp.SpanID)
			}
		}
	}
	color := make(map[string]int)
	var stack []string
	var found []string

	var dfs func(id string) bool
	dfs = func(id string) bool {
		color[id] = 1
		stack = append(stack, id)
		for _, c := range children[id] {
			if color[c] == 1 {
				// 找到环：从 c 到当前栈顶。
				found = cycleFromStack(stack, c)
				return true
			}
			if color[c] == 0 {
				if dfs(c) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = 2
		return false
	}

	for _, sp := range spans {
		if color[sp.SpanID] == 0 {
			if dfs(sp.SpanID) {
				return found
			}
		}
	}
	return nil
}

// cycleFromStack 从 DFS 栈中提取从 start 到栈顶的环。
func cycleFromStack(stack []string, start string) []string {
	idx := -1
	for i, v := range stack {
		if v == start {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	out := append([]string(nil), stack[idx:]...)
	return append(out, start)
}

// mutualParent 判断两个 span 是否相互声明为父（上游检测用，供验证层调用）。
func mutualParent(a, b *model.Span) bool {
	return a.ParentSpanID == b.SpanID && b.ParentSpanID == a.SpanID
}

// ValidateTreeShape 校验父子关系的基本拓扑约束，返回违规描述。
// 供摄取校验与重建前置检查共用。
func ValidateTreeShape(spans []*model.Span) []string {
	problems := make([]string, 0)
	byID := make(map[string]*model.Span, len(spans))
	for _, sp := range spans {
		byID[sp.SpanID] = sp
	}
	for i := 0; i < len(spans); i++ {
		for j := i + 1; j < len(spans); j++ {
			if mutualParent(spans[i], spans[j]) {
				problems = append(problems,
					"mutual parent: "+spans[i].SpanID+" <-> "+spans[j].SpanID)
			}
		}
		if spans[i].ParentSpanID != "" {
			if _, ok := byID[spans[i].ParentSpanID]; !ok {
				// 父缺失本身不算拓扑错误（会成为孤儿断点），此处仅记录。
				continue
			}
		}
	}
	return problems
}

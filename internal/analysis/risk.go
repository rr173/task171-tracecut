// Package analysis 提供面向追踪链路的风险评估能力。
package analysis

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"

	"task171-tracecut/internal/model"
)

// Severity 表示风险等级。
type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityModerate Severity = "moderate"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// Dimension 表示风险来源维度。
type Dimension string

const (
	DimensionTopology  Dimension = "topology"
	DimensionTiming    Dimension = "timing"
	DimensionSampling  Dimension = "sampling"
	DimensionTransport Dimension = "transport"
	DimensionEvidence  Dimension = "evidence"
)

// Finding 是一个可解释的风险发现。
type Finding struct {
	Code        string    `json:"code"`
	Dimension   Dimension `json:"dimension"`
	Severity    Severity  `json:"severity"`
	Points      int       `json:"points"`
	TraceID     string    `json:"trace_id,omitempty"`
	SpanID      string    `json:"span_id,omitempty"`
	Title       string    `json:"title"`
	Explanation string    `json:"explanation"`
	Action      string    `json:"action"`
}

// Score 是对一个批次的风险汇总。
type Score struct {
	BatchID         string            `json:"batch_id"`
	TraceCount      int               `json:"trace_count"`
	ScoredTraces    int               `json:"scored_traces"`
	TotalPoints     int               `json:"total_points"`
	Normalized      int               `json:"normalized_score"`
	Severity        Severity          `json:"severity"`
	Confidence      float64           `json:"confidence"`
	TopDimension    Dimension         `json:"top_dimension"`
	Findings        []Finding         `json:"findings"`
	Recommendations []string          `json:"recommendations"`
	DimensionPoints map[Dimension]int `json:"dimension_points"`
	Fingerprint     string            `json:"fingerprint"`
}

// TraceInput 是分析器消费的单条 trace 视图。
type TraceInput struct {
	Chain       *model.Chain
	Breakpoints []*model.Breakpoint
	Diagnostics []*model.Diagnostic
}

// Analyzer 将链路结构、断点和诊断证据转换为风险评分。
type Analyzer struct {
	weights map[model.BreakpointKind]int
}

// NewAnalyzer 创建默认风险分析器。
func NewAnalyzer() *Analyzer {
	return &Analyzer{weights: map[model.BreakpointKind]int{
		model.BpOrphan:             18,
		model.BpTimeConflict:       24,
		model.BpSamplingViolation:  30,
		model.BpPropagationMissing: 27,
		model.BpCycle:              42,
	}}
}

// AnalyzeBatch 汇总多个 trace 的风险发现并生成批次评分。
func (a *Analyzer) AnalyzeBatch(batchID string, traces []TraceInput) *Score {
	s := &Score{BatchID: batchID, TraceCount: len(traces), Findings: make([]Finding, 0)}
	dimensionPoints := make(map[Dimension]int)
	for _, trace := range traces {
		if trace.Chain != nil {
			s.ScoredTraces++
			a.addChainFindings(s, trace.Chain, dimensionPoints)
		}
		for _, bp := range trace.Breakpoints {
			finding := a.breakpointFinding(bp)
			a.addFinding(s, finding, dimensionPoints)
		}
		for _, d := range trace.Diagnostics {
			finding := a.diagnosticFinding(d)
			a.addFinding(s, finding, dimensionPoints)
		}
	}
	a.finalize(s, dimensionPoints)
	return s
}

func (a *Analyzer) addChainFindings(s *Score, chain *model.Chain, dims map[Dimension]int) {
	switch chain.Status {
	case model.ChainCyclic:
		a.addFinding(s, Finding{Code: "CHAIN_CYCLE", Dimension: DimensionTopology,
			Severity: SeverityCritical, Points: 42, TraceID: chain.TraceID,
			Title: "因果链存在环", Explanation: "父子关系无法形成有向无环图，链路归因结果不可信。",
			Action: "修正产生循环 parent span 的埋点或关联规则。"}, dims)
	case model.ChainTruncated:
		a.addFinding(s, Finding{Code: "CHAIN_TRUNCATED", Dimension: DimensionTopology,
			Severity: SeverityModerate, Points: 8, TraceID: chain.TraceID,
			Title: "因果链被截断", Explanation: "链路存在至少一个无法闭合的边界。",
			Action: "优先处理同一 trace 中分值最高的断点。"}, dims)
	}
	if chain.Depth > 12 {
		a.addFinding(s, Finding{Code: "CHAIN_DEEP", Dimension: DimensionTopology,
			Severity: SeverityModerate, Points: 8, TraceID: chain.TraceID,
			Title: "因果链过深", Explanation: fmt.Sprintf("链路深度为 %d，深层传播会放大采样和上下文丢失风险。", chain.Depth),
			Action: "检查深层调用的上下文注入和采样继承。"}, dims)
	}
}

func (a *Analyzer) breakpointFinding(bp *model.Breakpoint) Finding {
	points := a.weights[bp.Kind]
	if points == 0 {
		points = 12
	}
	f := Finding{Points: points, TraceID: bp.TraceID, SpanID: bp.SpanID}
	switch bp.Kind {
	case model.BpOrphan:
		f.Code, f.Dimension, f.Severity = "MISSING_PARENT", DimensionTopology, SeverityModerate
		f.Title = "父 span 缺失"
		f.Explanation = fmt.Sprintf("span %s 引用了不存在的父 span %s。", bp.SpanID, bp.ParentID)
		f.Action = "检查父 span 是否被采样丢弃，或传播链是否在服务边界断开。"
	case model.BpTimeConflict:
		f.Code, f.Dimension, f.Severity = "TIME_ORDER", DimensionTiming, SeverityHigh
		f.Title = "时间顺序冲突"
		f.Explanation = bp.Detail
		f.Action = "校准服务时钟并检查 span 开始时间的采集来源。"
	case model.BpSamplingViolation:
		f.Code, f.Dimension, f.Severity = "SAMPLING_GAP", DimensionSampling, SeverityHigh
		f.Title = "采样策略未满足"
		f.Explanation = bp.Detail
		f.Action = "核对错误保留策略与下游服务的采样继承。"
	case model.BpPropagationMissing:
		f.Code, f.Dimension, f.Severity = "CONTEXT_GAP", DimensionTransport, SeverityHigh
		f.Title = "上下文传播缺失"
		f.Explanation = bp.Detail
		f.Action = "检查消息 header 注入、提取和消费者 span 的 parent 设置。"
	case model.BpCycle:
		f.Code, f.Dimension, f.Severity = "PARENT_CYCLE", DimensionTopology, SeverityCritical
		f.Title = "父子关系成环"
		f.Explanation = bp.Detail
		f.Action = "阻止循环 parent 关系继续进入重建流水线。"
	default:
		f.Code, f.Dimension, f.Severity = "UNKNOWN_BREAKPOINT", DimensionEvidence, SeverityModerate
		f.Title = "未分类断点"
		f.Explanation = bp.Detail
		f.Action = "补充断点类型与证据字段后重新评估。"
	}
	return f
}

func (a *Analyzer) diagnosticFinding(d *model.Diagnostic) Finding {
	points := d.Severity * 3
	if points < 3 {
		points = 3
	}
	if points > 18 {
		points = 18
	}
	dim := DimensionEvidence
	if d.Kind == model.BpSamplingViolation {
		dim = DimensionSampling
	} else if d.Kind == model.BpPropagationMissing {
		dim = DimensionTransport
	}
	return Finding{Code: "DIAGNOSTIC_" + strings.ToUpper(string(d.Status)), Dimension: dim,
		Severity: severityForPoints(points), Points: points, TraceID: d.TraceID, SpanID: d.SpanID,
		Title: "诊断证据影响", Explanation: d.Summary,
		Action: "保留事实、期望和推断证据，确认前不要将其固化为自动规则。"}
}

func (a *Analyzer) addFinding(s *Score, f Finding, dims map[Dimension]int) {
	// 每个发现都是独立证据；聚合评分保留全部来源，便于用户回溯。
	if f.Points < 0 {
		f.Points = 0
	}
	s.Findings = append(s.Findings, f)
	dims[f.Dimension] += f.Points
}

func (a *Analyzer) finalize(s *Score, dims map[Dimension]int) {
	// 维度聚合必须按稳定顺序进行：TotalPoints 与 TopDimension 都会进入对外契约
	// （指纹头、API 头与评分 JSON），因此不能依赖 map 迭代的随机顺序。
	orderedDims := make([]Dimension, 0, len(dims))
	for dimension := range dims {
		orderedDims = append(orderedDims, dimension)
	}
	sort.Slice(orderedDims, func(i, j int) bool { return orderedDims[i] < orderedDims[j] })
	var topPoints int
	for _, dimension := range orderedDims {
		points := dims[dimension]
		if points > topPoints {
			topPoints = points
			s.TopDimension = dimension
		}
		s.TotalPoints += points
	}
	if s.TotalPoints > 100 {
		s.Normalized = 100
	} else {
		s.Normalized = s.TotalPoints
	}
	s.Severity = severityForPoints(s.Normalized)
	if s.ScoredTraces == 0 {
		s.Confidence = 0
	} else {
		s.Confidence = float64(s.ScoredTraces) / float64(s.TraceCount)
		if s.Confidence > 1 {
			s.Confidence = 1
		}
	}
	s.Recommendations = recommendations(s)
	s.DimensionPoints = make(map[Dimension]int, len(dims))
	for dimension, points := range dims {
		s.DimensionPoints[dimension] = points
	}
	s.Fingerprint = fingerprint(s)
	sort.SliceStable(s.Findings, func(i, j int) bool {
		if s.Findings[i].Points != s.Findings[j].Points {
			return s.Findings[i].Points > s.Findings[j].Points
		}
		return s.Findings[i].Code < s.Findings[j].Code
	})
}

func severityForPoints(points int) Severity {
	switch {
	case points >= 75:
		return SeverityCritical
	case points >= 50:
		return SeverityHigh
	case points >= 20:
		return SeverityModerate
	default:
		return SeverityLow
	}
}

func recommendations(s *Score) []string {
	if len(s.Findings) == 0 {
		return []string{"继续观察新批次，当前没有可解释的链路风险发现。"}
	}
	out := make([]string, 0, 4)
	seen := make(map[string]bool)
	for _, finding := range s.Findings {
		if seen[finding.Action] {
			continue
		}
		seen[finding.Action] = true
		out = append(out, finding.Action)
		if len(out) == 4 {
			break
		}
	}
	return out
}

// AddFinding 将一个发现加入评分并同步维度聚合。
func (a *Analyzer) AddFinding(s *Score, dims map[Dimension]int, f Finding) {
	s.Findings = append(s.Findings, f)
	dims[f.Dimension] += f.Points
}

// IsActionable 表示该评分是否需要工程师采取措施。
func (s *Score) IsActionable() bool {
	return s.Severity == SeverityHigh || s.Severity == SeverityCritical
}

// CriticalFindings 返回高危和严重发现，保持评分中的原始排序。
func (s *Score) CriticalFindings() []Finding {
	out := make([]Finding, 0)
	for _, finding := range s.Findings {
		if finding.Severity == SeverityHigh || finding.Severity == SeverityCritical {
			out = append(out, finding)
		}
	}
	return out
}

// Explain 将评分转换为面向工程师的单段解释。
func (s *Score) Explain() string {
	if len(s.Findings) == 0 {
		return "未发现链路风险，当前批次可以继续观察。"
	}
	parts := make([]string, 0, 4)
	if s.TopDimension != "" {
		parts = append(parts, "主要风险维度为"+string(s.TopDimension))
	}
	parts = append(parts, fmt.Sprintf("归一化评分为%d，等级为%s", s.Normalized, s.Severity))
	if s.Confidence < 1 {
		parts = append(parts, fmt.Sprintf("仅覆盖%d/%d条可重建链路", s.ScoredTraces, s.TraceCount))
	}
	if len(s.Recommendations) > 0 {
		parts = append(parts, "首要动作："+s.Recommendations[0])
	}
	return strings.Join(parts, "；")
}

// DimensionSummary 是按风险维度计算的展示摘要。
type DimensionSummary struct {
	Dimension Dimension `json:"dimension"`
	Points    int       `json:"points"`
	Share     float64   `json:"share"`
}

// SummarizeDimensions 将维度分值转换为稳定的可展示结构。
func (s *Score) SummarizeDimensions() []DimensionSummary {
	if len(s.DimensionPoints) == 0 || s.TotalPoints == 0 {
		return []DimensionSummary{}
	}
	out := make([]DimensionSummary, 0, len(s.DimensionPoints))
	for dimension, points := range s.DimensionPoints {
		out = append(out, DimensionSummary{Dimension: dimension, Points: points,
			Share: float64(points) / float64(s.TotalPoints)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Points != out[j].Points {
			return out[i].Points > out[j].Points
		}
		return out[i].Dimension < out[j].Dimension
	})
	return out
}

// Validate 检查评分是否满足 API 输出契约。
func (s *Score) Validate() error {
	if s.BatchID == "" {
		return fmt.Errorf("batch id is required")
	}
	if s.TraceCount < 0 || s.ScoredTraces < 0 || s.ScoredTraces > s.TraceCount {
		return fmt.Errorf("invalid trace coverage: %d/%d", s.ScoredTraces, s.TraceCount)
	}
	if s.Normalized < 0 || s.Normalized > 100 {
		return fmt.Errorf("normalized score out of range: %d", s.Normalized)
	}
	if s.Fingerprint == "" {
		return fmt.Errorf("fingerprint is required")
	}
	return nil
}

// Clone 返回评分快照，避免调用方修改服务层缓存中的切片和映射。
func (s *Score) Clone() *Score {
	copyScore := *s
	copyScore.Findings = append([]Finding(nil), s.Findings...)
	copyScore.Recommendations = append([]string(nil), s.Recommendations...)
	copyScore.DimensionPoints = make(map[Dimension]int, len(s.DimensionPoints))
	for dimension, points := range s.DimensionPoints {
		copyScore.DimensionPoints[dimension] = points
	}
	return &copyScore
}

// Merge 把多个分批评分合并为一份批次级摘要。
func Merge(scores ...*Score) *Score {
	merged := &Score{Findings: make([]Finding, 0)}
	dims := make(map[Dimension]int)
	for _, score := range scores {
		if score == nil {
			continue
		}
		if merged.BatchID == "" {
			merged.BatchID = score.BatchID
		}
		merged.TraceCount += score.TraceCount
		merged.ScoredTraces += score.ScoredTraces
		merged.Findings = append(merged.Findings, score.Findings...)
		for dimension, points := range score.DimensionPoints {
			dims[dimension] += points
		}
	}
	mergedDims := make([]Dimension, 0, len(dims))
	for dimension := range dims {
		mergedDims = append(mergedDims, dimension)
	}
	sort.Slice(mergedDims, func(i, j int) bool { return mergedDims[i] < mergedDims[j] })
	var topPoints int
	for _, dimension := range mergedDims {
		points := dims[dimension]
		if points > topPoints {
			topPoints = points
			merged.TopDimension = dimension
		}
		merged.TotalPoints += points
		merged.DimensionPoints = appendDimension(merged.DimensionPoints, dimension, points)
	}
	if merged.TotalPoints > 100 {
		merged.Normalized = 100
	} else {
		merged.Normalized = merged.TotalPoints
	}
	merged.Severity = severityForPoints(merged.Normalized)
	if merged.TraceCount > 0 {
		merged.Confidence = float64(merged.ScoredTraces) / float64(merged.TraceCount)
	}
	merged.Recommendations = recommendations(merged)
	merged.Fingerprint = fingerprint(merged)
	return merged
}

func appendDimension(current map[Dimension]int, dimension Dimension, points int) map[Dimension]int {
	if current == nil {
		current = make(map[Dimension]int)
	}
	current[dimension] = points
	return current
}

func fingerprint(s *Score) string {
	parts := []string{s.BatchID, fmt.Sprint(s.TotalPoints), string(s.Severity)}
	for _, finding := range s.Findings {
		parts = append(parts, finding.Code, finding.TraceID, finding.SpanID, fmt.Sprint(finding.Points))
	}
	hash := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return fmt.Sprintf("risk-%x", hash[:8])
}

// WeightProfile 是可审计的评分权重集合。
type WeightProfile struct {
	Name    string                       `json:"name"`
	Weights map[model.BreakpointKind]int `json:"weights"`
}

// Profile 返回分析器当前使用的权重，避免调用方复制隐含常量。
func (a *Analyzer) Profile() WeightProfile {
	weights := make(map[model.BreakpointKind]int, len(a.weights))
	for kind, value := range a.weights {
		weights[kind] = value
	}
	return WeightProfile{Name: "default-trace-risk-v1", Weights: weights}
}

// WithWeight 返回使用指定单项权重的分析器副本。
func (a *Analyzer) WithWeight(kind model.BreakpointKind, points int) *Analyzer {
	copyWeights := make(map[model.BreakpointKind]int, len(a.weights)+1)
	for existing, value := range a.weights {
		copyWeights[existing] = value
	}
	if points < 0 {
		points = 0
	}
	copyWeights[kind] = points
	return &Analyzer{weights: copyWeights}
}

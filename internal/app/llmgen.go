package app

// llmgen.go：平台 BYOK 大模型的生成能力（材料摘要、AI 预评审）。
//
// 定位：这是**平台自身**的可选辅助能力，不改变「不做 Agent 编排与模型调用」的产品边界
// （product.md）——平台不替开发者与 Agent 对话，只用管理员配置的模型做格式化的文本生成。
// 安全与门禁语义：
//   - 生成的摘要只是展示元数据，不参与换版与门禁判定（同手写摘要）。
//   - 生成的 pre_review 是**材料**不是审批：不计入 approvals、不改变节点状态（不变量 19）。
//   - 模型未配置时统一返回 LLM_NOT_CONFIGURED（503），消息直指管理员配置入口。

import (
	"context"
	"fmt"
	"strings"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
)

// LLMGenerate 是大模型补全通道（依赖倒置：integration/llm 实现，server 组装层注入）。
// system / user 是已拼好的提示词；实现只负责出站与错误透出，不做业务判断。
type LLMGenerate func(ctx context.Context, rt LLMRuntime, system, user string) (string, error)

// llmPromptContentMaxRunes 是喂给模型的正文上限（超出截断，避免超长请求）。
const llmPromptContentMaxRunes = 12000

// llmSummarySystemPrompt 约束摘要输出形态：纯文本、单段、≤300 字。
const llmSummarySystemPrompt = `你是严谨的软件工程文档编辑。你的任务是为一份研发材料写一段摘要，供列表预览使用。
规则：
1. 只输出摘要正文，不要标题、不要列表符号、不要任何前后缀说明；
2. 用简洁的中文陈述「这份材料讲了什么、结论是什么」，不超过 300 字；
3. 不要编造材料中没有的信息；材料信息不足时如实概括已有内容。`

// llmPreReviewSystemPrompt 约束预评审报告的固定结构（与 docs/domain/skill.md 一致）。
const llmPreReviewSystemPrompt = `你是严谨的软件工程预评审助手。你的任务是**对照门禁要求逐项自查**，生成一份预评审自查报告。
规则：
1. 输出 Markdown，严格使用以下结构：
   # 预评审自查报告：<节点名>
   ## 总体结论
   ## 门禁材料逐项自查
   （Markdown 表格：| 要求 | 结论 | 证据 |；每行给出「满足 / 部分满足 / 缺失」结论与证据引用）
   ## 风险与待补项
   ## 建议评审关注点
2. 逐项对照给定的门禁材料要求；材料未提供时结论写「缺失」并说明缺什么，不得编造证据；
3. 这是**材料**不是审批：不要声称「已通过评审」，也不要替评审人下结论；
4. 结论要具体到可核对的事实（章节、字段、用例编号等），不写「总体没问题」式空话。`

// requireLLM 取当前生效的模型配置；未启用或要素不齐统一返回 LLM_NOT_CONFIGURED。
// 解密失败（密钥变更）已在 EffectiveLLM 里降级为「Key 未配置」，同样走该错误。
func (s *Service) requireLLM(ctx context.Context) (LLMRuntime, error) {
	rt, err := s.EffectiveLLM(ctx)
	if err != nil {
		return LLMRuntime{}, err
	}
	if err := ensureLLMReady(rt); err != nil {
		return LLMRuntime{}, err
	}
	return rt, nil
}

// ensureLLMReady 把「运行时是否可用」翻译为对外错误（纯函数，便于测试）。
func ensureLLMReady(rt LLMRuntime) error {
	if !rt.Ready() {
		return LLMNotConfigured()
	}
	return nil
}

// generate 调用注入的模型通道；未装配视为内部错误，上游失败包成 LLM_CALL_FAILED。
func (s *Service) generate(ctx context.Context, rt LLMRuntime, system, user string) (string, error) {
	if s.LLMGenerate == nil {
		return "", Internal(fmt.Errorf("大模型生成通道未装配"))
	}
	out, err := s.LLMGenerate(ctx, rt, system, user)
	if err != nil {
		return "", LLMCallFailed(err)
	}
	return out, nil
}

// truncateRunes 按字符截断（避免按字节切断多字节字符）。
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "\n…（内容过长，已截断）"
}

// GenerateArtifactSummary 生成材料摘要（AI 摘要按钮 / MCP generateSummary）。
//
// 入参 content 为调用方手上的正文；为空时回退到该节点同类型已生效材料的正文
// （外部 provider 无正文时直接报参数错误——摘要必须基于内容）。
// 生成结果按 ArtifactSummaryMaxRunes 归一化，与手写摘要走同一套上限。
func (s *Service) GenerateArtifactSummary(ctx context.Context, actor Actor,
	wtype workitem.Scope, workItemID, nodeID, kind, title, content string) (string, error) {
	if _, _, err := s.stepPermission(ctx, s.DB.Q(), actor, wtype, workItemID); err != nil {
		return "", err
	}
	rt, err := s.requireLLM(ctx)
	if err != nil {
		return "", err
	}
	li, err := s.loadInstance(ctx, s.DB.Q(), wtype, workItemID)
	if err != nil {
		return "", err
	}
	node, ok := li.Inst.Definition.Node(nodeID)
	if !ok {
		return "", Invalid("节点 %q 不存在", nodeID)
	}
	body := strings.TrimSpace(content)
	if body == "" {
		// 回退：使用该节点同类型已生效材料的正文。
		for _, a := range li.Inputs[nodeID].Artifacts {
			if (kind == "" || string(a.Kind) == kind) && strings.TrimSpace(a.Content) != "" {
				body, kind, title = a.Content, string(a.Kind), a.Title
				break
			}
		}
	}
	if body == "" {
		return "", Invalid("没有可用于生成摘要的正文：请在表单里填写内容，或先提交该节点的 inline 材料")
	}
	user := fmt.Sprintf("材料类型：%s\n材料标题：%s\n所属节点：%s\n\n----- 材料正文开始 -----\n%s\n----- 材料正文结束 -----",
		orDash(kind), orDash(title), node.Name, truncateRunes(body, llmPromptContentMaxRunes))
	out, err := s.generate(ctx, rt, llmSummarySystemPrompt, user)
	if err != nil {
		return "", err
	}
	// 模型偶尔会带引号或前缀：去掉首尾引号与空白后统一按上限归一化。
	summary, err := normalizeArtifactSummary(cleanModelText(out))
	if err != nil {
		// 超长不报错给调用方：截断到上限，避免一次生成就让整个提交失败。
		summary = truncateRunes(strings.TrimSpace(cleanModelText(out)), ArtifactSummaryMaxRunes)
		summary, _ = normalizeArtifactSummary(strings.TrimSpace(summary))
	}
	if summary == "" {
		return "", LLMCallFailed(fmt.Errorf("模型返回了空摘要"))
	}
	return summary, nil
}

// cleanModelText 去掉模型输出常见的包裹：首尾空白与成对引号、代码块围栏。
func cleanModelText(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```markdown")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	for _, pair := range [][2]string{{`"`, `"`}, {"“", "”"}, {"「", "」"}} {
		if strings.HasPrefix(s, pair[0]) && strings.HasSuffix(s, pair[1]) && len(s) > len(pair[0])+len(pair[1]) {
			s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, pair[0]), pair[1]))
		}
	}
	return s
}

func orDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "（未指定）"
	}
	return v
}

// preReviewContext 是拼预评审提示词所需的事实集合（全部来自服务端存储）。
type preReviewContext struct {
	WorkItemType  string // 任务 / 迭代
	WorkItemTitle string
	WorkItemNo    string
	Description   string
	NodeName      string
	Requirements  []workitem.ArtifactRequirement
	Artifacts     []workitem.ArtifactRef
}

// buildPreReviewPrompt 由事实拼出提示词（纯函数，便于测试）。
func buildPreReviewPrompt(c preReviewContext) string {
	var b strings.Builder
	fmt.Fprintf(&b, "工作项类型：%s\n", c.WorkItemType)
	if strings.TrimSpace(c.WorkItemNo) != "" {
		fmt.Fprintf(&b, "工作项：%s（%s）\n", c.WorkItemTitle, c.WorkItemNo)
	} else {
		fmt.Fprintf(&b, "工作项：%s\n", c.WorkItemTitle)
	}
	if strings.TrimSpace(c.Description) != "" {
		fmt.Fprintf(&b, "工作项描述：\n%s\n", truncateRunes(strings.TrimSpace(c.Description), 2000))
	}
	fmt.Fprintf(&b, "当前节点：%s\n\n", c.NodeName)

	b.WriteString("门禁材料要求：\n")
	if len(c.Requirements) == 0 {
		b.WriteString("- （该节点未声明材料要求）\n")
	} else {
		for _, r := range c.Requirements {
			note := "可选"
			if r.Required {
				note = "必需"
			}
			fmt.Fprintf(&b, "- %s（%s）\n", r.Kind, note)
		}
	}

	b.WriteString("\n节点已有材料：\n")
	if len(c.Artifacts) == 0 {
		b.WriteString("- （暂无材料）\n")
	} else {
		for _, a := range c.Artifacts {
			fmt.Fprintf(&b, "\n### %s（来源 %s）\n", a.Kind, a.Provider)
			if a.Title != "" {
				fmt.Fprintf(&b, "标题：%s\n", a.Title)
			}
			if a.URL != "" {
				fmt.Fprintf(&b, "链接：%s\n", a.URL)
			}
			if a.Summary != "" {
				fmt.Fprintf(&b, "已有摘要：%s\n", a.Summary)
			}
			if strings.TrimSpace(a.Content) != "" {
				fmt.Fprintf(&b, "正文：\n%s\n", truncateRunes(a.Content, llmPromptContentMaxRunes))
			} else if a.URL != "" {
				b.WriteString("正文：未提供（内容在外部系统，无法读取正文；请基于链接与摘要给出结论，并注明正文不可读）\n")
			}
		}
	}
	return b.String()
}

// GeneratePreReview 生成并挂接 AI 预评审报告（控制台按钮 / MCP 工具）。
//
// 行为：读取该节点门禁要求与已有材料 → 由平台 BYOK 模型生成 pre_review Markdown
// → 以 provider=inline 的 pre_review 材料挂到节点（复用 AttachArtifact，享有
// 绑定校验、快照固化、审计、分发与「替换已进入评审的材料会重置审批」的全部语义）。
// 返回值同时携带生成的正文，便于调用方直接展示。
func (s *Service) GeneratePreReview(ctx context.Context, actor Actor,
	wtype workitem.Scope, workItemID, nodeID string) (NodeOpResult, string, error) {
	if _, _, err := s.stepPermission(ctx, s.DB.Q(), actor, wtype, workItemID); err != nil {
		return NodeOpResult{}, "", err
	}
	rt, err := s.requireLLM(ctx)
	if err != nil {
		return NodeOpResult{}, "", err
	}
	c, err := s.preReviewContext(ctx, s.DB.Q(), wtype, workItemID, nodeID)
	if err != nil {
		return NodeOpResult{}, "", err
	}
	out, err := s.generate(ctx, rt, llmPreReviewSystemPrompt, buildPreReviewPrompt(c))
	if err != nil {
		return NodeOpResult{}, "", err
	}
	doc := strings.TrimSpace(out)
	if doc == "" {
		return NodeOpResult{}, "", LLMCallFailed(fmt.Errorf("模型返回了空报告"))
	}
	res, err := s.AttachArtifact(ctx, actor, wtype, workItemID, nodeID, ArtifactInput{
		Kind:     string(workitem.KindPreReview),
		Provider: string(workitem.ProviderInline),
		Title:    fmt.Sprintf("AI 预评审 · %s", c.NodeName),
		Content:  doc,
	})
	if err != nil {
		return NodeOpResult{}, doc, err
	}
	return res, doc, nil
}

// preReviewContext 读取拼提示词所需的事实（工作项、节点、门禁要求、材料）。
func (s *Service) preReviewContext(ctx context.Context, q store.Querier,
	wtype workitem.Scope, workItemID, nodeID string) (preReviewContext, error) {
	li, err := s.loadInstance(ctx, q, wtype, workItemID)
	if err != nil {
		return preReviewContext{}, err
	}
	node, ok := li.Inst.Definition.Node(nodeID)
	if !ok {
		return preReviewContext{}, Invalid("节点 %q 不存在", nodeID)
	}
	c := preReviewContext{NodeName: node.Name, Artifacts: li.Inputs[nodeID].Artifacts}
	if node.Gate != nil {
		c.Requirements = node.Gate.Artifacts
	}
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, workItemID)
		if err != nil {
			return c, wrapNotFound(err, "任务不存在或不可见")
		}
		c.WorkItemType, c.WorkItemTitle, c.WorkItemNo = "任务", t.Title, t.Number
		c.Description = t.Description
	case workitem.ScopeIteration:
		it, err := store.IterationByID(ctx, q, workItemID)
		if err != nil {
			return c, wrapNotFound(err, "迭代不存在或不可见")
		}
		c.WorkItemType, c.WorkItemTitle, c.WorkItemNo = "迭代", it.Name, it.Number
		c.Description = it.Goal
	}
	return c, nil
}

// applyGeneratedSummaries 为缺少摘要的材料生成摘要（提交前的批处理）。
// 只在调用方要求且模型可用时执行；任一条生成失败不阻断提交（降级为空摘要并记日志），
// 保证「AI 不可用不该让人提交不了材料」。
func (s *Service) applyGeneratedSummaries(ctx context.Context, actor Actor,
	wtype workitem.Scope, workItemID, nodeID string, artifacts []ArtifactInput) []ArtifactInput {
	if s.LLMGenerate == nil {
		return artifacts
	}
	if _, err := s.requireLLM(ctx); err != nil {
		s.Log.Warn("跳过 AI 摘要生成：平台大模型未配置", "error", err)
		return artifacts
	}
	out := make([]ArtifactInput, len(artifacts))
	copy(out, artifacts)
	for i := range out {
		if strings.TrimSpace(out[i].Summary) != "" || strings.TrimSpace(out[i].Content) == "" {
			continue // 已有摘要（本地 Agent 生成）或非 inline 正文：不覆盖、不生成
		}
		summary, err := s.GenerateArtifactSummary(ctx, actor, wtype, workItemID, nodeID,
			out[i].Kind, out[i].Title, out[i].Content)
		if err != nil {
			s.Log.Warn("AI 摘要生成失败，按无摘要提交",
				"kind", out[i].Kind, "error", err)
			continue
		}
		out[i].Summary = summary
	}
	return out
}

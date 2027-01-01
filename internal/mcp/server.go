// Package mcp 是编码 Agent 接入平台的唯一入口：streamable HTTP + PAT 鉴权。
// 工具只做协议转换——参数校验在领域层，业务规则不得写在这里（AGENT.md 红线 3）。
// 错误统一为 {"error":{"code","message","details"}} 包络，作为工具结果文本返回
// （MCP 协议内业务错误经 CallToolResult.IsError 承载；传输层 401 由鉴权中间件负责）。
package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/auth"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

// Deps 是 MCP 网关依赖。
type Deps struct {
	Logger *slog.Logger
	Svc    func() app.API
}

// NewHandler 组装 MCP streamable HTTP handler（stateless：每请求独立会话，PAT 每次校验）。
// 工具集编译期静态注册、运行期不变，故不声明 tools.listChanged：
// 2026-07-28 协议下客户端据此不开 subscriptions/listen 长连接，避免 SSE 长流超时。
func NewHandler(d Deps) http.Handler {
	s := mcp.NewServer(&mcp.Implementation{Name: "chalkline", Version: "m1"}, &mcp.ServerOptions{
		Capabilities: &mcp.ServerCapabilities{
			Logging: &mcp.LoggingCapabilities{},
			Tools:   &mcp.ToolCapabilities{ListChanged: false},
		},
	})
	registerTools(s, d)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s },
		&mcp.StreamableHTTPOptions{Stateless: true})
}

// ---- 公共小件 ----

func (d Deps) svc(ctx context.Context) (app.API, app.Actor, error) {
	actor, ok := auth.ActorFrom(ctx)
	if !ok {
		return nil, app.Actor{}, app.Unauthorized("MCP 请求未通过 PAT 鉴权")
	}
	svc := d.Svc()
	if svc == nil {
		return nil, app.Actor{}, &app.Error{Status: http.StatusServiceUnavailable,
			Code: "SERVICE_UNAVAILABLE", Message: "服务尚未就绪"}
	}
	return svc, actor, nil
}

// appErrResult 把 app 错误转为统一包络文本的工具错误结果（IsError=true）。
// 除 code/message/details 外，可选 hint（可直接转述给人）与 docs（仓库文档锚点）同步输出。
func appErrResult(err error) *mcp.CallToolResult {
	aerr := app.AsError(err)
	errBody := map[string]any{"code": aerr.Code, "message": aerr.Message}
	if aerr.Hint != "" {
		errBody["hint"] = aerr.Hint
	}
	if details := aerr.GetDetails(); len(details) > 0 {
		errBody["details"] = details
	}
	if aerr.Docs != "" {
		errBody["docs"] = aerr.Docs
	}
	body, _ := json.Marshal(map[string]any{"error": errBody})
	res := &mcp.CallToolResult{}
	res.Content = []mcp.Content{&mcp.TextContent{Text: string(body)}}
	res.SetError(err) // IsError=true；Content 已填充则保留
	return res
}

// fail 快捷返回鉴权/服务错误结果。
func fail(err error) (*mcp.CallToolResult, any, error) { return appErrResult(err), nil, nil }

// ---- 工具入参 DTO（json tag 即 MCP 输入 schema 属性名）----

type workItemRef struct {
	WorkItemType string `json:"workItemType"` // task | iteration
	WorkItemID   string `json:"workItemId"`
}

func (r workItemRef) scope() (workitem.Scope, error) {
	switch r.WorkItemType {
	case "task":
		return workitem.ScopeTask, nil
	case "iteration":
		return workitem.ScopeIteration, nil
	}
	return "", app.Invalid("workItemType %q 非法，应为 task / iteration", r.WorkItemType)
}

type artifactArg struct {
	Kind       string `json:"kind"`
	Provider   string `json:"provider"`
	URL        string `json:"url,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	Content    string `json:"content,omitempty"`
}

func (a artifactArg) toInput() app.ArtifactInput {
	return app.ArtifactInput{Kind: a.Kind, Provider: a.Provider, URL: a.URL,
		ExternalID: a.ExternalID, Title: a.Title, Summary: a.Summary, Content: a.Content}
}

// memberAssignmentArg 是迭代/任务成员整组替换入参行。
type memberAssignmentArg struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

func toMemberAssignments(in []memberAssignmentArg) []app.MemberAssignment {
	out := make([]app.MemberAssignment, 0, len(in))
	for _, m := range in {
		out = append(out, app.MemberAssignment{UserID: m.UserID, Role: m.Role})
	}
	return out
}

// providerBindingArg 是迭代级 provider 绑定入参（成果物 / 流程记录 / 代码库）。
type providerBindingArg struct {
	Category     string `json:"category"` // artifact | process | code
	Provider     string `json:"provider"` // inline | outline | git | svn | redmine
	BaseURL      string `json:"baseUrl,omitempty"`
	Target       string `json:"target,omitempty"`
	DirTemplate  string `json:"dirTemplate,omitempty"`
	Branch       string `json:"branch,omitempty"`
	AuthType     string `json:"authType,omitempty"`     // '' | token | basic
	AuthUsername string `json:"authUsername,omitempty"` // basic 认证用户名
	// AuthSecret 只写不读：留空 = 保持库内已有凭据。
	AuthSecret string `json:"authSecret,omitempty"`
}

func toProviderBindingInputs(in []providerBindingArg) []app.IterationProviderInput {
	out := make([]app.IterationProviderInput, 0, len(in))
	for _, p := range in {
		out = append(out, app.IterationProviderInput{
			Category: p.Category, Provider: p.Provider, BaseURL: p.BaseURL,
			Target: p.Target, DirTemplate: p.DirTemplate, Branch: p.Branch,
			AuthType: p.AuthType, AuthUsername: p.AuthUsername, AuthSecret: p.AuthSecret,
		})
	}
	return out
}

// ---- 读工具 ----

func registerTools(s *mcp.Server, d Deps) {
	d.registerReadTools(s)
	d.registerWriteTools(s)
}

func (d Deps) registerReadTools(s *mcp.Server) {
	mcp.AddTool[struct{}, any](s, &mcp.Tool{
		Name:        "chalkline_whoami",
		Description: "当前身份、全局角色与可见产品。轮询起点之一。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.Whoami(ctx, actor)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		Q      string `json:"q,omitempty"`
		Status string `json:"status,omitempty"`
		Limit  int    `json:"limit,omitempty"`
		Offset int    `json:"offset,omitempty"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_list_products",
		Description: "列出你有权访问的产品（成员关系过滤；admin 全量），支持搜索与分页。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Q      string `json:"q,omitempty"`
		Status string `json:"status,omitempty"`
		Limit  int    `json:"limit,omitempty"`
		Offset int    `json:"offset,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ListProducts(ctx, actor, app.ProductListQuery{
			Q: in.Q, Status: in.Status, Limit: in.Limit, Offset: in.Offset,
		})
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		ProductID string `json:"productId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_get_product",
		Description: "产品详情：模块树、成员、产品文档、默认工作流。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID string `json:"productId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.GetProduct(ctx, actor, in.ProductID)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		IterationID string `json:"iterationId"`
		detailArg
	}, any](s, &mcp.Tool{
		Name: "chalkline_get_iteration",
		Description: "迭代详情：当前节点、provider 绑定、材料清单（含 inline 正文与快照）与审批时间线（含驳回理由 comment）。" +
			"修订被驳回的材料时先用它读上一版正文与驳回原因，不必让人转述。" +
			"detail=summary（默认）只回节点/工作流摘要/下一步；detail=full 返回全量材料与审批历史（仅控制台/排障用，Agent 默认不要用）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		IterationID string `json:"iterationId"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		out, err := svc.GetIteration(ctx, actor, in.IterationID)
		if err != nil {
			return fail(err)
		}
		return nil, d.iterationDetailOut(ctx, svc, actor, detail, out), nil
	})

	mcp.AddTool[struct {
		IterationID string  `json:"iterationId"`
		Name        *string `json:"name,omitempty"`
		Goal        *string `json:"goal,omitempty"`
		StartsOn    *string `json:"startsOn,omitempty"`
		EndsOn      *string `json:"endsOn,omitempty"`
	}, any](s, &mcp.Tool{
		Name: "chalkline_update_iteration",
		Description: "修改迭代基本信息：名称、目标（简介）、计划日期；编号与生命周期模板（工作流指定）不可改，" +
			"未传字段保持原值。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		IterationID string  `json:"iterationId"`
		Name        *string `json:"name,omitempty"`
		Goal        *string `json:"goal,omitempty"`
		StartsOn    *string `json:"startsOn,omitempty"`
		EndsOn      *string `json:"endsOn,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		upd := app.IterationUpdateInput{Name: in.Name, Goal: in.Goal}
		if in.StartsOn != nil {
			t, err := parseDate(*in.StartsOn)
			if err != nil {
				return fail(err)
			}
			upd.StartsOn = &t
		}
		if in.EndsOn != nil {
			t, err := parseDate(*in.EndsOn)
			if err != nil {
				return fail(err)
			}
			upd.EndsOn = &t
		}
		out, err := svc.UpdateIteration(ctx, actor, in.IterationID, upd)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		workItemRef
		NodeID string `json:"nodeId"`
		Kind   string `json:"kind,omitempty"`
		detailArg
	}, any](s, &mcp.Tool{
		Name: "chalkline_get_artifact",
		Description: "读取某节点当前生效的材料：inline 返回正文，git/outline 等返回 URL 与提交时快照。" +
			"省略 kind 时返回该节点的全部材料。detail 默认 full（读正文）；detail=summary 只回引用元数据、不含正文与快照。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		NodeID string `json:"nodeId"`
		Kind   string `json:"kind,omitempty"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolveDefault(detailFull)
		if err != nil {
			return fail(err)
		}
		out, err := svc.GetArtifact(ctx, actor, scope, in.WorkItemID, in.NodeID, in.Kind)
		if err != nil {
			return fail(err)
		}
		return nil, artifactOut(out, detail), nil
	})

	mcp.AddTool[struct {
		ProductID string `json:"productId"`
		Status    string `json:"status,omitempty"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_list_iterations",
		Description: "迭代列表，可按产品与状态过滤。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID string `json:"productId"`
		Status    string `json:"status,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		var status *planning.IterationStatus
		if in.Status != "" {
			st := planning.IterationStatus(in.Status)
			if !st.Terminal() && st != planning.IterationPlanned && st != planning.IterationActive {
				return fail(app.Invalid("状态 %q 非法", in.Status))
			}
			status = &st
		}
		out, err := svc.ListIterations(ctx, actor, in.ProductID, status)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		ProductID   string `json:"productId,omitempty"`
		IterationID string `json:"iterationId,omitempty"`
		AssigneeID  string `json:"assigneeId,omitempty"`
		ModuleID    string `json:"moduleId,omitempty"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_list_tasks",
		Description: "任务列表，可按迭代、模块、负责人、产品过滤（至少一项）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID   string `json:"productId,omitempty"`
		IterationID string `json:"iterationId,omitempty"`
		AssigneeID  string `json:"assigneeId,omitempty"`
		ModuleID    string `json:"moduleId,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ListTasks(ctx, actor, app.TaskFilter{
			ProductID: in.ProductID, IterationID: in.IterationID,
			AssigneeID: in.AssigneeID, ModuleID: in.ModuleID,
		})
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		TaskID string `json:"taskId"`
		detailArg
	}, any](s, &mcp.Tool{
		Name: "chalkline_get_task",
		Description: "任务详情：子树、关联模块、工作流节点状态、材料与审批。" +
			"detail=summary（默认）只回任务基础字段/工作流摘要/下一步；detail=full 返回全量节点、材料正文与审批历史（仅控制台/排障用，Agent 默认不要用）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID string `json:"taskId"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		out, err := svc.GetTask(ctx, actor, in.TaskID)
		if err != nil {
			return fail(err)
		}
		return nil, d.taskDetailOut(ctx, svc, actor, detail, out), nil
	})

	mcp.AddTool[workItemRef, any](s, &mcp.Tool{
		Name:        "chalkline_get_next_action",
		Description: "当前工作项下一步与阻塞原因。并行分支返回多节点；blocked 时按 blockers 逐条处理，不得跳过。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in workItemRef) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		out, err := svc.GetNextAction(ctx, actor, scope, in.WorkItemID)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		WorkflowID string `json:"workflowId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_get_workflow",
		Description: "模板定义 + 说明。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		WorkflowID string `json:"workflowId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.GetWorkflow(ctx, actor, in.WorkflowID)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		Scope string `json:"scope,omitempty"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_list_workflows",
		Description: "可用模板列表（按 scope 过滤，含内置模板）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Scope string `json:"scope,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		var scope *workitem.Scope
		if in.Scope != "" {
			sc := workitem.Scope(in.Scope)
			if !sc.Valid() {
				return fail(app.Invalid("scope %q 非法", in.Scope))
			}
			scope = &sc
		}
		out, err := svc.ListWorkflows(ctx, actor, scope)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct{}, any](s, &mcp.Tool{
		Name:        "chalkline_get_pending_reviews",
		Description: "我是评审人、待我确认的门禁清单。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ListPendingReviews(ctx, actor)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		ProductID string `json:"productId,omitempty"`
		Scope     string `json:"scope,omitempty"`
		Status    string `json:"status,omitempty"`
	}, any](s, &mcp.Tool{
		Name: "chalkline_list_my_work_items",
		Description: "我提交/我负责/待我审批/我参与的工作项聚合：含我提交过材料、等待评审的迭代与任务，以及我负责、未终结的任务。" +
			"productId 可省略（按可见产品聚合）；scope=iteration/task/all（默认 all）；status=open/all（默认 open，只返回未终结）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID string `json:"productId,omitempty"`
		Scope     string `json:"scope,omitempty"`
		Status    string `json:"status,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ListMyWorkItems(ctx, actor, app.MyWorkItemsQuery{
			ProductID: in.ProductID, Scope: in.Scope, Status: in.Status,
		})
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		ProductID string `json:"productId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_list_product_members",
		Description: "产品成员与各自的产品角色（owner / member / guest）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID string `json:"productId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ListMembers(ctx, actor, in.ProductID)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		IterationID string `json:"iterationId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_list_iteration_members",
		Description: "迭代成员与角色（pm / tm / dev / test / watcher——tm 测试经理与 PM 同管理权；跟踪者为访客只读）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		IterationID string `json:"iterationId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ListIterationMembers(ctx, actor, in.IterationID)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		TaskID string `json:"taskId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_list_task_members",
		Description: "任务成员与角色（member / watcher——跟踪者为访客只读）；负责人单独列示，不在 members 中。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID string `json:"taskId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ListTaskMembers(ctx, actor, in.TaskID)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})
}

// ---- 写工具 ----

func (d Deps) registerWriteTools(s *mcp.Server) {
	mcp.AddTool[struct {
		ProductID  string                `json:"productId"`
		Name       string                `json:"name"`
		Goal       string                `json:"goal,omitempty"`
		StartsOn   string                `json:"startsOn"`
		EndsOn     string                `json:"endsOn"`
		WorkflowID string                `json:"workflowId,omitempty"`
		Providers  []providerBindingArg  `json:"providers"`
		Members    []memberAssignmentArg `json:"members,omitempty"`
	}, any](s, &mcp.Tool{
		Name: "chalkline_create_iteration",
		Description: "建迭代（一条新生命周期），返回服务端分配的 <key>-IT<n> 编号并实例化生命周期工作流。" +
			"必须携带 providers：成果物 provider 必选且唯一（inline/outline/git/svn），流程记录（redmine）可选，代码库（git/svn）可选可多个。" +
			"可选 members 指定迭代成员（pm / tm / dev / test / watcher；tm 测试经理与 PM 同管理权，watcher 为跟踪者只读），未指定 PM 时创建人自动补为 PM。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID  string                `json:"productId"`
		Name       string                `json:"name"`
		Goal       string                `json:"goal,omitempty"`
		StartsOn   string                `json:"startsOn"`
		EndsOn     string                `json:"endsOn"`
		WorkflowID string                `json:"workflowId,omitempty"`
		Providers  []providerBindingArg  `json:"providers"`
		Members    []memberAssignmentArg `json:"members,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		starts, err := parseDate(in.StartsOn)
		if err != nil {
			return fail(err)
		}
		ends, err := parseDate(in.EndsOn)
		if err != nil {
			return fail(err)
		}
		out, err := svc.CreateIteration(ctx, actor, in.ProductID, app.CreateIterationInput{
			Name: in.Name, Goal: in.Goal, StartsOn: starts, EndsOn: ends, WorkflowID: in.WorkflowID,
			Providers: toProviderBindingInputs(in.Providers),
			Members:   toMemberAssignments(in.Members),
		})
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		IterationID string                `json:"iterationId"`
		Members     []memberAssignmentArg `json:"members"`
	}, any](s, &mcp.Tool{
		Name: "chalkline_set_iteration_members",
		Description: "整组替换迭代成员：角色为 pm / tm / dev / test / watcher（tm 测试经理与 PM 同管理权；跟踪者，访客只读）；" +
			"至少保留一位 PM，成员须已是产品成员。需产品 owner / pm / 迭代 PM / admin。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		IterationID string                `json:"iterationId"`
		Members     []memberAssignmentArg `json:"members"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.SetIterationMembers(ctx, actor, in.IterationID, toMemberAssignments(in.Members))
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		TaskID  string                `json:"taskId"`
		Members []memberAssignmentArg `json:"members"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_set_task_members",
		Description: "整组替换任务成员：角色为 member（协作）/ watcher（跟踪者，访客只读）；成员须已是产品成员且属于任务所属迭代，负责人不能作为成员列在 members 中。需任务负责人 / 产品 owner / pm / 迭代 PM / admin。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID  string                `json:"taskId"`
		Members []memberAssignmentArg `json:"members"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.SetTaskMembers(ctx, actor, in.TaskID, toMemberAssignments(in.Members))
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		IterationID string `json:"iterationId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_get_iteration_providers",
		Description: "读取迭代的 provider 绑定（成果物 / 流程记录 / 代码库）与冻结状态；locked=true 表示已提交成果物，不可再改。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		IterationID string `json:"iterationId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.GetIterationProviders(ctx, actor, in.IterationID)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		IterationID string               `json:"iterationId"`
		Providers   []providerBindingArg `json:"providers"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_set_iteration_providers",
		Description: "整组替换迭代 provider 绑定：仅在迭代初始化阶段（未提交成果物、未终结）可调用，已冻结返回 409 PROVIDERS_LOCKED。凭据字段 authSecret 只写不读，留空表示保持已有凭据。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		IterationID string               `json:"iterationId"`
		Providers   []providerBindingArg `json:"providers"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.SetIterationProviders(ctx, actor, in.IterationID,
			toProviderBindingInputs(in.Providers))
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		IterationID  string `json:"iterationId"`
		ProviderID   string `json:"providerId"`
		AuthType     string `json:"authType"`               // token | basic | 空串清除
		AuthUsername string `json:"authUsername,omitempty"` // basic 认证用户名
		AuthSecret   string `json:"authSecret,omitempty"`   // 留空 = 保持库内已有凭据
	}, any](s, &mcp.Tool{
		Name: "chalkline_set_iteration_provider_credential",
		Description: "轮换迭代 provider 的写权限凭据（token 或用户名密码）。不受绑定冻结限制，" +
			"公司定期更换 Key 时使用；凭据加密落库、永不回显，authSecret 留空表示保持原值。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		IterationID  string `json:"iterationId"`
		ProviderID   string `json:"providerId"`
		AuthType     string `json:"authType"`
		AuthUsername string `json:"authUsername,omitempty"`
		AuthSecret   string `json:"authSecret,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.SetIterationProviderCredential(ctx, actor, in.IterationID, in.ProviderID,
			app.ProviderCredentialInput{
				AuthType: in.AuthType, AuthUsername: in.AuthUsername, AuthSecret: in.AuthSecret,
			})
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[taskCreateArg, any](s, &mcp.Tool{
		Name:        "chalkline_create_task",
		Description: "建任务（parentTaskId 非空即拆解）：编号由服务端分配并返回；不传 draft 时只能在迭代当前阶段 allows_task_kinds 白名单包含该类型的节点调用；draft=true 任意阶段可建草稿（不占编号、无工作流实例，须在允许节点经 chalkline_promote_task 转正）；bug 只能作为一级任务。可选 memberIds 须为所属迭代成员（初始角色 member）；assigneeId 不重复列为成员。可选 iterationNodeId 指定归属的迭代生命周期节点（须属本迭代流程节点；默认空 = 未归属，未归属任务不阻塞任何节点）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in taskCreateArg) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		input, err := in.toInput()
		if err != nil {
			return fail(err)
		}
		out, err := svc.CreateTask(ctx, actor, input)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		TaskID   string          `json:"taskId"`
		Children []taskCreateArg `json:"children"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_decompose_task",
		Description: "批量拆解为子任务，返回 <parent>.m 形式的编号；子任务继承父任务模板与模块；bug 任务不可拆解；草稿父任务拆出的子任务一律是草稿（父转正时整树转正）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID   string          `json:"taskId"`
		Children []taskCreateArg `json:"children"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		children := make([]app.CreateTaskInput, 0, len(in.Children))
		for _, c := range in.Children {
			ci, err := c.toInput()
			if err != nil {
				return fail(err)
			}
			ci.ParentTaskID = in.TaskID
			children = append(children, ci)
		}
		out, err := svc.DecomposeTask(ctx, actor, in.TaskID, children)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		TaskID string `json:"taskId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_promote_task",
		Description: "草稿转正：对草稿链顶端的草稿调用，整棵草稿子树一并转正；当前迭代节点必须允许子树内出现的每种任务类型（否则 409 STAGE_NOT_ALLOW_TASK）；转正即取号、实例化任务流、建票，此后任务不可删除，终止只能走中止流程。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID string `json:"taskId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.PromoteTask(ctx, actor, in.TaskID)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{"items": out}, nil
	})

	mcp.AddTool[struct {
		TaskID string `json:"taskId"`
		Reason string `json:"reason"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_request_task_cancel",
		Description: "发起任务中止请求（正式任务不可删除，中止是唯一终止出口）：理由必填；任务负责人 / owner / pm / admin 可发起；同一任务同时至多一条待审批请求（409 CANCEL_REQUEST_PENDING）；草稿任务请直接删除。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID string `json:"taskId"`
		Reason string `json:"reason"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.RequestTaskCancel(ctx, actor, in.TaskID, in.Reason)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		TaskID   string `json:"taskId"`
		Decision string `json:"decision"`
		Comment  string `json:"comment,omitempty"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_review_task_cancel",
		Description: "审批中止请求（产品 owner / 持 pm 的成员 / admin）：approve 经引擎置位实例级中止，任务转为 cancelled 终态（历史与留痕保留）；reject 必填理由，发起人可修正后重新发起。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID   string `json:"taskId"`
		Decision string `json:"decision"`
		Comment  string `json:"comment,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.ReviewTaskCancel(ctx, actor, in.TaskID, app.TaskCancelReviewInput{
			Decision: in.Decision, Comment: in.Comment,
		})
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		TaskID      string  `json:"taskId"`
		Title       *string `json:"title,omitempty"`
		Description *string `json:"description,omitempty"`
		AssigneeID  *string `json:"assigneeId,omitempty"`
		Priority    *string `json:"priority,omitempty"`
		// IterationNodeID：未传不改；空串清空为未归属；非空须是本迭代流程节点。
		IterationNodeID *string `json:"iterationNodeId,omitempty"`
		// StartsOn / EndsOn：只传一端时另一端沿用现值；空串 = 清空该日期。
		StartsOn *string `json:"startsOn,omitempty"`
		EndsOn   *string `json:"endsOn,omitempty"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_update_task",
		Description: "修改任务字段：标题、描述、优先级、负责人、归属迭代节点（iterationNodeId，空串清空为未归属）、计划起止日期（startsOn / endsOn，YYYY-MM-DD，空串清空）。未传字段保持原值；编号、父子、所属迭代不可改。负责人变更时原负责人自动转为任务成员，新负责人若原为成员 / 跟踪者自动移出成员。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID          string  `json:"taskId"`
		Title           *string `json:"title,omitempty"`
		Description     *string `json:"description,omitempty"`
		AssigneeID      *string `json:"assigneeId,omitempty"`
		Priority        *string `json:"priority,omitempty"`
		IterationNodeID *string `json:"iterationNodeId,omitempty"`
		StartsOn        *string `json:"startsOn,omitempty"`
		EndsOn          *string `json:"endsOn,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		upd := app.TaskUpdateInput{
			Title: in.Title, Description: in.Description, AssigneeID: in.AssigneeID,
			IterationNodeID: in.IterationNodeID,
		}
		if in.Priority != nil {
			p := planning.Priority(*in.Priority)
			if !p.Valid() {
				return fail(app.Invalid("优先级 %q 非法", *in.Priority))
			}
			upd.Priority = &p
		}
		if t, set, err := parseOptionalDate(in.StartsOn); err != nil {
			return fail(err)
		} else if set {
			upd.StartsOn = t
		}
		if t, set, err := parseOptionalDate(in.EndsOn); err != nil {
			return fail(err)
		} else if set {
			upd.EndsOn = t
		}
		out, err := svc.UpdateTask(ctx, actor, in.TaskID, upd)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		TaskID     string `json:"taskId"`
		AssigneeID string `json:"assigneeId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_assign_task",
		Description: "指派负责人（唯一负责人；空串表示待认领）。原负责人自动转为任务成员，新负责人若原为成员 / 跟踪者自动移出成员。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID     string `json:"taskId"`
		AssigneeID string `json:"assigneeId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		assignee := in.AssigneeID
		out, err := svc.UpdateTask(ctx, actor, in.TaskID, app.TaskUpdateInput{AssigneeID: &assignee})
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		TaskID   string `json:"taskId"`
		ModuleID string `json:"moduleId"`
		Add      bool   `json:"add"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_link_module",
		Description: "增删任务与模块的关联（模块必须与任务同产品）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		TaskID   string `json:"taskId"`
		ModuleID string `json:"moduleId"`
		Add      bool   `json:"add"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		if err := svc.LinkModule(ctx, actor, in.TaskID, in.ModuleID, in.Add); err != nil {
			return fail(err)
		}
		return nil, map[string]string{"status": "ok"}, nil
	})

	mcp.AddTool[struct {
		ProductID   string   `json:"productId"`
		ParentID    string   `json:"parentId,omitempty"`
		Name        string   `json:"name"`
		SortOrder   int      `json:"sortOrder,omitempty"`
		Description string   `json:"description"`
		TechStack   []string `json:"techStack,omitempty"`
		OwnerID     string   `json:"ownerId,omitempty"`
		Developers  []string `json:"developers,omitempty"`
		Testers     []string `json:"testers,omitempty"`
	}, any](s, &mcp.Tool{
		Name: "chalkline_create_module",
		Description: "在产品下新建模块（可指定父模块形成子树）。需产品成员身份并持 pm，或产品 owner / admin；" +
			"同级模块名唯一，超过最大深度报错。基本信息（简介/技术栈/责任人）可随后用 update_module 调整。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID   string   `json:"productId"`
		ParentID    string   `json:"parentId,omitempty"`
		Name        string   `json:"name"`
		SortOrder   int      `json:"sortOrder,omitempty"`
		Description string   `json:"description"`
		TechStack   []string `json:"techStack,omitempty"`
		OwnerID     string   `json:"ownerId,omitempty"`
		Developers  []string `json:"developers,omitempty"`
		Testers     []string `json:"testers,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.CreateModule(ctx, actor, in.ProductID, in.ParentID, in.Name, in.SortOrder, app.ModuleInfoInput{
			Description: in.Description, TechStack: in.TechStack, OwnerID: in.OwnerID,
			Developers: in.Developers, Testers: in.Testers,
		})
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		ProductID   string   `json:"productId"`
		ModuleID    string   `json:"moduleId"`
		Description string   `json:"description"`
		TechStack   []string `json:"techStack,omitempty"`
		OwnerID     string   `json:"ownerId,omitempty"`
		Developers  []string `json:"developers,omitempty"`
		Testers     []string `json:"testers,omitempty"`
	}, any](s, &mcp.Tool{
		Name: "chalkline_update_module",
		Description: "更新模块基本信息：功能简介、技术栈标签、主要责任人、开发者、测试者。" +
			"整组替换语义——未传的字段按清空处理，需先读取现有值再整体提交。" +
			"不改名、不移动子树（改名/移动在控制台操作）。需产品成员身份并持 pm，或产品 owner / admin。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID   string   `json:"productId"`
		ModuleID    string   `json:"moduleId"`
		Description string   `json:"description"`
		TechStack   []string `json:"techStack,omitempty"`
		OwnerID     string   `json:"ownerId,omitempty"`
		Developers  []string `json:"developers,omitempty"`
		Testers     []string `json:"testers,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		out, err := svc.UpdateModule(ctx, actor, in.ProductID, in.ModuleID, app.UpdateModuleInput{
			Info: &app.ModuleInfoInput{
				Description: in.Description, TechStack: in.TechStack, OwnerID: in.OwnerID,
				Developers: in.Developers, Testers: in.Testers,
			},
		})
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		workItemRef
		NodeID          string `json:"nodeId"`
		ExpectedVersion int64  `json:"expectedVersion,omitempty"`
		detailArg
	}, any](s, &mcp.Tool{
		Name:        "chalkline_start_step",
		Description: "开始当前可执行节点（ready → in_progress）。detail 默认 summary（node/gate/nextActions），detail=full 返回完整实例。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		NodeID          string `json:"nodeId"`
		ExpectedVersion int64  `json:"expectedVersion,omitempty"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		out, err := svc.StartStep(ctx, actor, scope, in.WorkItemID, in.NodeID, in.ExpectedVersion)
		if err != nil {
			return fail(err)
		}
		return nil, d.nodeOpOut(ctx, svc, actor, scope, in.WorkItemID, detail, out), nil
	})

	mcp.AddTool[struct {
		workItemRef
		NodeID          string        `json:"nodeId"`
		Artifacts       []artifactArg `json:"artifacts"`
		Note            string        `json:"note,omitempty"`
		ExpectedVersion int64         `json:"expectedVersion,omitempty"`
		// GenerateSummary 为 true 时，对未带 summary 的 inline 材料用平台 BYOK 模型生成摘要；
		// 本地 Agent 已生成摘要时直接放在各材料的 summary 里（不会被覆盖）。
		GenerateSummary bool `json:"generateSummary,omitempty"`
		detailArg
	}, any](s, &mcp.Tool{
		Name:        "chalkline_submit_step",
		Description: "提交节点，推进节点状态并携带材料与说明；缺材料 422、门禁不足进入 awaiting_review。单份型材料按 kind 覆盖（实质替换会作废该节点既有审批，返回 approvalsReset/resetScope），台账型追加、不作废审批。重复提交同节点返回当前状态（幂等）。generateSummary=true 时由平台大模型为未带 summary 的 inline 材料生成摘要。detail 默认 summary（node/gate/nextActions），detail=full 返回完整实例。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		NodeID          string        `json:"nodeId"`
		Artifacts       []artifactArg `json:"artifacts"`
		Note            string        `json:"note,omitempty"`
		ExpectedVersion int64         `json:"expectedVersion,omitempty"`
		GenerateSummary bool          `json:"generateSummary,omitempty"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		artifacts := make([]app.ArtifactInput, 0, len(in.Artifacts))
		for _, a := range in.Artifacts {
			artifacts = append(artifacts, a.toInput())
		}
		out, err := svc.SubmitStep(ctx, actor, scope, in.WorkItemID, in.NodeID, in.ExpectedVersion,
			artifacts, in.Note, in.GenerateSummary)
		if err != nil {
			return fail(err)
		}
		return nil, d.nodeOpOut(ctx, svc, actor, scope, in.WorkItemID, detail, out), nil
	})

	mcp.AddTool[struct {
		workItemRef
		NodeID   string      `json:"nodeId"`
		Artifact artifactArg `json:"artifact"`
		detailArg
	}, any](s, &mcp.Tool{
		Name:        "chalkline_attach_artifact",
		Description: "挂接材料引用：provider + url/externalId，或 inline 内容。只改材料集合、不推进节点状态；单份型同 kind 覆盖，或 awaiting_review 下补挂新单份类型会作废该节点既有审批（返回 approvalsReset/resetScope），台账型只追加、不作废审批。detail 默认 summary（node/gate/nextActions），detail=full 返回完整实例。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		NodeID   string      `json:"nodeId"`
		Artifact artifactArg `json:"artifact"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		out, err := svc.AttachArtifact(ctx, actor, scope, in.WorkItemID, in.NodeID, in.Artifact.toInput())
		if err != nil {
			return fail(err)
		}
		return nil, d.nodeOpOut(ctx, svc, actor, scope, in.WorkItemID, detail, out), nil
	})

	mcp.AddTool[struct {
		workItemRef
		ArtifactID string      `json:"artifactId"`
		Artifact   artifactArg `json:"artifact"`
		detailArg
	}, any](s, &mcp.Tool{
		Name:        "chalkline_update_artifact",
		Description: "修改一份当前生效材料（保留 id / 作者 / 序号）。单份型仅节点尚未通过审批且尚无审批记录时允许，轮内改写原地覆盖、不归档旧版；修改人限材料作者、产品 owner 或 admin。台账型文档不参与评审轮次，可随时修改。kind 不可改，仅改摘要不换版。detail 默认 summary（node/gate/nextActions），detail=full 返回完整实例。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		ArtifactID string      `json:"artifactId"`
		Artifact   artifactArg `json:"artifact"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		out, err := svc.UpdateArtifact(ctx, actor, scope, in.WorkItemID, in.ArtifactID, in.Artifact.toInput())
		if err != nil {
			return fail(err)
		}
		return nil, d.nodeOpOut(ctx, svc, actor, scope, in.WorkItemID, detail, out), nil
	})

	mcp.AddTool[struct {
		workItemRef
		ArtifactID string `json:"artifactId"`
		detailArg
	}, any](s, &mcp.Tool{
		Name:        "chalkline_copy_artifact",
		Description: "拷贝一份归档材料（artifactId 取自 get_task / get_iteration 的 artifactHistory）为当前轮次的新材料；仅被驳回（rejected）的节点允许。拷贝后作者为操作者，可继续用 chalkline_update_artifact 修改。detail 默认 summary（node/gate/nextActions），detail=full 返回完整实例。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		ArtifactID string `json:"artifactId"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		out, err := svc.CopyArtifact(ctx, actor, scope, in.WorkItemID, in.ArtifactID)
		if err != nil {
			return fail(err)
		}
		return nil, d.nodeOpOut(ctx, svc, actor, scope, in.WorkItemID, detail, out), nil
	})

	mcp.AddTool[struct {
		workItemRef
		NodeID string `json:"nodeId"`
		detailArg
	}, any](s, &mcp.Tool{
		Name:        "chalkline_generate_pre_review",
		Description: "用平台 BYOK 大模型生成 AI 预评审报告并作为 pre_review 材料挂到节点（它是材料不是审批，不改变节点状态）。平台未配置大模型时返回 LLM_NOT_CONFIGURED。detail 默认 summary（result 为 node/gate/nextActions），detail=full 返回完整实例。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		NodeID string `json:"nodeId"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		out, content, err := svc.GeneratePreReview(ctx, actor, scope, in.WorkItemID, in.NodeID)
		if err != nil {
			return fail(err)
		}
		return nil, map[string]any{
			"result":  d.nodeOpOut(ctx, svc, actor, scope, in.WorkItemID, detail, out),
			"content": content,
		}, nil
	})

	mcp.AddTool[struct {
		workItemRef
		NodeID          string `json:"nodeId"`
		Decision        string `json:"decision"`
		Comment         string `json:"comment,omitempty"`
		ExpectedVersion int64  `json:"expectedVersion,omitempty"`
		detailArg
	}, any](s, &mcp.Tool{
		Name: "chalkline_review_step",
		Description: "门禁驳回（**仅支持 reject**，驳回必填理由）。评审通过（approve）只能在控制台界面由评审人点击确认，" +
			"MCP 传 approve 会返回 403 MCP_APPROVE_FORBIDDEN——评审通过前须完成线下讨论评议。" +
			"驳回需持门禁 roles 之一，admin 恒可。detail 默认 summary（node/gate/nextActions），detail=full 返回完整实例。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		workItemRef
		NodeID          string `json:"nodeId"`
		Decision        string `json:"decision"`
		Comment         string `json:"comment,omitempty"`
		ExpectedVersion int64  `json:"expectedVersion,omitempty"`
		detailArg
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		scope, err := in.scope()
		if err != nil {
			return fail(err)
		}
		detail, err := in.resolve()
		if err != nil {
			return fail(err)
		}
		decision := workitem.Decision(in.Decision)
		switch decision {
		case workitem.DecisionReject:
		case workitem.DecisionApprove:
			return fail(app.MCPApproveForbidden())
		default:
			return fail(app.Invalid("决策 %q 非法，MCP 仅支持 reject（驳回）", in.Decision))
		}
		out, err := svc.ReviewStep(ctx, actor, scope, in.WorkItemID, in.NodeID, decision, in.Comment, in.ExpectedVersion)
		if err != nil {
			return fail(err)
		}
		return nil, d.nodeOpOut(ctx, svc, actor, scope, in.WorkItemID, detail, out), nil
	})

	mcp.AddTool[struct {
		ProductID                  string            `json:"productId"`
		Name                       *string           `json:"name,omitempty"`
		Description                *string           `json:"description,omitempty"`
		DefaultIterationWorkflowID *string           `json:"defaultIterationWorkflowId,omitempty"`
		DefaultTaskWorkflowID      *string           `json:"defaultTaskWorkflowId,omitempty"`
		TaskWorkflowDefaults       map[string]string `json:"taskWorkflowDefaults,omitempty"`
		Archive                    bool              `json:"archive,omitempty"`
	}, any](s, &mcp.Tool{
		Name: "chalkline_update_product",
		Description: "修改产品基本信息：名称、描述、默认迭代/任务工作流、按任务类型的默认任务流，或归档。" +
			"产品标识（key）创建后不可改；未传字段保持原值。需产品 owner 或 admin。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID                  string            `json:"productId"`
		Name                       *string           `json:"name,omitempty"`
		Description                *string           `json:"description,omitempty"`
		DefaultIterationWorkflowID *string           `json:"defaultIterationWorkflowId,omitempty"`
		DefaultTaskWorkflowID      *string           `json:"defaultTaskWorkflowId,omitempty"`
		TaskWorkflowDefaults       map[string]string `json:"taskWorkflowDefaults,omitempty"`
		Archive                    bool              `json:"archive,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		upd := app.ProductUpdateInput{
			Name: in.Name, Description: in.Description,
			DefaultIterationWorkflowID: in.DefaultIterationWorkflowID,
			DefaultTaskWorkflowID:      in.DefaultTaskWorkflowID,
			Archive:                    in.Archive,
		}
		if in.TaskWorkflowDefaults != nil {
			defaults := in.TaskWorkflowDefaults
			upd.TaskWorkflowDefaults = &defaults
		}
		out, err := svc.UpdateProduct(ctx, actor, in.ProductID, upd)
		if err != nil {
			return fail(err)
		}
		return nil, out, nil
	})

	mcp.AddTool[struct {
		ProductID string `json:"productId"`
		UserID    string `json:"userId"`
		Role      string `json:"role"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_upsert_product_member",
		Description: "加入成员或调整产品角色（owner / member / guest）。需产品 owner 或 admin。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID string `json:"productId"`
		UserID    string `json:"userId"`
		Role      string `json:"role"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		role := product.MemberRole(in.Role)
		if !role.Valid() {
			return fail(app.Invalid("产品角色 %q 非法", in.Role))
		}
		if err := svc.UpsertMember(ctx, actor, in.ProductID, in.UserID, role); err != nil {
			return fail(err)
		}
		return nil, map[string]string{"status": "ok"}, nil
	})

	mcp.AddTool[struct {
		ProductID string `json:"productId"`
		UserID    string `json:"userId"`
	}, any](s, &mcp.Tool{
		Name:        "chalkline_remove_product_member",
		Description: "移除成员；要求其未终结任务已转派，且产品至少保留一个 owner。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ProductID string `json:"productId"`
		UserID    string `json:"userId"`
	}) (*mcp.CallToolResult, any, error) {
		svc, actor, err := d.svc(ctx)
		if err != nil {
			return fail(err)
		}
		if err := svc.RemoveMember(ctx, actor, in.ProductID, in.UserID); err != nil {
			return fail(err)
		}
		return nil, map[string]string{"status": "ok"}, nil
	})
}

// taskCreateArg 是 create_task / decompose_task 共用的任务入参。
type taskCreateArg struct {
	IterationID  string   `json:"iterationId,omitempty"`
	ParentTaskID string   `json:"parentTaskId,omitempty"`
	Title        string   `json:"title"`
	Description  string   `json:"description,omitempty"`
	Kind         string   `json:"kind,omitempty"`
	Priority     string   `json:"priority,omitempty"`
	AssigneeID   string   `json:"assigneeId,omitempty"`
	ModuleIDs    []string `json:"moduleIds,omitempty"`
	MemberIDs    []string `json:"memberIds,omitempty"`
	WorkflowID   string   `json:"workflowId,omitempty"`
	// IterationNodeID 可选：归属的迭代生命周期节点 id（空 = 未归属）。
	IterationNodeID string `json:"iterationNodeId,omitempty"`
	// StartsOn / EndsOn 是任务计划起止日期（YYYY-MM-DD，可空）。
	StartsOn string `json:"startsOn,omitempty"`
	EndsOn   string `json:"endsOn,omitempty"`
	// Draft 建为草稿：任意阶段可建，不占编号、无工作流实例；
	// 在允许节点经 chalkline_promote_task 转正。
	Draft bool `json:"draft,omitempty"`
}

func (a taskCreateArg) toInput() (app.CreateTaskInput, error) {
	kind := planning.TaskKind(a.Kind)
	if kind == "" {
		kind = planning.KindDev
	}
	priority := planning.Priority(a.Priority)
	if priority == "" {
		priority = planning.PriorityNormal
	}
	in := app.CreateTaskInput{
		IterationID: a.IterationID, ParentTaskID: a.ParentTaskID,
		Title: a.Title, Description: a.Description,
		Kind: kind, Priority: priority, AssigneeID: a.AssigneeID,
		ModuleIDs: a.ModuleIDs, MemberIDs: a.MemberIDs,
		WorkflowID: a.WorkflowID, Draft: a.Draft,
		IterationNodeID: a.IterationNodeID,
	}
	if a.StartsOn != "" {
		t, err := parseDate(a.StartsOn)
		if err != nil {
			return app.CreateTaskInput{}, err
		}
		in.StartsOn = &t
	}
	if a.EndsOn != "" {
		t, err := parseDate(a.EndsOn)
		if err != nil {
			return app.CreateTaskInput{}, err
		}
		in.EndsOn = &t
	}
	return in, nil
}

// parseOptionalDate 解析可选日期入参：nil 表示未传（不改）；nil 指针指向空串表示清空（零值）。
func parseOptionalDate(s *string) (*time.Time, bool, error) {
	if s == nil {
		return nil, false, nil
	}
	if *s == "" {
		zero := time.Time{}
		return &zero, true, nil
	}
	t, err := parseDate(*s)
	if err != nil {
		return nil, false, err
	}
	return &t, true, nil
}

// parseDate 解析 YYYY-MM-DD。
func parseDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, app.Invalid("日期 %q 需为 YYYY-MM-DD", s)
	}
	return t, nil
}

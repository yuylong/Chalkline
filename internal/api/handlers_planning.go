package api

// handlers_planning.go：迭代与任务端点（docs/modules/planning.md REST 表）。

import (
	"net/http"
	"time"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/domain/planning"
)

type createIterationReq struct {
	Name       string                 `json:"name"`
	Goal       string                 `json:"goal"`
	StartsOn   string                 `json:"startsOn"`
	EndsOn     string                 `json:"endsOn"`
	WorkflowID string                 `json:"workflowId"`
	Providers  []providerBindingInput `json:"providers"`
	// Members 迭代成员分配（pm / tm / dev / test / watcher）；不传 PM 时创建人自动补为 PM。
	Members []memberAssignmentReq `json:"members"`
}

// memberAssignmentReq 是成员整组替换的入参行（userId + role）。
type memberAssignmentReq struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

func toMemberAssignments(in []memberAssignmentReq) []app.MemberAssignment {
	out := make([]app.MemberAssignment, 0, len(in))
	for _, m := range in {
		out = append(out, app.MemberAssignment{UserID: m.UserID, Role: m.Role})
	}
	return out
}

// providerBindingInput 是迭代级 provider 绑定入参（连接信息随迭代固化）。
type providerBindingInput struct {
	Category     string `json:"category"`
	Provider     string `json:"provider"`
	BaseURL      string `json:"baseUrl"`
	Target       string `json:"target"`
	DirTemplate  string `json:"dirTemplate"`
	Branch       string `json:"branch"`
	AuthType     string `json:"authType"`
	AuthUsername string `json:"authUsername"`
	// AuthSecret 只写不读：留空 = 保持库内已有凭据。
	AuthSecret string `json:"authSecret"`
}

func toProviderInputs(in []providerBindingInput) []app.IterationProviderInput {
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

func (h *handlers) createIteration(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req createIterationReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	starts, err := parseDate(req.StartsOn)
	if err != nil {
		writeAppError(w, err)
		return
	}
	ends, err := parseDate(req.EndsOn)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().CreateIteration(r.Context(), actor, pathParam(r, "pid"), app.CreateIterationInput{
		Name: req.Name, Goal: req.Goal, StartsOn: starts, EndsOn: ends, WorkflowID: req.WorkflowID,
		Providers: toProviderInputs(req.Providers),
		Members:   toMemberAssignments(req.Members),
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (h *handlers) listIterations(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var status *planning.IterationStatus
	if s := r.URL.Query().Get("status"); s != "" {
		st := planning.IterationStatus(s)
		if !st.Terminal() && st != planning.IterationPlanned && st != planning.IterationActive {
			writeAppError(w, app.Invalid("状态 %q 非法", s))
			return
		}
		status = &st
	}
	items, err := h.svc().ListIterations(r.Context(), actor, pathParam(r, "pid"), status)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handlers) getIteration(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetIteration(r.Context(), actor, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type updateIterationReq struct {
	Name     *string `json:"name"`
	Goal     *string `json:"goal"`
	StartsOn *string `json:"startsOn"`
	EndsOn   *string `json:"endsOn"`
}

// updateIteration 改迭代基本信息：名称、目标（简介）、计划日期；编号与生命周期模板不可改。
func (h *handlers) updateIteration(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updateIterationReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	in := app.IterationUpdateInput{Name: req.Name, Goal: req.Goal}
	if req.StartsOn != nil {
		t, err := parseDate(*req.StartsOn)
		if err != nil {
			writeAppError(w, err)
			return
		}
		in.StartsOn = &t
	}
	if req.EndsOn != nil {
		t, err := parseDate(*req.EndsOn)
		if err != nil {
			writeAppError(w, err)
			return
		}
		in.EndsOn = &t
	}
	view, err := h.svc().UpdateIteration(r.Context(), actor, pathParam(r, "id"), in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// ---- 个人「当前迭代」（docs/modules/planning.md「当前迭代」）----
// 控制台登录后首页直接展示该迭代看板；未设置时 iteration 为 null。

func (h *handlers) getCurrentIteration(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetCurrentIteration(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type setCurrentIterationReq struct {
	IterationID string `json:"iterationId"`
}

func (h *handlers) putCurrentIteration(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req setCurrentIterationReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().SetCurrentIteration(r.Context(), actor, req.IterationID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *handlers) deleteCurrentIteration(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().ClearCurrentIteration(r.Context(), actor); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}

// ---- 迭代 provider 绑定（docs/domain/integrations.md「迭代 Provider」）----

func (h *handlers) getIterationProviders(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetIterationProviders(r.Context(), actor, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type setIterationProvidersReq struct {
	Items []providerBindingInput `json:"items"`
}

// setIterationProviders 整组替换绑定：仅迭代初始化阶段（未提交成果物、未终结）可改。
func (h *handlers) setIterationProviders(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req setIterationProvidersReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().SetIterationProviders(r.Context(), actor, pathParam(r, "id"),
		toProviderInputs(req.Items))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type providerCredentialReq struct {
	AuthType     string `json:"authType"`
	AuthUsername string `json:"authUsername"`
	// AuthSecret 只写不读：留空 = 保持库内已有凭据。
	AuthSecret string `json:"authSecret"`
}

// setIterationProviderCredential 轮换写权限凭据：不受绑定冻结限制（定期更换 Key）。
func (h *handlers) setIterationProviderCredential(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req providerCredentialReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().SetIterationProviderCredential(r.Context(), actor,
		pathParam(r, "id"), pathParam(r, "providerId"),
		app.ProviderCredentialInput{
			AuthType: req.AuthType, AuthUsername: req.AuthUsername, AuthSecret: req.AuthSecret,
		})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type createTaskReq struct {
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	Kind            string   `json:"kind"`
	Priority        string   `json:"priority"`
	AssigneeID      string   `json:"assigneeId"`
	ModuleIDs       []string `json:"moduleIds"`
	MemberIDs       []string `json:"memberIds"`
	WorkflowID      string   `json:"workflowId"`
	ParentTaskID    string   `json:"parentTaskId"`
	IterationNodeID string   `json:"iterationNodeId"`
	// StartsOn / EndsOn 是任务计划起止日期（YYYY-MM-DD，可空）。
	StartsOn string `json:"startsOn"`
	EndsOn   string `json:"endsOn"`
	// Draft 建为草稿：任意阶段可建，转正时才取号与实例化。
	Draft bool `json:"draft"`
}

func toTaskInput(req createTaskReq, iterationID string) (app.CreateTaskInput, error) {
	kind := planning.TaskKind(req.Kind)
	if kind == "" {
		kind = planning.KindDev
	}
	if !kind.Valid() {
		return app.CreateTaskInput{}, app.Invalid("任务类型 %q 非法", req.Kind)
	}
	priority := planning.Priority(req.Priority)
	if priority == "" {
		priority = planning.PriorityNormal
	}
	if !priority.Valid() {
		return app.CreateTaskInput{}, app.Invalid("优先级 %q 非法", req.Priority)
	}
	in := app.CreateTaskInput{
		IterationID: iterationID, ParentTaskID: req.ParentTaskID,
		Title: req.Title, Description: req.Description,
		Kind: kind, Priority: priority, AssigneeID: req.AssigneeID,
		ModuleIDs: req.ModuleIDs, MemberIDs: req.MemberIDs,
		WorkflowID: req.WorkflowID, Draft: req.Draft,
		IterationNodeID: req.IterationNodeID,
	}
	if req.StartsOn != "" {
		t, err := parseDate(req.StartsOn)
		if err != nil {
			return app.CreateTaskInput{}, err
		}
		in.StartsOn = &t
	}
	if req.EndsOn != "" {
		t, err := parseDate(req.EndsOn)
		if err != nil {
			return app.CreateTaskInput{}, err
		}
		in.EndsOn = &t
	}
	return in, nil
}

// listIterationMembers 列迭代成员（产品成员或 admin）。
func (h *handlers) listIterationMembers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	items, err := h.svc().ListIterationMembers(r.Context(), actor, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type setMembersReq struct {
	Members []memberAssignmentReq `json:"members"`
}

// setIterationMembers 整组替换迭代成员（pm / tm / dev / test / watcher；至少保留一位 PM）。
func (h *handlers) setIterationMembers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req setMembersReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	items, err := h.svc().SetIterationMembers(r.Context(), actor, pathParam(r, "id"),
		toMemberAssignments(req.Members))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// listTaskMembers 列任务成员（产品成员或 admin）。
func (h *handlers) listTaskMembers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	items, err := h.svc().ListTaskMembers(r.Context(), actor, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// setTaskMembers 整组替换任务成员（member / watcher；watcher 为跟踪者只读）。
func (h *handlers) setTaskMembers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req setMembersReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	items, err := h.svc().SetTaskMembers(r.Context(), actor, pathParam(r, "id"),
		toMemberAssignments(req.Members))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// createTask 建任务（挂在迭代下；parentTaskId 非空即拆解）。
func (h *handlers) createTask(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req createTaskReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	in, err := toTaskInput(req, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().CreateTask(r.Context(), actor, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

type decomposeReq struct {
	Children []createTaskReq `json:"children"`
}

func (h *handlers) decomposeTask(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req decomposeReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	parentID := pathParam(r, "id")
	children := make([]app.CreateTaskInput, 0, len(req.Children))
	for _, c := range req.Children {
		in, err := toTaskInput(c, "")
		if err != nil {
			writeAppError(w, err)
			return
		}
		in.ParentTaskID = parentID
		children = append(children, in)
	}
	items, err := h.svc().DecomposeTask(r.Context(), actor, parentID, children)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": items})
}

func (h *handlers) getTask(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetTask(r.Context(), actor, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *handlers) listTasks(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	q := r.URL.Query()
	f := app.TaskFilter{
		ProductID:   q.Get("productId"),
		IterationID: q.Get("iterationId"),
		AssigneeID:  q.Get("assigneeId"),
		ModuleID:    q.Get("moduleId"),
	}
	items, err := h.svc().ListTasks(r.Context(), actor, f)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type updateTaskReq struct {
	Title       *string   `json:"title"`
	Description *string   `json:"description"`
	AssigneeID  *string   `json:"assigneeId"`
	Priority    *string   `json:"priority"`
	ModuleIDs   *[]string `json:"moduleIds"`
	// IterationNodeID：nil 不改；空串清空为未归属；非空须是本迭代流程节点。
	IterationNodeID *string `json:"iterationNodeId"`
	// StartsOn / EndsOn：空串表示清空日期，未传（nil）不改。
	StartsOn *string `json:"startsOn"`
	EndsOn   *string `json:"endsOn"`
}

func (h *handlers) updateTask(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updateTaskReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	in := app.TaskUpdateInput{
		Title: req.Title, Description: req.Description, AssigneeID: req.AssigneeID, ModuleIDs: req.ModuleIDs,
		IterationNodeID: req.IterationNodeID,
	}
	if req.Priority != nil {
		p := planning.Priority(*req.Priority)
		if !p.Valid() {
			writeAppError(w, app.Invalid("优先级 %q 非法", *req.Priority))
			return
		}
		in.Priority = &p
	}
	if req.StartsOn != nil {
		if *req.StartsOn == "" {
			zero := time.Time{}
			in.StartsOn = &zero
		} else {
			t, err := parseDate(*req.StartsOn)
			if err != nil {
				writeAppError(w, err)
				return
			}
			in.StartsOn = &t
		}
	}
	if req.EndsOn != nil {
		if *req.EndsOn == "" {
			zero := time.Time{}
			in.EndsOn = &zero
		} else {
			t, err := parseDate(*req.EndsOn)
			if err != nil {
				writeAppError(w, err)
				return
			}
			in.EndsOn = &t
		}
	}
	view, err := h.svc().UpdateTask(r.Context(), actor, pathParam(r, "id"), in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// deleteTask 删任务：草稿随意删（整棵草稿子树级联）；正式任务不可删
// （409 TASK_NOT_DELETABLE，终止走中止流程）。
func (h *handlers) deleteTask(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().DeleteTask(r.Context(), actor, pathParam(r, "id")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// promoteTask 草稿转正：整棵草稿树一并转正（当前阶段须允许子树内全部类型）。
func (h *handlers) promoteTask(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	items, err := h.svc().PromoteTask(r.Context(), actor, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type cancelRequestReq struct {
	Reason string `json:"reason"`
}

// requestTaskCancel 发起中止请求（理由必填；同一任务同时至多一条待审批）。
func (h *handlers) requestTaskCancel(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req cancelRequestReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().RequestTaskCancel(r.Context(), actor, pathParam(r, "id"), req.Reason)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

type cancelReviewReq struct {
	Decision string `json:"decision"`
	Comment  string `json:"comment"`
}

// reviewTaskCancel 审批中止请求（owner / pm / admin；reject 必填理由）。
func (h *handlers) reviewTaskCancel(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req cancelReviewReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().ReviewTaskCancel(r.Context(), actor, pathParam(r, "id"),
		app.TaskCancelReviewInput{Decision: req.Decision, Comment: req.Comment})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type linkModuleReq struct {
	ModuleID string `json:"moduleId"`
	Add      bool   `json:"add"`
}

func (h *handlers) linkModule(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req linkModuleReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	if req.ModuleID == "" {
		writeAppError(w, app.Invalid("moduleId 不可为空"))
		return
	}
	if err := h.svc().LinkModule(r.Context(), actor, pathParam(r, "id"), req.ModuleID, req.Add); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

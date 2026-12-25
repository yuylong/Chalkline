package app

// api.go：API 接口——api（REST）与 mcp 两个入口共用的用例接缝。
// *Service 实现全部方法；协议层只做参数转换与错误码映射（docs/structure.md：
// mcp 与 api 不得互相调用、不得直接访问 store）。

import (
	"context"

	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// API 是协议层可见的全部用例。
type API interface {
	// identity
	Login(ctx context.Context, username, password string) (LoginResult, error)
	// RefreshSession 用当前会话换发新 JWT（控制台静默续期）。
	RefreshSession(ctx context.Context, actor Actor) (SessionRefresh, error)
	Whoami(ctx context.Context, actor Actor) (WhoamiView, error)
	CreatePAT(ctx context.Context, actor Actor, name string, ttlDays int) (PATCreated, error)
	ListPATs(ctx context.Context, actor Actor) ([]PATView, error)
	RevokePAT(ctx context.Context, actor Actor, patID string) error
	CreateUser(ctx context.Context, actor Actor, in CreateUserInput) (UserView, error)
	ListUsers(ctx context.Context, actor Actor) ([]UserView, error)
	GetUser(ctx context.Context, actor Actor, id string) (UserView, error)
	UpdateUser(ctx context.Context, actor Actor, id string, in UpdateUserInput) (UserView, error)
	// UpdateProfile 本人维护显示名与邮箱（角色/状态/认证来源不可自助修改）。
	UpdateProfile(ctx context.Context, actor Actor, in UpdateProfileInput) (UserView, error)
	SetPassword(ctx context.Context, actor Actor, id, newPassword string) error
	// ChangeOwnPassword 本人改密：校验当前平台密码后覆写 hash。
	ChangeOwnPassword(ctx context.Context, actor Actor, currentPassword, newPassword string) error
	// 个人界面偏好：迭代节点列表与任务列表的展示形式（每人独立保存）。
	GetUserPreferences(ctx context.Context, actor Actor) (UserPreferencesView, error)
	UpdateUserPreferences(ctx context.Context, actor Actor, in UserPreferencesInput) (UserPreferencesView, error)

	// catalog
	CreateProduct(ctx context.Context, actor Actor, in CreateProductInput) (ProductView, error)
	ListProducts(ctx context.Context, actor Actor, in ProductListQuery) (ProductListResult, error)
	GetProduct(ctx context.Context, actor Actor, id string) (ProductDetail, error)
	UpdateProduct(ctx context.Context, actor Actor, id string, in ProductUpdateInput) (ProductView, error)
	GetOverview(ctx context.Context, actor Actor) (OverviewView, error)
	ListVisibleProductIDs(ctx context.Context, actor Actor) ([]string, error)
	ListMembers(ctx context.Context, actor Actor, productID string) ([]MemberView, error)
	// ListMemberCandidates 添加成员时的候选用户（产品 owner / admin）。
	ListMemberCandidates(ctx context.Context, actor Actor, productID string) ([]UserView, error)
	UpsertMember(ctx context.Context, actor Actor, productID, userID string, role product.MemberRole) error
	RemoveMember(ctx context.Context, actor Actor, productID, userID string) error
	CreateModule(ctx context.Context, actor Actor, productID, parentID, name string, sortOrder int, info ModuleInfoInput) (ModuleView, error)
	ListModules(ctx context.Context, actor Actor, productID string) ([]ModuleView, error)
	UpdateModule(ctx context.Context, actor Actor, productID, moduleID string, in UpdateModuleInput) (ModuleView, error)
	// DeleteModule 删除模块子树；有任务挂靠时须 force 确认（409 MODULE_HAS_TASKS）。
	DeleteModule(ctx context.Context, actor Actor, productID, moduleID string, force bool) error
	UpsertDocument(ctx context.Context, actor Actor, in UpsertDocumentInput) (DocumentView, error)
	GetDocument(ctx context.Context, actor Actor, ownerType, ownerID string) (DocumentView, error)

	// planning
	CreateIteration(ctx context.Context, actor Actor, productID string, in CreateIterationInput) (IterationView, error)
	// UpdateIteration 改迭代基本信息（名称、目标、计划日期）；编号与生命周期模板不可改。
	UpdateIteration(ctx context.Context, actor Actor, id string, in IterationUpdateInput) (IterationView, error)
	ListIterations(ctx context.Context, actor Actor, productID string, status *planning.IterationStatus) ([]IterationView, error)
	GetIteration(ctx context.Context, actor Actor, id string) (IterationDetail, error)
	// 迭代级 provider 绑定（docs/domain/integrations.md「迭代 Provider」）。
	GetIterationProviders(ctx context.Context, actor Actor, iterationID string) (IterationProvidersView, error)
	SetIterationProviders(ctx context.Context, actor Actor, iterationID string, inputs []IterationProviderInput) (IterationProvidersView, error)
	// SetIterationProviderCredential 轮换写权限凭据（不受绑定冻结限制）。
	SetIterationProviderCredential(ctx context.Context, actor Actor, iterationID, providerID string, in ProviderCredentialInput) (IterationProvidersView, error)
	// 迭代成员：pm / tm / dev / test / watcher（访客只读）。
	ListIterationMembers(ctx context.Context, actor Actor, iterationID string) ([]IterationMemberView, error)
	SetIterationMembers(ctx context.Context, actor Actor, iterationID string, assignments []MemberAssignment) ([]IterationMemberView, error)
	// 任务成员：member / watcher（访客只读）。
	ListTaskMembers(ctx context.Context, actor Actor, taskID string) ([]TaskMemberView, error)
	SetTaskMembers(ctx context.Context, actor Actor, taskID string, assignments []MemberAssignment) ([]TaskMemberView, error)
	// 个人「当前迭代」偏好：首页直接展示该迭代看板。
	GetCurrentIteration(ctx context.Context, actor Actor) (CurrentIterationView, error)
	SetCurrentIteration(ctx context.Context, actor Actor, iterationID string) (IterationDetail, error)
	ClearCurrentIteration(ctx context.Context, actor Actor) error
	CreateTask(ctx context.Context, actor Actor, in CreateTaskInput) (TaskView, error)
	DecomposeTask(ctx context.Context, actor Actor, parentTaskID string, children []CreateTaskInput) ([]TaskView, error)
	// PromoteTask 草稿转正：整棵草稿树一并转正（当前阶段须允许子树内全部类型）。
	PromoteTask(ctx context.Context, actor Actor, taskID string) ([]TaskView, error)
	// RequestTaskCancel 发起中止请求（理由必填；同一任务同时至多一条待审批）。
	RequestTaskCancel(ctx context.Context, actor Actor, taskID, reason string) (TaskCancelRequestView, error)
	// ReviewTaskCancel 审批中止请求（owner / pm / admin；reject 必填理由）。
	ReviewTaskCancel(ctx context.Context, actor Actor, taskID string, in TaskCancelReviewInput) (TaskCancelRequestView, error)
	GetTask(ctx context.Context, actor Actor, id string) (TaskDetail, error)
	// GetArtifact 读取节点当前生效的材料（inline 含正文；外部 provider 只回引用与快照）。
	GetArtifact(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID, kind string) (ArtifactView, error)
	// 材料暂存：长文档可先存草稿反复修改；草稿按人私有、不参与门禁判定。
	SaveArtifactDraft(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, in ArtifactDraftInput) (ArtifactDraftView, error)
	ListArtifactDrafts(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID string) ([]ArtifactDraftView, error)
	DeleteArtifactDraft(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID, kind string) error
	ListTasks(ctx context.Context, actor Actor, f TaskFilter) ([]TaskView, error)
	UpdateTask(ctx context.Context, actor Actor, id string, in TaskUpdateInput) (TaskView, error)
	DeleteTask(ctx context.Context, actor Actor, id string) error
	LinkModule(ctx context.Context, actor Actor, taskID, moduleID string, add bool) error

	// workflow
	ListWorkflows(ctx context.Context, actor Actor, scope *workitem.Scope) ([]WorkflowView, error)
	GetWorkflow(ctx context.Context, actor Actor, id string) (WorkflowView, error)
	CreateWorkflow(ctx context.Context, actor Actor, yamlText string) (WorkflowView, error)
	UpdateWorkflow(ctx context.Context, actor Actor, id, yamlText string) (WorkflowView, error)
	ArchiveWorkflow(ctx context.Context, actor Actor, id string) error
	ExportWorkflow(ctx context.Context, actor Actor, id string) (WorkflowExport, error)
	ImportWorkflow(ctx context.Context, actor Actor, yamlText string) (WorkflowView, error)

	// 材料类型注册表（成员可读；admin 维护自定义类型，删除受严格引用守卫）
	ListArtifactKinds(ctx context.Context, actor Actor, includeArchived bool) ([]ArtifactKindView, error)
	CreateArtifactKind(ctx context.Context, actor Actor, in ArtifactKindInput) (ArtifactKindView, error)
	UpdateArtifactKind(ctx context.Context, actor Actor, key string, in ArtifactKindUpdateInput) (ArtifactKindView, error)
	DeleteArtifactKind(ctx context.Context, actor Actor, key string) error
	StartStep(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, expectedVersion int64) (NodeOpResult, error)
	SubmitStep(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, expectedVersion int64, artifacts []ArtifactInput, note string, generateSummary bool) (NodeOpResult, error)
	ReviewStep(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, decision workitem.Decision, comment string, expectedVersion int64) (NodeOpResult, error)
	AttachArtifact(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, in ArtifactInput) (NodeOpResult, error)
	// UpdateArtifact 修改当前生效材料（仅未通过审批且无审批记录；限作者 / 产品 owner / admin）。
	UpdateArtifact(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, artifactID string, in ArtifactInput) (NodeOpResult, error)
	// CopyArtifact 把驳回轮次的归档材料拷贝为当前轮次的新材料（拷贝后可继续修改）。
	CopyArtifact(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, sourceArtifactID string) (NodeOpResult, error)
	// 节点文件附件（台账型，不参与评审与门禁）：上传 / 删除沿用挂材料权限，下载沿用材料查看权限。
	UploadNodeFile(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, in UploadFileInput) (NodeFileView, error)
	DeleteNodeFile(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, fileID string) error
	DownloadNodeFile(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, fileID string) (NodeFileDownload, error)
	GetNextAction(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID string) (workflow.NextActionReport, error)
	ListPendingReviews(ctx context.Context, actor Actor) ([]PendingReviewView, error)
	// ListMyWorkItems 我提交/我负责/待我审批/我参与的工作项聚合（chalkline_list_my_work_items）。
	ListMyWorkItems(ctx context.Context, actor Actor, in MyWorkItemsQuery) ([]MyWorkItemView, error)
	GetInstanceViewByWorkItem(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID string) (InstanceView, error)

	// audit（M3 审计留痕检索）
	SearchAuditLogs(ctx context.Context, actor Actor, f AuditQuery) (AuditListResult, error)

	// webhooks（M3 订阅管理，admin）
	CreateWebhook(ctx context.Context, actor Actor, in CreateWebhookInput) (WebhookView, error)
	ListWebhooks(ctx context.Context, actor Actor) ([]WebhookView, error)
	UpdateWebhook(ctx context.Context, actor Actor, id string, in UpdateWebhookInput) (WebhookView, error)
	DeleteWebhook(ctx context.Context, actor Actor, id string) error

	// 连接目录＝全局 provider 配置（admin 增删改查；成员可读已启用项用于选择处下拉建议）
	ListProviderEndpoints(ctx context.Context, actor Actor) ([]ProviderEndpointView, error)
	CreateProviderEndpoint(ctx context.Context, actor Actor, in ProviderEndpointInput) (ProviderEndpointView, error)
	UpdateProviderEndpoint(ctx context.Context, actor Actor, id string, in ProviderEndpointUpdateInput) (ProviderEndpointView, error)
	DeleteProviderEndpoint(ctx context.Context, actor Actor, id string) error

	// 个人 provider 凭据（成员自助维护；分发时优先以本人身份出站）
	ListMyCredentials(ctx context.Context, actor Actor) ([]UserCredentialView, error)
	SetMyCredential(ctx context.Context, actor Actor, in UserCredentialInput) (UserCredentialView, error)
	DeleteMyCredential(ctx context.Context, actor Actor, provider, baseURL string) error

	// 邮箱配置（M4 SMTP 发件配置，admin；密码加密落库，永不回显）
	GetSMTPConfig(ctx context.Context, actor Actor) (SMTPConfigView, error)
	UpdateSMTPConfig(ctx context.Context, actor Actor, in SMTPConfigInput) (SMTPConfigView, error)
	// TestSMTPConfig 用当前生效配置发送测试邮件（admin）。
	TestSMTPConfig(ctx context.Context, actor Actor) error

	// 大语言模型（BYOK）配置（admin；API Key 加密落库，永不回显）。
	GetLLMConfig(ctx context.Context, actor Actor) (LLMConfigView, error)
	UpdateLLMConfig(ctx context.Context, actor Actor, in LLMConfigInput) (LLMConfigView, error)
	// TestLLMConfig 用当前生效配置做一次连通性探测（admin）。
	TestLLMConfig(ctx context.Context, actor Actor) error

	// 平台 BYOK 大模型辅助能力（模型未配置返回 LLM_NOT_CONFIGURED 503）。
	// GenerateArtifactSummary 为材料生成纯文本摘要（AI 摘要按钮）。
	GenerateArtifactSummary(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID, kind, title, content string) (string, error)
	// GeneratePreReview 生成 AI 预评审报告并以 pre_review 材料挂到节点。
	GeneratePreReview(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string) (NodeOpResult, string, error)

	// LDAP 认证配置（admin；绑定密码加密落库，永不回显）
	GetLDAPConfig(ctx context.Context, actor Actor) (LDAPConfigView, error)
	UpdateLDAPConfig(ctx context.Context, actor Actor, in LDAPConfigInput) (LDAPConfigView, error)
	// TestLDAPConfig 测试 LDAP 连通性；带用户名/密码时做完整登录验证（admin）。
	TestLDAPConfig(ctx context.Context, actor Actor, username, password string) (LDAPTestResult, error)
}

// 编译期保证 *Service 实现 API。
var _ API = (*Service)(nil)

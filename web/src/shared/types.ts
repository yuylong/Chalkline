// 后端 DTO 的 TypeScript 形状，逐字段对齐 internal/app 各 view 结构
// （Go 结构体 JSON tag 即响应字段名，camelCase）。禁止 any：所有网络响应
// 经这些结构断言（shared/api.ts）。

// ---- identity ----

export interface UserView {
  id: string
  username: string
  displayName: string
  email: string
  roles: string[]
  status: string
  /** 认证来源：local（仅本地密码）/ ldap（仅 LDAP）/ both（双认证，任一密码通过即可）。 */
  authSource: string
  /** 个人界面语言（user_preferences.locale）。 */
  locale: string
  /** 个人 IANA 时区；空串 = 跟随系统默认时区。 */
  timezone: string
}

export interface LoginResult {
  token: string
  user: UserView
  expiry: string // ISO 8601 UTC
}

export interface ProductLite {
  id: string
  key: string
  name: string
  status: string
}

export interface WhoamiView {
  user: UserView
  products: ProductLite[]
  via: string
}

/** MCP 接入：API Key（PAT）视图（不含 hash 与明文）。 */
export interface PATView {
  id: string
  name: string
  expiresAt: string // ISO 8601 UTC
  revoked: boolean
  createdAt: string // ISO 8601 UTC
}

/** 签发产物：明文 Key 只此一次返回，之后不可再查。 */
export interface PATCreated extends PATView {
  token: string // chkpat_…
}

/** 管理台：建成员入参（admin）。authSource 为 ldap 时可不设初始密码。 */
export interface CreateUserInput {
  username: string
  displayName: string
  email: string
  password: string
  roles: string[]
  authSource: string // local | ldap | both
  locale: string
  timezone: string
}

/** 管理台：改显示名 / 邮箱 / 角色 / 启禁用 / 认证来源 / 语言 / 时区（admin）。 */
export interface UpdateUserInput {
  displayName: string
  email: string
  roles: string[]
  status: string // active | disabled
  authSource: string // local | ldap | both
  locale: string
  timezone: string
}

/** 个人属性：本人仅可改显示名与邮箱（角色/状态/认证来源由 admin 调整）。 */
export interface UpdateProfileInput {
  displayName: string
  email: string
}

/** 本人改密：当前平台密码 + 新密码。 */
export interface ChangePasswordInput {
  currentPassword: string
  newPassword: string
}

// ---- catalog ----

export interface ProductView {
  id: string
  key: string
  name: string
  status: string
  description: string
  defaultIterationWorkflowId: string
  defaultTaskWorkflowId: string
  /** 按任务类型的默认任务流模板（kind → workflowId）；未覆盖类型回退 defaultTaskWorkflowId。 */
  taskWorkflowDefaults: Record<string, string>
  createdBy: string
  createdAt: string
}

/** M3：产品列表分页结果（搜索 + 状态过滤）。 */
export interface ProductListResult {
  items: ProductView[]
  total: number
}

/** M3：跨产品概览（按可见产品集合统计）。 */
export interface OverviewView {
  products: number
  activeIterations: number
  openTasks: number
  pendingGates: number
  overdueGates: number
}

export interface MemberView {
  userId: string
  username: string
  displayName: string
  role: string
  createdAt: string
}

export interface ModuleView {
  id: string
  productId: string
  parentId?: string
  name: string
  path: string
  sortOrder: number
  /** 功能简介。 */
  description: string
  /** 技术栈标签（多选）。 */
  techStack: string[]
  /** 主要责任人 userId；空即未指定。 */
  ownerId: string
  /** 开发者 userId 集合。 */
  developers: string[]
  /** 测试者 userId 集合。 */
  testers: string[]
  children?: ModuleView[]
}

export interface DocumentView {
  ownerType: string
  ownerId: string
  content: string
  version: number
}

export interface ProductDetail extends ProductView {
  members: MemberView[]
  modules: ModuleView[]
  document?: DocumentView
}

export interface ListEnvelope<T> {
  items: T[]
}

// ---- planning ----

export interface IterationView {
  id: string
  productId: string
  name: string
  goal: string
  number: string
  startsOn: string // YYYY-MM-DD
  endsOn: string // YYYY-MM-DD
  status: string
  workflowId: string
  createdBy: string
}

export interface NodeStateView {
  id: string
  name: string
  status: string
  version: number
  enteredAt?: string
  completedAt?: string
}

/** 迭代级 provider 绑定（成果物 / 流程记录 / 代码库）。 */
export interface IterationProviderView {
  id: string
  category: string // artifact | process | code
  categoryLabel: string
  provider: string // inline | outline | git | svn | redmine
  baseUrl?: string
  target?: string
  dirTemplate?: string
  branch?: string
  /** 可点击跳转的外部地址；inline 为空。 */
  linkUrl?: string
  /** 认证方式：''（未配置）/ token / basic。 */
  authType?: string
  authUsername?: string
  /** 迭代级已保存凭据（密文，永不回显）。 */
  secretConfigured: boolean
  /** 服务端环境变量已配置凭据。 */
  envSecretConfigured: boolean
  /** 当前查看人已为该 provider + baseUrl 配置个人凭据；false 时出站回退公共凭据。 */
  personalSecretConfigured: boolean
}

export interface IterationProviderInput {
  category: string
  provider: string
  baseUrl?: string
  target?: string
  dirTemplate?: string
  branch?: string
  authType?: string
  authUsername?: string
  /** 只写不读：留空 = 保持库内已有凭据。 */
  authSecret?: string
}

/** 凭据轮换入参（只写不读）。 */
export interface ProviderCredentialUpdate {
  authType: string
  authUsername?: string
  /** 留空 = 保持库内已有凭据。 */
  authSecret?: string
}

export interface IterationProvidersView {
  iterationId: string
  items: IterationProviderView[]
  /** 已提交成果物或迭代终结：绑定冻结。 */
  locked: boolean
  editable: boolean
  lockedReason?: string
  /** 查看人可维护本迭代公共 Key（产品成员 + pm，或 admin）。 */
  canManageCredential: boolean
  /** 查看人可修改绑定结构（未冻结时与 canManageCredential 同权限）。 */
  canManageBinding: boolean
}

export interface IterationDetail extends IterationView {
  currentNodes: NodeStateView[]
  progressPct: number
  openTasks: number
  workflowName: string
  workflowVersion: number
  providers: IterationProvidersView
  members: IterationMemberView[]
  /** 查看人在本迭代上的操作权限（服务端计算）。 */
  permissions: WorkItemPermissions
}

/** 迭代成员（pm / tm / dev / test / watcher）。 */
export interface IterationMemberView {
  userId: string
  username: string
  displayName: string
  role: string
  createdBy?: string
  createdAt: string
}

/** 服务端算好的查看人操作权限：前端据此隐藏按钮（后端写入口仍强制校验）。 */
export interface WorkItemPermissions {
  canEditWorkItem: boolean
  canApprove: boolean
  canManageMembers: boolean
  /** true = 页面只读（访客 / 无编辑身份），隐藏全部写操作。 */
  readOnly: boolean
}

/** 任务成员（member / watcher）。 */
export interface TaskMemberView {
  userId: string
  username: string
  displayName: string
  role: string
  createdBy?: string
  createdAt: string
}

/** 成员整组替换入参行。 */
export interface MemberAssignment {
  userId: string
  role: string
}

/** 个人「当前迭代」：登录后首页直接展示该迭代看板；未设置为 null。 */
export interface CurrentIterationView {
  iteration: IterationDetail | null
}

/** 界面语言：zh-CN（简体中文）| en-US（English）。语言是用户属性，按用户独立保存。 */
export type Locale = 'zh-CN' | 'en-US'

/** 展示形式：card（卡片 / 看板）| list（纵向列表）。 */
export type DisplayMode = 'card' | 'list'

/** 个人界面偏好：界面语言与各区域展示形式，按用户独立保存、跨设备生效。 */
export interface UserPreferencesView {
  /** 界面语言偏好。 */
  locale: Locale
  /** 个人 IANA 时区；空串 = 跟随系统默认时区。 */
  timezone: string
  iterationNodeView: DisplayMode
  iterationTaskView: DisplayMode
  taskNodeView: DisplayMode
  taskSubtaskView: DisplayMode
  /** 迭代节点详情页「归属任务」展示形式（列表 / 卡片）。 */
  iterationNodeTaskView: DisplayMode
  /** 最近查看的产品 id，按最后查看时间倒序（左侧「产品」菜单排序用）。 */
  recentProductIds: string[]
  /** 最近查看的迭代 id，按最后查看时间倒序。 */
  recentIterationIds: string[]
  /** 希望接收邮件的事件类型白名单；null = 接收全部（默认）。 */
  emailEventTypes: string[] | null
}

/** 增量更新入参：未传字段保持原值。 */
export interface UserPreferencesPatch {
  locale?: Locale
  timezone?: string
  iterationNodeView?: DisplayMode
  iterationTaskView?: DisplayMode
  taskNodeView?: DisplayMode
  taskSubtaskView?: DisplayMode
  iterationNodeTaskView?: DisplayMode
  recentProductIds?: string[]
  recentIterationIds?: string[]
  emailEventTypes?: string[] | null
}

export interface TaskView {
  id: string
  productId: string
  iterationId: string
  parentId?: string
  number: string
  title: string
  description: string
  kind: string
  assigneeId?: string
  priority: string
  status: string // draft | open | done | cancelled（终态投影；draft 为 is_draft 投影）
  workflowId: string
  /** 任务归属的迭代生命周期节点 id；空/缺省 = 未归属任何节点。 */
  iterationNodeId?: string
  /** 任务关联模块的轻量展示信息；详情响应提供完整模块信息。 */
  modules?: TaskModuleView[]
  /** 任务计划开始日期（YYYY-MM-DD）；未设置时为空。 */
  startsOn?: string
  /** 任务计划结束日期（YYYY-MM-DD）；未设置时为空。 */
  endsOn?: string
  /** 草稿任务：无编号（转正时才取号）、无工作流实例；可随意删除。 */
  draft: boolean
}

export interface TaskModuleView {
  id: string
  name: string
  path: string
}

export interface TaskDetail extends TaskView {
  workflowName: string
  workflowVersion: number
  children: TaskView[]
  modules: ModuleView[]
  members: TaskMemberView[]
  workflow?: InstanceView
  /** 最近一条中止请求（正式任务；无则空）。 */
  cancelRequest?: CancelRequestView
  /** 流程记录 provider（如 Redmine）上的票；未配置流程记录或尚未建票时为空。 */
  ticket?: ProcessTicketView
  /** 查看人在本任务上的操作权限（服务端计算）。 */
  permissions: WorkItemPermissions
}

/** 流程记录票：票号 + 直达链接（任务详情展示连接用）。 */
export interface ProcessTicketView {
  provider: string
  externalId: string
  url?: string
}

/** 任务中止请求：请求 → owner / pm / admin 审批 → 引擎置位 cancelled。 */
export interface CancelRequestView {
  id: string
  taskId: string
  reason: string
  requestedBy: string
  status: string // pending | approved | rejected
  decidedBy?: string
  comment?: string
  decidedAt?: string
  createdAt: string
}

// ---- workflow ----

export interface WorkflowView {
  id: string
  scope: string
  name: string
  version: number
  status: string
  definition?: string // JSON 文本，仅详情返回
}

/** 模板导出产物（YAML 与创建/更新入参同构，可直接再导入）。 */
export interface WorkflowExport {
  id: string
  scope: string
  name: string
  version: number
  yaml: string
}

/** 材料类型注册表条目（内置 + 自定义）。 */
export interface ArtifactKindView {
  key: string
  label: string
  description?: string
  providers: string[]
  /** 台账型：同节点可多份，提交即追加。 */
  multi: boolean
  /** 内置类型不可删除。 */
  builtin: boolean
  /** 归档：既有材料与模板继续可读，新建下拉框不再出现。 */
  archived: boolean
  updatedAt?: string
}

/** 材料引用（ArtifactRef）。M2 起随实例视图返回（InstanceView.artifacts）。 */
export interface ArtifactRef {
  kind: string
  provider: string
  url?: string
  externalId?: string
  title?: string
  /** 纯文本摘要（≤300 字），节点详情列表做三行预览；为空时用正文前三行。 */
  summary?: string
  content?: string
  nodeId: string
  submittedBy: string
  /** M3：提交时点固化的快照（外部 title/version 或 inline sha256）。 */
  snapshot?: Record<string, unknown>
  /** 提交时间（RFC3339）。控制台据此判定「最新成果物」与历史倒序。 */
  createdAt?: string
  /** 台账型材料（如会议纪要）在同 (节点, 类型) 内的序号；单份类型为 1。 */
  entryNo?: number
  /** 材料行 id（台账型区分同名条目用）。 */
  id?: string
  /** 外部系统里的可读路径（面包屑）；未分发（inline）时为空。 */
  externalPath?: string
}

/** 审批记录（ReviewDecision 投影）。M2 起随实例视图返回（InstanceView.approvals）。 */
export interface ApprovalRecord {
  nodeId: string
  reviewerId: string
  decision: 'approve' | 'reject'
  comment: string
  roles?: string[]
  createdAt: string
}

/** 换版归档的评审意见投影：与 ApprovalRecord 同形，另带轮次与归档信息。 */
export interface ApprovalHistoryView extends ApprovalRecord {
  /** 被评审的材料提交轮次 id。 */
  submissionId?: string
  /** 同 (实例, 节点) 内轮次序号（从 1 起）；旧数据为 0。 */
  roundNo?: number
  /** 被换版作废归档时间（RFC3339）。 */
  archivedAt?: string
  /** 触发换版的提交人。 */
  archivedBy?: string
}

export interface InstanceView {
  workflowId: string
  scope: string
  nodes: NodeStateView[]
  terminal?: string // done | cancelled
  progressPct: number
  /** 材料投影（M2 起返回）。 */
  artifacts?: ArtifactRef[]
  /** 审批时间线投影（M2 起返回）。 */
  approvals?: ApprovalRecord[]
  /** 评审驳回封存的历史轮次文档（单份类型；控制台按轮次分组依次展示）；台账型不进入轮次。 */
  artifactHistory?: ArtifactVersionView[]
  /** 评审驳回封存 / 材料换版作废的评审意见（与 artifactHistory 同轮配对）；台账型不进入轮次。 */
  approvalHistory?: ApprovalHistoryView[]
  /** 节点文件附件（类台账：可多份、随时追加，不参与评审与门禁；不变量 25）。 */
  files?: NodeFileView[]
}

/** 节点文件附件（台账型，不参与评审与门禁）。 */
export interface NodeFileView {
  id: string
  nodeId: string
  filename: string
  contentType: string
  sizeBytes: number
  sha256: string
  uploadedBy: string
  createdAt?: string
  /** 可直接用于 <a href> 的下载路径（含 /api/v1 前缀）。 */
  downloadUrl?: string
}

/** 历史材料版本：与 ArtifactRef 同形，另带替换时间与替换人。 */
export interface ArtifactVersionView extends ArtifactRef {
  artifactId: string
  replacedAt?: string
  replacedBy?: string
  /** 该旧版材料所属提交轮次 id。 */
  submissionId?: string
  /** 同 (实例, 节点) 内轮次序号（从 1 起）；旧数据缺失时按 replacedAt 回退分组。 */
  roundNo?: number
}

/**
 * 材料草稿（暂存）：长文档可先存、反复修改，想好再提交。
 * 按人私有——GET 只返回本人草稿；不参与门禁判定，不出现在成果物列表。
 */
export interface ArtifactDraft {
  nodeId: string
  kind: string
  provider: string
  url?: string
  externalId?: string
  title?: string
  summary?: string
  content?: string
  updatedAt: string
}

export interface GateResultView {
  passed: boolean
  approvals: number
  approvalsNeeded: number
  pendingRejects?: string[]
  missingArtifacts?: string[]
  childrenBlocked?: boolean
  iterationBlocked?: boolean
  eligibleReviewers?: string[]
}

export interface NodeOpResult {
  node: NodeStateView
  gate?: GateResultView
  instance: InstanceView
  approvalsReset?: boolean
  resetScope?: 'node'
}

export interface PendingReviewView {
  workItemType: string // task | iteration
  workItemId: string
  title: string
  nodeId: string
  nodeName: string
  approvalsNeeded: number
  currentApprovals: number
  roles: string[]
  /** M3：进入评审时间与是否超过评审 SLA。 */
  awaitingSince?: string
  overdue?: boolean
}

// ---- M3：审计留痕检索 ----

export interface AuditLogView {
  id: number
  actorId: string
  actorName: string
  action: string
  subjectType: string
  subjectId: string
  payload: Record<string, unknown> | null
  createdAt: string
}

export interface AuditListResult {
  items: AuditLogView[]
  total: number
}

// ---- M3：Webhook 订阅管理 ----

export interface WebhookView {
  id: string
  name: string
  url: string
  eventTypes: string[] // 空 = 订阅全部事件
  status: string // active | paused
  createdBy: string
  createdAt: string
  lastDeliveryAt?: string
  lastDeliveryOk?: boolean
  lastError?: string
}

// ---- 全局 Provider 服务器列表（admin 增删改查；成员可读已启用项）----
// 每条记录一个服务器的类型、名称与地址；没有「默认 provider」概念，
// 任何选择处都从列表选取或手填地址。

export interface ProviderEndpointView {
  id: string
  kind: string
  kindLabel: string
  label: string
  baseUrl: string
  note?: string
  enabled: boolean
  updatedAt?: string
}

export interface ProviderEndpointCreate {
  kind: string
  label: string
  baseUrl: string
  note?: string
}

export interface ProviderEndpointUpdate {
  label?: string
  baseUrl?: string
  note?: string
  enabled?: boolean
}

// ---- 个人 provider 凭据（成员自助维护；只报是否已配置，永不回显）----

export interface UserCredentialView {
  id: string
  provider: string
  providerLabel: string
  baseUrl?: string
  authType?: string
  authUsername?: string
  /** 本人已保存 Key（密文）。 */
  secretConfigured: boolean
  updatedAt?: string
}

export interface UserCredentialSet {
  provider: string
  /** 凭据按具体服务器地址生效；必填。 */
  baseUrl?: string
  authType?: string
  authUsername?: string
  /** 只写不读：留空 = 保持库内已有密文。 */
  authSecret?: string
}

// ---- 邮箱配置（admin；密码加密落库，永不回显）----

export interface SMTPConfigView {
  enabled: boolean
  host: string
  port: number
  username: string
  from: string
  /** TLS 模式：none（明文）/ starttls / tls（隐式 TLS）。 */
  tlsMode: string
  /** 跳过 TLS 证书校验（仅内网自签场景）。 */
  tlsSkipVerify: boolean
  /** 认证方式：auto（按服务器声明选择）/ plain / login / cram-md5。 */
  authMethod: string
  /** 库内密文或环境变量任一已配置（视图永不携带密码明文/密文）。 */
  passwordConfigured: boolean
  /** 控制台对外地址：邮件里的任务/迭代/节点都链接到它（空 = 邮件只展示文字）。 */
  consoleUrl: string
  envHost: string
  envPort: number
  envFrom: string
  envTlsMode: string
  envTlsSkipVerify: boolean
  envAuthMethod: string
  /** 控制台地址的环境变量默认值（CHALKLINE_CONSOLE_URL，只读提示）。 */
  envConsoleUrl: string
  /** 兜底收件人（CHALKLINE_NOTIFY_EMAILS，只读提示）：仅在解析不出相关成员时使用。 */
  envRecipients: string[]
  updatedBy?: string
  updatedAt?: string
}

export interface SMTPConfigUpdate {
  enabled?: boolean
  host?: string
  port?: number
  username?: string
  from?: string
  /** none / starttls / tls；空串 = 清除库内设置（回退环境变量）。 */
  tlsMode?: string
  /** 跳过 TLS 证书校验（仅内网自签场景）。 */
  tlsSkipVerify?: boolean
  /** auto / plain / login / cram-md5；空串 = 清除库内设置（回退环境变量）。 */
  authMethod?: string
  /** 留空 = 不修改；提交空串 = 清除已存密码（回退环境变量）。 */
  password?: string
  /** 控制台对外地址（邮件链接根）；空串 = 清除库内设置（回退环境变量）。 */
  consoleUrl?: string
}

// ---- LDAP 认证配置（admin；绑定密码加密落库，永不回显）----

export interface LDAPConfigView {
  enabled: boolean
  host: string
  port: number
  /** TLS 模式：none（明文，389 常用）/ starttls / tls（隐式，636 常用）。 */
  tlsMode: string
  /** 跳过 TLS 证书校验（仅内网自签场景）。 */
  tlsSkipVerify: boolean
  /** 服务账号 DN；空 = 匿名检索。 */
  bindDn: string
  /** 库内密文已配置（视图永不携带绑定密码明文/密文）。 */
  bindPasswordConfigured: boolean
  userSearchBase: string
  /** 含 %s 占位登录名的检索过滤器，如 (uid=%s) 或 (sAMAccountName=%s)。 */
  userSearchFilter: string
  timeoutSeconds: number
  updatedBy?: string
  updatedAt?: string
}

export interface LDAPConfigUpdate {
  enabled?: boolean
  host?: string
  port?: number
  tlsMode?: string
  tlsSkipVerify?: boolean
  bindDn?: string
  /** 留空 = 不修改；提交空串 = 清除已存密码（回退匿名绑定）。 */
  bindPassword?: string
  userSearchBase?: string
  userSearchFilter?: string
  timeoutSeconds?: number
}

/** 「测试连接」结果：connectivity（拨号+绑定+试检索）| bind（完整登录验证）。 */
export interface LDAPTestResult {
  ok: boolean
  mode: string
  username: string
}

// ---- 大语言模型（BYOK）配置（admin；API Key 加密落库，永不回显）----

export interface LLMConfigView {
  enabled: boolean
  /** 展示用标识：openai / azure / ollama / 自建。 */
  provider: string
  /** OpenAI 兼容的 API 根地址，如 https://api.openai.com/v1。 */
  baseUrl: string
  /** 默认模型名，如 gpt-4o-mini / qwen2.5:7b。 */
  model: string
  /** 采样温度（0–2）。 */
  temperature: number
  /** 单次回复上限；0 = 由服务端 / 模型默认。 */
  maxTokens: number
  /** 单次调用超时（秒）。 */
  timeoutSeconds: number
  /** 库内密文或环境变量任一已配置（视图永不携带 Key 明文/密文）。 */
  apiKeyConfigured: boolean
  /** 自定义请求头 JSON 对象文本（非机密值，明文可回显编辑）；'' = 沿用环境变量。 */
  headersJson: string
  envHeadersJson: string
  /** 跳过 TLS 证书校验（仅内网自签证书场景）。 */
  tlsSkipVerify: boolean
  envEnabled: boolean
  envProvider: string
  envBaseUrl: string
  envModel: string
  envTemperature: number
  envMaxTokens: number
  envTimeoutSeconds: number
  envTlsSkipVerify: boolean
  updatedBy?: string
  updatedAt?: string
}

export interface LLMConfigUpdate {
  enabled?: boolean
  provider?: string
  baseUrl?: string
  model?: string
  /** 留空 = 不修改；提交空串 = 清除已存 Key（回退环境变量）。 */
  apiKey?: string
  /** 自定义请求头 JSON 对象文本（非机密值）；空串 = 回退环境变量，'{}' = 清空。 */
  headersJson?: string
  /** 跳过 TLS 证书校验（仅内网自签证书场景）。 */
  tlsSkipVerify?: boolean
  temperature?: number
  maxTokens?: number
  timeoutSeconds?: number
}

// ---- M3：SSE 事件流 ----

/** /api/v1/events 推送的事件（outbox 投影 + 产品归属）。 */
export interface StreamEvent {
  id: number
  eventType: string
  subjectType: string
  subjectId: string
  productId?: string
  payload?: Record<string, unknown>
}

// ---- next action（/tasks/{id}/next-action、/iterations/{id}/next-action）----

export interface Blocker {
  // artifact_missing | approval_missing | pending_reject | children_not_done |
  // iteration_tasks_not_done | assigned_tasks_not_done
  type: string
  kind?: string
  required?: number
  current?: number
  roles?: string[]
  reviewer_id?: string
  /** assigned_tasks_not_done：未终结归属任务数。 */
  count?: number
  /** assigned_tasks_not_done：未终结归属任务 id 列表。 */
  task_ids?: string[]
  message: string
}

export interface ActionView {
  nodeId: string
  tool: string
  blockers: Blocker[]
}

export interface NextActionReport {
  workItem: { type: string; id: string; title: string }
  status: string // ready | in_progress | awaiting_review | blocked | done
  currentNodes: { id: string; name: string; status: string }[]
  nextActions: ActionView[]
  allowedActions: string[]
}

// ---- 请求体 ----

export interface ArtifactInput {
  kind: string
  provider: string
  url?: string
  externalId?: string
  title?: string
  /** 纯文本摘要（≤300 字）；留空时列表用正文前三行预览。 */
  summary?: string
  content?: string
}

export interface CreateTaskInput {
  title: string
  description?: string
  kind?: string
  priority?: string
  assigneeId?: string
  moduleIds?: string[]
  /** 任务成员（初始记 member 角色）；跟踪者由任务成员设置单独指定。 */
  memberIds?: string[]
  workflowId?: string
  parentTaskId?: string
  /** 归属的迭代生命周期节点 id（可选；空 = 未归属任何节点）。 */
  iterationNodeId?: string
  /** 任务计划开始日期（YYYY-MM-DD，可空）。 */
  startsOn?: string
  /** 任务计划结束日期（YYYY-MM-DD，可空）；设置时须不早于 startsOn。 */
  endsOn?: string
  /** 建为草稿：任意阶段可建，转正时才取号与实例化。 */
  draft?: boolean
}

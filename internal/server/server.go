// Package server 是 chalklined 的组装引导：platform、store、app、api、mcp 拼装成服务进程。
// 它是唯一同时 import api 与 app 的包（docs/structure.md 分层边界的顶层组装点）。
package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/yuylong/Chalkline/internal/api"
	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/auth"
	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/events"
	"github.com/yuylong/Chalkline/internal/integration"
	"github.com/yuylong/Chalkline/internal/integration/llm"
	"github.com/yuylong/Chalkline/internal/integration/notify"
	"github.com/yuylong/Chalkline/internal/mcp"
	"github.com/yuylong/Chalkline/internal/platform"
	"github.com/yuylong/Chalkline/internal/store"
)

// Version 由构建注入（Makefile: -ldflags -X）。dev 构建为 dev。
var Version = "dev"

// dbState 安全持有数据库句柄（/readyz 与后台初始化协程并发读写）。
type dbState struct {
	mu    sync.RWMutex
	db    *store.DB
	ready bool
}

func (s *dbState) snapshot() (*store.DB, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.db, s.ready
}

func (s *dbState) set(db *store.DB) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db
	s.ready = true
}

// Run 引导 chalklined：配置 → HTTP → 后台连接数据库（迁移+种子+admin 引导）→ 优雅停机。
// 数据库未就绪时 /healthz 仍 200、/readyz 503，业务端点统一 503（compose 健康检查依赖）。
func Run(ctx context.Context) error {
	cfg, err := platform.Load()
	if err != nil {
		return err
	}
	logger := platform.NewLogger(cfg.LogLevel)

	// 节点文件附件的本地磁盘存储（不变量 25）：初始化失败时文件功能不可用，其余功能照常启动。
	fileStore, ferr := platform.NewFileStore(cfg.FileStorageDir)
	if ferr != nil {
		logger.Error("节点文件存储初始化失败（文件附件功能不可用）", "dir", cfg.FileStorageDir, "error", ferr)
	} else {
		logger.Info("节点文件存储就绪", "dir", fileStore.Root, "max_bytes", cfg.FileMaxBytes)
	}

	jwt := auth.NewJWTManager(cfg.JWTSecret)
	if jwt.EphemeralKey() {
		logger.Warn("CHALKLINE_JWT_SECRET 未设置，使用进程内临时密钥：重启后登录会话全部失效（生产必须配置）")
	} else {
		logger.Info("控制台会话有效期", "ttl", cfg.SessionTTL.String())
	}

	state := &dbState{}
	initDone := make(chan error, 1)

	// 集成装配（M2）：出站白名单客户端 + provider 注册表（git/svn/outline/redmine）。
	// 白名单为空时拒绝一切出站：Snapshot 全部降级，Validate 只做本地校验。
	// 全局 provider 配置只有「服务器列表」（provider_endpoints），没有按 kind 的
	// 默认地址与启停；快照适配器沿用环境变量构造值，凭据仍只读环境变量。
	safeClient := integration.NewSafeClient(cfg.OutboundAllowlist)
	artifactGate := integration.NewRegistry(
		integration.NewGitProvider(safeClient),
		integration.NewSVNProvider(safeClient),
		integration.NewOutlineProvider(safeClient, cfg.OutlineBaseURL, cfg.OutlineToken),
		integration.NewRedmineProvider(safeClient, cfg.RedmineBaseURL, cfg.RedmineToken),
	)

	var svcMu sync.RWMutex
	var svc app.API
	getSvc := func() app.API {
		svcMu.RLock()
		defer svcMu.RUnlock()
		return svc
	}

	// M3 实时推送：进程内事件总线（outbox tailer 发布，SSE 连接订阅）。
	eventHub := events.NewHub()

	// M4 邮箱配置：SMTP 通道单实例——投递器与「发送测试邮件」共用同一拨号/TLS 路径。
	// 收件人按事件解析为相关成员邮箱（app.NotifyRecipients）；To 仅作解析不出时的兜底。
	// 动态信息按事件解析（app.NotifyEmailData），发送前填入 HTML 模板。
	smtpSender := &notify.SMTP{
		To:             cfg.NotifyEmails,
		Resolve:        resolveSMTP(getSvc),
		Recipients:     resolveNotifyRecipients(getSvc),
		TimezoneOfUser: resolveUserTimezone(getSvc),
		Data:           resolveNotifyEmailData(getSvc),
		// 控制台地址：邮件里的任务 / 迭代 / 节点深度链接以它为根（管理台保存值优先）。
		ConsoleURL: cfg.ConsoleURL,
	}

	// 迭代级 provider 分发通道（成果物推送 + 流程记录）。凭据只来自环境变量；
	// 出站仍过 safeClient 白名单（allowlist 为空时全部分发失败并记回执，不阻断流程）。
	dispatcher := integration.NewDispatcher(safeClient, integration.DispatchCredentials{
		OutlineToken: cfg.OutlineToken,
		RedmineToken: cfg.RedmineToken,
		GitToken:     cfg.GitToken,
		SVNToken:     cfg.SVNToken,
	})

	// 大语言模型（BYOK）出站客户端：管理台配置的地址由 admin 显式指定，属受信出站
	//（与 Webhook 订阅同一信任模型，不走材料快照白名单）；当前只用于「测试连接」，
	// 将来的自动化能力复用同一客户端。API Key 只经请求头出站，不进日志。
	llmClient := llm.NewClient()

	// 数据库初始化：连接 → 迁移 → 种子 → admin 引导 → 组装 Service。
	go func() {
		for {
			db, derr := store.New(ctx, cfg.DatabaseURL, logger)
			if derr == nil {
				if derr = db.Migrate(ctx); derr == nil {
					if derr = db.SeedBuiltinWorkflows(ctx); derr == nil {
						s := app.NewService(db, logger, jwt, artifactGate, app.Options{
							SessionTTL:       cfg.SessionTTL,
							ReviewSLA:        cfg.ReviewSLA,
							ReviewEscalation: cfg.ReviewEscalation,
							// 环境变量公共凭据的「是否已配置」提示（回退链末端；地址选择与它无关）。
							EnvSecretConfigured: map[string]bool{
								"git":     cfg.GitToken != "",
								"svn":     cfg.SVNToken != "",
								"outline": cfg.OutlineToken != "",
								"redmine": cfg.RedmineToken != "",
							},
							// M4 邮箱配置：环境变量默认值 + 密码加密密钥（管理台保存的配置覆盖前者）。
							SMTPDefaults: app.SMTPEnvDefaults{
								Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername,
								Password: cfg.SMTPPassword, From: cfg.SMTPFrom, Recipients: cfg.NotifyEmails,
								TLSMode: cfg.SMTPTLSMode, TLSSkipVerify: cfg.SMTPTLSSkipVerify,
								AuthMethod: cfg.SMTPAuthMethod,
								ConsoleURL: cfg.ConsoleURL,
							},
							SecretKey: cfg.SecretKey,
							// 大语言模型（BYOK）配置：环境变量默认值 + 连通性探测通道。
							// 库内保存的配置覆盖环境变量；API Key 只在内存 / 密文中流转。
							LLMDefaults: app.LLMEnvDefaults{
								Enabled: cfg.LLMEnabled, Provider: cfg.LLMProvider,
								BaseURL: cfg.LLMBaseURL, Model: cfg.LLMModel, APIKey: cfg.LLMAPIKey,
								HeadersJSON:   cfg.LLMHeadersJSON,
								TLSSkipVerify: cfg.LLMTLSSkipVerify,
								Temperature:   cfg.LLMTemperature, MaxTokens: cfg.LLMMaxTokens,
								TimeoutSeconds: int(cfg.LLMTimeout / time.Second),
							},
							LLMTest: func(ctx context.Context, rt app.LLMRuntime) error {
								return llmClient.Ping(ctx, llm.Config{
									BaseURL: rt.BaseURL, APIKey: rt.APIKey, Model: rt.Model,
									Headers:       rt.Headers,
									SkipTLSVerify: rt.TLSSkipVerify,
									Temperature:   rt.Temperature, MaxTokens: rt.MaxTokens,
									Timeout: rt.Timeout(),
								})
							},
							// AI 摘要 / AI 预评审的补全通道（同一客户端；提示词在 app 层拼装）。
							LLMGenerate: func(ctx context.Context, rt app.LLMRuntime, system, user string) (string, error) {
								return llmClient.Chat(ctx, llm.Config{
									BaseURL: rt.BaseURL, APIKey: rt.APIKey, Model: rt.Model,
									Headers:       rt.Headers,
									SkipTLSVerify: rt.TLSSkipVerify,
									Temperature:   rt.Temperature, MaxTokens: rt.MaxTokens,
									Timeout: rt.Timeout(),
								}, []llm.Message{{Role: "system", Content: system}, {Role: "user", Content: user}})
							},
							// 成果物分发与流程记录（迭代级 provider 绑定）。
							Distributor: dispatcher,
							Process:     dispatcher,
							Async:       func(fn func()) { go fn() },
							// 测试邮件走与投递器同一 SMTP 通道（依赖倒置：app 不 import integration）。
							SMTPTestSend: func(ctx context.Context, rt app.SMTPRuntime, recipients []string, locale, timezone string) error {
								return smtpSender.SendTest(ctx, notify.SMTPRuntime{
									Enabled: rt.Enabled, Host: rt.Host, Port: rt.Port,
									Username: rt.Username, Password: rt.Password, From: rt.From,
									TLSMode: rt.TLSMode, TLSSkipVerify: rt.TLSSkipVerify,
									AuthMethod: rt.AuthMethod,
									ConsoleURL: rt.ConsoleURL,
								}, recipients, locale, timezone)
							},
							// LDAP 认证通道（依赖倒置：app 只依赖接口，实现在 auth 包）。
							LDAP: auth.NewLDAPClient(),
							// 节点文件附件（不变量 25）：本地磁盘存储 + 单文件大小上限。
							FileStore: fileStore, FileMaxBytes: cfg.FileMaxBytes,
						})
						created, berr := s.BootstrapAdmin(ctx, cfg.AdminUsername, cfg.AdminPassword)
						if berr != nil {
							derr = berr
						} else {
							state.set(db)
							svcMu.Lock()
							svc = s
							svcMu.Unlock()
							if created {
								logger.Info("首启 admin 已引导", "username", cfg.AdminUsername)
							}
						}
					}
				}
				if derr != nil {
					db.Close()
				}
			}
			if derr == nil {
				logger.Info("数据库就绪：迁移、种子与引导完成")
				startDispatcher(ctx, db, cfg, logger, smtpSender)
				// M3：评审 SLA 监控器（超期提醒与升级链，只写水位与事件，不改状态）。
				if impl, ok := svc.(*app.Service); ok {
					go impl.RunReviewSLA(ctx, cfg.ReviewScanInterval, logger)
				}
				// M3：outbox 事件尾随 → SSE 总线（控制台实时刷新）。
				go tailOutbox(ctx, db, eventHub, cfg.EventsInterval, logger)
				initDone <- nil
				return
			}
			logger.Error("数据库初始化失败，稍后重试", "error", derr, "retry_interval", cfg.DBRetryInterval.String())
			select {
			case <-ctx.Done():
				initDone <- ctx.Err()
				return
			case <-time.After(cfg.DBRetryInterval):
			}
		}
	}()

	authmw := &auth.Middleware{JWT: jwt, Users: lazyIdentityProvider{state: state}}
	mcpHandler := mcp.NewHandler(mcp.Deps{Logger: logger, Svc: getSvc})

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      newRouter(logger, state, getSvc, authmw, mcpHandler, eventHub, cfg.SessionCookieSecure, cfg.FileMaxBytes),
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("chalkline api 启动", "addr", cfg.Addr, "version", Version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		closeDB(state)
		return err
	case <-ctx.Done():
	}

	// 优雅停机：先停 HTTP 再关数据库。
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP 停机异常", "error", err)
	}
	closeDB(state)
	<-initDone // 等初始化协程退出
	return nil
}

// lazyIdentityProvider 数据库就绪后提供身份查询（鉴权中间件的依赖）。
type lazyIdentityProvider struct{ state *dbState }

func (p lazyIdentityProvider) UserByID(ctx context.Context, id string) (identity.User, error) {
	db, ok := p.state.snapshot()
	if !ok {
		return identity.User{}, auth.ErrUnauthorized
	}
	return store.UserByID(ctx, db.Q(), id)
}

func (p lazyIdentityProvider) ResolvePAT(ctx context.Context, tokenHash string) (auth.PATInfo, error) {
	db, ok := p.state.snapshot()
	if !ok {
		return auth.PATInfo{}, auth.ErrUnauthorized
	}
	row, err := store.ResolvePAT(ctx, db.Q(), tokenHash)
	if err != nil {
		return auth.PATInfo{}, err
	}
	return auth.PATInfo{UserID: row.UserID, Expires: row.ExpiresAt, Revoked: row.RevokedAt != nil}, nil
}

func (p lazyIdentityProvider) TouchPAT(ctx context.Context, tokenHash string) error {
	db, ok := p.state.snapshot()
	if !ok {
		return nil // 未就绪时尽力而为
	}
	return store.TouchPAT(ctx, db.Q(), tokenHash)
}

func newRouter(logger *slog.Logger, state *dbState, getSvc func() app.API,
	authmw *auth.Middleware, mcpHandler http.Handler, eventHub *events.Hub,
	sessionCookieSecure string, fileMaxBytes int64) http.Handler {
	return api.NewRouter(api.Deps{
		Logger:   logger,
		Version:  Version,
		Svc:      getSvc,
		AuthREST: authmw.AuthenticateREST,
		AuthMCP:  authmw.AuthenticateMCP,
		MCP:      mcpHandler,
		Events:   eventHub,
		// 会话 Cookie 的 Secure 策略（auto 依据 nginx 传来的 X-Forwarded-Proto）。
		SessionCookieSecure: sessionCookieSecure,
		FileMaxBytes:        fileMaxBytes,
		Ready: func() bool {
			_, ok := state.snapshot()
			return ok && getSvc() != nil
		},
		Ping: func(r *http.Request) error {
			db, ok := state.snapshot()
			if !ok {
				return errors.New("数据库未就绪")
			}
			return db.Ping(r.Context())
		},
	})
}

func closeDB(state *dbState) {
	if db, ok := state.snapshot(); ok {
		db.Close()
	}
}

// resolveSMTP 构造投递器的运行时配置解析器（M4 邮箱配置）：每轮投递前经
// app 层合并环境变量默认值与管理台保存的覆盖，保存即生效、无需重启。
func resolveSMTP(getSvc func() app.API) func(context.Context) (notify.SMTPRuntime, bool) {
	return func(ctx context.Context) (notify.SMTPRuntime, bool) {
		s, ok := getSvc().(*app.Service)
		if !ok {
			return notify.SMTPRuntime{}, false
		}
		rt, err := s.EffectiveSMTP(ctx)
		if err != nil {
			return notify.SMTPRuntime{}, false // 数据库异常：按未启用跳过，不阻断事件
		}
		return notify.SMTPRuntime{
			Enabled: rt.Enabled, Host: rt.Host, Port: rt.Port,
			Username: rt.Username, Password: rt.Password, From: rt.From,
			TLSMode: rt.TLSMode, TLSSkipVerify: rt.TLSSkipVerify,
			AuthMethod: rt.AuthMethod,
			ConsoleURL: rt.ConsoleURL,
		}, true
	}
}

// resolveNotifyRecipients 构造邮件收件人解析器：按事件解析相关成员（任务负责人、
// 节点合格评审人、产品 owner、升级兜底 admin），收件地址取自成员设置（users.email），
// 同时带出成员 id 供邮件时间按个人时区渲染。
func resolveNotifyRecipients(getSvc func() app.API) func(context.Context, store.OutboxRow) ([]notify.Recipient, error) {
	return func(ctx context.Context, ev store.OutboxRow) ([]notify.Recipient, error) {
		s, ok := getSvc().(*app.Service)
		if !ok {
			return nil, errors.New("服务未就绪")
		}
		list, err := s.NotifyRecipients(ctx, ev)
		if err != nil {
			return nil, err
		}
		out := make([]notify.Recipient, 0, len(list))
		for _, r := range list {
			out = append(out, notify.Recipient{Email: r.Email, UserID: r.UserID})
		}
		return out, nil
	}
}

// resolveUserTimezone 构造个人时区读取器（空串 = 未设置/跟随系统默认时区）。
func resolveUserTimezone(getSvc func() app.API) func(context.Context, string) (string, error) {
	return func(ctx context.Context, userID string) (string, error) {
		s, ok := getSvc().(*app.Service)
		if !ok {
			return "", errors.New("服务未就绪")
		}
		return s.UserTimezone(ctx, userID)
	}
}

// resolveNotifyEmailData 构造邮件动态信息解析器：按事件解析产品名、工作项标题、
// 节点名、操作者显示名等（app 层解析形态 → notify 模板入参，依赖倒置转换）。
// 服务未就绪或主体已删除时返回 ok=false，投递器回退通用模板。
func resolveNotifyEmailData(getSvc func() app.API) func(context.Context, store.OutboxRow) (notify.EmailData, bool) {
	return func(ctx context.Context, ev store.OutboxRow) (notify.EmailData, bool) {
		s, ok := getSvc().(*app.Service)
		if !ok {
			return notify.EmailData{}, false
		}
		d, ok := s.NotifyEmailData(ctx, ev)
		if !ok {
			return notify.EmailData{}, false
		}
		artifacts := make([]notify.EmailArtifactSummary, 0, len(d.Artifacts))
		for _, a := range d.Artifacts {
			artifacts = append(artifacts, notify.EmailArtifactSummary{
				ID: a.ID, Title: a.Title, Kind: a.Kind, Summary: a.Summary,
			})
		}
		addedArtifacts := make([]notify.EmailArtifactSummary, 0, len(d.AddedArtifacts))
		for _, a := range d.AddedArtifacts {
			addedArtifacts = append(addedArtifacts, notify.EmailArtifactSummary{
				ID: a.ID, Title: a.Title, Kind: a.Kind, Summary: a.Summary,
			})
		}
		return notify.EmailData{
			ProductName: d.ProductName, ProductKey: d.ProductKey, ProductID: d.ProductID,
			IterationName: d.IterationName, IterationNumber: d.IterationNumber, IterationID: d.IterationID,
			WorkItemTitle: d.WorkItemTitle, WorkItemNumber: d.WorkItemNumber,
			WorkItemType: d.WorkItemType, WorkItemID: d.WorkItemID,
			WorkItemSummary: d.WorkItemSummary,
			NodeName:        d.NodeName, NodeID: d.NodeID,
			ActorName: d.ActorName, ActorUsername: d.ActorUsername, ActorID: d.ActorID,
			OverdueHours: d.OverdueHours, IterationStatus: d.IterationStatus,
			ReviewComment:  d.ReviewComment,
			Artifacts:      artifacts,
			AddedArtifacts: addedArtifacts,
			Locale:         d.Locale,
		}, true
	}
}

// startDispatcher 启动 outbox 通知投递器（M2 集成 + M3 订阅路由 + M4 邮箱配置）。
// 无论是否配置通道都启动：无通道且无订阅时事件直接标记完成，避免 outbox
// 无限滞留 pending（不变量 15）。
func startDispatcher(ctx context.Context, db *store.DB, cfg platform.Config, logger *slog.Logger,
	smtpSender *notify.SMTP) {
	senders := []notify.Sender{}
	if cfg.WebhookURL != "" {
		senders = append(senders, &notify.Webhook{URL: cfg.WebhookURL, Secret: cfg.WebhookSecret})
		logger.Info("webhook 通知已启用")
	}
	// SMTP 通道恒挂载（与「发送测试邮件」共用同一实例）：生效配置每轮经 Resolve
	// 解析（管理台保存立即生效；未启用或未配置完整时 Send 静默跳过）。
	// 收件人按事件解析为相关成员邮箱，CHALKLINE_NOTIFY_EMAILS 仅作兜底。
	senders = append(senders, smtpSender)
	if envSMTPReady(cfg) {
		logger.Info("SMTP 邮件通知已启用", "host", cfg.SMTPHost,
			"fallback_recipients", len(cfg.NotifyEmails))
	}
	go (&notify.Dispatcher{
		Queue: db, Senders: senders, Log: logger, Interval: cfg.OutboxInterval,
		// M3：Webhook 订阅管理——事件按订阅的 event_types 路由到各自 URL，
		// 签名密钥沿用全局 CHALKLINE_WEBHOOK_SECRET（凭据不落库）。
		Subs:          db,
		WebhookSecret: cfg.WebhookSecret,
	}).Run(ctx)
}

// envSMTPReady 报告环境变量静态配置是否齐全（仅用于启动日志提示）。
func envSMTPReady(cfg platform.Config) bool {
	return cfg.SMTPHost != "" && cfg.SMTPFrom != ""
}

// tailOutbox 尾随 outbox 新事件并发布到 SSE 总线（M3 实时推送）。
// 启动时定位到当前最大 id（只推增量）；产品归属在发布前解析，可见性过滤在 api 层。
func tailOutbox(ctx context.Context, db *store.DB, hub *events.Hub, interval time.Duration, logger *slog.Logger) {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	lastID, err := store.MaxOutboxID(ctx, db.Q())
	if err != nil {
		logger.Error("SSE 尾随启动失败：无法定位事件游标", "error", err)
		return
	}
	logger.Info("SSE 事件尾随启动", "interval", interval.String(), "cursor", lastID)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		rows, err := store.ListOutboxAfter(ctx, db.Q(), lastID, 100)
		if err != nil {
			logger.Error("SSE 尾随读取失败", "error", err)
			continue
		}
		for _, ev := range rows {
			productID, err := store.ProductIDOfSubject(ctx, db.Q(), ev.SubjectType, ev.SubjectID)
			if err != nil {
				productID = "" // 主体可能已被删除：仍推送，可见性过滤会兜底
			}
			hub.Publish(events.Event{
				ID: ev.ID, EventType: ev.EventType, SubjectType: ev.SubjectType,
				SubjectID: ev.SubjectID, ProductID: productID, Payload: ev.Payload,
			})
			lastID = ev.ID
		}
	}
}

// SPA 路由注册（web/src/app/routes.tsx）。
// 会话在 HttpOnly Cookie 中，前端无法同步判断，先探测 /auth/me 再决定放行。
// 权限判定一律由后端响应决定。
// 注：react-router v7（7.18）的 BrowserRouter 等 DOM 组件在包根导出；
// "./dom" 子路径仅含 RSC 水合辅助，故统一从包根导入。
import { useQuery } from '@tanstack/react-query'
import { Spin } from 'antd'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { lazy, Suspense, type ReactElement } from 'react'
import { useTranslation } from 'react-i18next'
import Layout from '../components/Layout'
import { probeSession } from '../shared/api'
import { useDisplayTimezone, useLocalePreference } from '../shared/preferences'
import AuditList from '../features/audit/List'
import Login from '../features/auth/Login'
import McpKeys from '../features/mcp/Keys'
import MyCredentials from '../features/credentials/My'
import Password from '../features/profile/Password'
import Profile from '../features/profile/Profile'
import ProviderConfigs from '../features/integrations/Providers'
import DocumentViewerPage from '../features/gates/DocumentViewer'
import ArtifactKindList from '../features/kinds/List'
import CurrentIterationPage from '../features/iterations/Current'
import IterationCurrentNode from '../features/iterations/CurrentNode'
import IterationDetail from '../features/iterations/Detail'
import ProductDetail from '../features/products/Detail'
import ProductList from '../features/products/List'
import ReviewQueue from '../features/reviews/Queue'
import SystemConfig from '../features/system/Config'
import TaskDetail from '../features/tasks/Detail'
import UserList from '../features/users/List'
import WorkflowList from '../features/workflows/List'

// 独立编辑窗口按需加载：编辑器体积较大，不进入控制台首屏包。
const ArtifactEditorPage = lazy(() => import('../features/editor/ArtifactEditor'))
const ArtifactDraftEditorPage = lazy(() => import('../features/editor/ArtifactDraftEditor'))
const TaskDescriptionEditorPage = lazy(() => import('../features/editor/TaskDescriptionEditor'))
const LocalEditorPage = lazy(() => import('../features/editor/LocalEditor'))

function EditorRoute({ children }: { children: ReactElement }) {
  return (
    <RequireAuth>
      <Suspense
        fallback={
          <div
            style={{
              minHeight: '100vh',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
            }}
          >
            <Spin size="large" />
          </div>
        }
      >
        {children}
      </Suspense>
    </RequireAuth>
  )
}

function RequireAuth({ children }: { children: ReactElement }) {
  const { t } = useTranslation('common')
  const { data, isPending, isError } = useQuery({
    queryKey: ['session'],
    queryFn: probeSession,
    retry: false,
  })
  // 已登录：读取并应用该用户的界面语言与个人时区偏好（按人独立、跨设备生效）；未登录不请求偏好。
  useLocalePreference(!!data)
  useDisplayTimezone(!!data)
  if (isPending) {
    return (
      <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Spin size="large" />
      </div>
    )
  }
  if (isError) {
    return (
      <div
        style={{
          minHeight: '100vh',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          color: '#8c8c8c',
        }}
      >
        {t('routes.disconnected')}
      </div>
    )
  }
  if (!data) return <Navigate to="/login" replace />
  return children
}

export default function AppRoutes() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<Login />} />
        {/* 文档全屏展示页：独立于控制台布局（无侧栏/顶栏），评审投屏用 */}
        <Route
          path="/documents/:scope/:workItemId/:artifactId"
          element={
            <RequireAuth>
              <DocumentViewerPage />
            </RequireAuth>
          }
        />
        {/* 独立文档编辑窗口：无侧栏/顶栏，所见即所得，保存后回写来源页（Issue #40） */}
        <Route
          path="/editor/artifact/:scope/:workItemId/:artifactId"
          element={
            <EditorRoute>
              <ArtifactEditorPage />
            </EditorRoute>
          }
        />
        <Route
          path="/editor/artifact-draft/:scope/:workItemId/:nodeId/:kind"
          element={
            <EditorRoute>
              <ArtifactDraftEditorPage />
            </EditorRoute>
          }
        />
        <Route
          path="/editor/task-description/:taskId"
          element={
            <EditorRoute>
              <TaskDescriptionEditorPage />
            </EditorRoute>
          }
        />
        <Route
          path="/editor/local/:sessionId"
          element={
            <EditorRoute>
              <LocalEditorPage />
            </EditorRoute>
          }
        />
        <Route
          element={
            <RequireAuth>
              <Layout />
            </RequireAuth>
          }
        >
          <Route path="/" element={<CurrentIterationPage />} />
          <Route path="/products" element={<ProductList />} />
          <Route path="/products/:id" element={<ProductDetail />} />
          <Route path="/iterations/:id" element={<IterationDetail />} />
          {/* 迭代详情题签走下级路径（progress / tasks / members / config），不带子路径 = 进度 */}
          <Route path="/iterations/:id/:tab" element={<IterationDetail />} />
          <Route path="/iterations/:id/node/:nodeId" element={<IterationCurrentNode />} />
          {/* 节点详情题签走下级路径（doc / tasks / history），不带子路径 = 当前文档 */}
          <Route path="/iterations/:id/node/:nodeId/:tab" element={<IterationCurrentNode />} />
          <Route path="/tasks/:id" element={<TaskDetail />} />
          <Route path="/reviews" element={<ReviewQueue />} />
          <Route path="/mcpconfig" element={<McpKeys />} />
          <Route path="/credentials" element={<MyCredentials />} />
          <Route path="/profile" element={<Profile />} />
          <Route path="/password" element={<Password />} />
          <Route path="/audit" element={<AuditList />} />
          <Route path="/system" element={<Navigate to="/system/smtp" replace />} />
          {/* 材料类型从系统配置迁到「流程配置」，旧深链保留重定向（静态段优先于 :tab） */}
          <Route path="/system/kinds" element={<Navigate to="/artifact-kinds" replace />} />
          <Route path="/system/:tab" element={<SystemConfig />} />
          <Route path="/artifact-kinds" element={<ArtifactKindList />} />
          {/* 旧路由保留重定向，避免已有链接与收藏失效 */}
          <Route path="/smtp" element={<Navigate to="/system/smtp" replace />} />
          <Route path="/ldap" element={<Navigate to="/system/ldap" replace />} />
          <Route path="/llm" element={<Navigate to="/system/llm" replace />} />
          <Route path="/webhooks" element={<Navigate to="/system/webhooks" replace />} />
          <Route path="/users" element={<UserList />} />
          <Route path="/workflows" element={<WorkflowList />} />
          <Route path="/integrations" element={<ProviderConfigs />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  )
}

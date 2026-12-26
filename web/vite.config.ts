import { fileURLToPath } from 'node:url'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// 开发期把 /api 与 /mcp 转发到本地 Go 后端（docs/modules/console.md）。
// 生产由 nginx 反代，前端产物只含静态文件。
export default defineConfig({
  plugins: [react()],
  // @milkdown/crepe 内部使用 Vue esm-bundler 构建：注入编译期特性开关，消掉开发态告警并便于构建裁剪。
  define: {
    __VUE_OPTIONS_API__: 'true',
    __VUE_PROD_DEVTOOLS__: 'false',
    __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: 'false',
  },
  resolve: {
    alias: {
      // Crepe 的代码块特性默认导入全部 CodeMirror 语言包：替换为轻量列表，避免构建内存峰值与体积膨胀。
      '@codemirror/language-data': fileURLToPath(
        new URL('./src/shared/codemirrorLanguages.ts', import.meta.url),
      ),
    },
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/mcp': 'http://localhost:8080',
    },
  },
})

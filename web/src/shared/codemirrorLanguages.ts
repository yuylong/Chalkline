// 构建期替换 @codemirror/language-data（见 vite.config.ts alias）：
// 该包会静态导入 150+ 语言包，显著推高构建内存与编辑器产物体积；
// 独立编辑窗口的代码块保留 CodeMirror 纯文本编辑能力，不预置语言高亮列表。
export const languages: never[] = []

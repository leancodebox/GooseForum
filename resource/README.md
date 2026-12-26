# 前端结构

Go 负责业务、认证授权、页面 payload、HTML/SEO 和静态资源服务。浏览器应用通过 pnpm workspace 组装以下包。

| 目录 | 包名 | 职责 |
| --- | --- | --- |
| apps/web | @gooseforum/web | 主站与后台双入口、主站导航与缓存、后台页面、Go/Vite 浏览器宿主 |
| packages/client | @gooseforum/client | 框架无关的 API、payload 协议、类型与翻译数据 |
| packages/markdown | @gooseforum/markdown | 主站与后台共用的 Markdown 解析、编辑辅助与排版样式 |
| packages/runtime | @gooseforum/runtime | React Context/hooks、导航接口、页面预加载、语言运行时 |
| packages/ui | @gooseforum/ui | shadcn 基础组件、通用工具、基础样式和语义 token 默认值 |
| packages/theme-default | @gooseforum/theme-default | 默认论坛主题的页面、业务组件、排版与主题样式 |
| templates | — | Go HTML、SEO 和 no-js 内容 |
| static/dist/react | — | 生产构建产物，沿用 /assets/react/ URL |

依赖方向：web → theme-default → runtime/client/ui；runtime → client；ui 不依赖论坛主题或业务 API。Vite 后台和浏览器 host 不导入 theme-default。主站可安装外部主题和插件，见[主题与插件开发指南](../docs/site-theme-plugin-design.md)。

`apps/web/src/host` 实现 Go 注入 payload、Vite 开发代理、浏览器 Cookie/主题状态及启动错误提示。`apps/web/src/site` 负责选用默认主题、导航、缓存与滚动；`apps/web/src/admin` 拥有独立后台。

UI 基础 CSS 不自动扫描整个仓库。默认主题和后台各自声明 Tailwind 来源并导入 UI 基础样式。主题专属样式不进入后台。主题包下的 test 包含页面及跨 runtime/UI 的集成回归；覆盖率继续统计拆分前的全部共享源码，避免目录迁移掩盖未覆盖代码。

从 resource 执行：

```sh
pnpm install --frozen-lockfile
pnpm dev             # client watch + web Vite，端口 3011
pnpm build           # 构建 client 与 web，再编译 Go 以嵌入产物
pnpm test            # client 与 React 测试
pnpm check:react:full
```

添加基础组件：`pnpm dlx shadcn@latest add <component> -c apps/web`。组件应落入 packages/ui；业务页面应留在对应主题或后台。

## CI 环境与排错

Node 版本固定在 `.node-version`，pnpm 版本固定在 `package.json` 的 `packageManager`；本地与 GitHub Actions 使用同一组版本。升级 pnpm 时须一并提交它生成的锁文件，包括包管理器自身的记录。提交依赖改动前运行 `pnpm install --frozen-lockfile`，不要通过取消 frozen 检查绕过版本或补丁配置不一致。

CI 仅构建一次生产资源，供 Go 嵌入测试和 React 包体预算检查复用。质量检查按步骤显示失败位置；浏览器测试失败时下载 `playwright-report` artifact，其中包含 HTML 报告及 `test-results` 的 trace、截图。完整本地检查使用 `pnpm check:react:full`（先完成依赖安装）。

浏览器用例从 `e2e/fixtures.ts` 导入 `test` 和 `expect`。该套测试仅启动 Vite，公共 fixture 提供全局状态接口、附件策略与静态图片；业务接口由各用例显式模拟，新加全局请求时也需要同步补齐。

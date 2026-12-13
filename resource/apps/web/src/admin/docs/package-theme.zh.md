### 从一个最小主题开始

在空目录里创建下面两个文件。GoHTML 和管理后台由核心维护，主题接管主站。示例只显示标题，请在测试站验证。

#### theme.json

`format` 和 `pageMajor` 都用 1。`id` 以小写字母开头，只含小写字母、数字和短横线，不能用 `default`。`fields` 生成管理表单，配置公开可见。

```json
{{manifest}}
```

#### assets/main.js

入口读取页面数据和主题设置。完整主题按 `page.component` 渲染页面，包内资源用相对路径。

```js
{{entry}}
```

### 开放插件点

可在声明中加入以下属性。主题还要读取 `bundle.slots`，负责加载和卸载插件；仅声明不会自动渲染。调用约定变化时递增 `contract`。

```json
"slots": [{ "id": "sidebar", "name": "Sidebar", "contract": 1 }]
```

### 打包与验证

```sh
zip -r theme.zip theme.json assets
```

在主题管理中检查 ZIP，确认安装、配置并启用后整页刷新。资源未就绪时重新同步。修改包后递增 `version`。在源码的 `resource/` 下运行 `pnpm build:theme`，可生成完整示例 `dist/official-site.zip`。

### 页面路径

- **浏览**：`/` `/search` `/members` `/links` `/sponsors`
- **帖子**：`/p/post/:id` `/p/post/:id/:postNo`
- **分类**：`/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **用户**：`/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **账号**：`/login` `/reset-password` `/oauth2/consent`
- **个人中心**：`/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **发布与管理**：`/publish` `/moderation` `/theme-preview`
- **不由主题处理**：`/admin` `/admin/*path` `/terms` `/privacy` `/activate`

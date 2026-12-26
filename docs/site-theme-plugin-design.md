# 主站主题与插件开发

主题负责渲染主站，插件扩展页面或指定位置。管理后台和 GoHTML 由核心维护。扩展在访客浏览器执行，只安装可信来源的包，公开设置中不要放密钥。

## 构建与安装

1. 在 `resource/` 安装依赖后运行 `pnpm build:theme`（需要 `zip`）。[构建脚本](../resource/scripts/build-theme.mjs)生成 `dist/official-site.zip` 和 `dist/notice.zip`。
2. 在 `/admin/themes` 检查、安装并启用主题。公告示例是该主题的专属插件，在插件管理中安装、填写公告内容并启用。
3. 整页刷新主站验证。多实例部署时检查[各节点的同步状态](cache-design.md#集群与配置同步)。需要恢复时可回滚至上一发布或切换内嵌主题。

ZIP 根目录放 `theme.json` 或 `plugin.json`，入口 ES 模块、样式和其他资源放在 `assets/`。包内引用使用相对路径。修改包后递增 `version`，不要用同版本覆盖不同内容。

## 主题入口

主题声明使用 `format: 1` 和 `pageMajor: 1`，指定 `id`、`name`、`version` 和 `entry`。可用 `styles` 引入样式、`fields` 声明设置、`slots` 声明插件位置。完整可构建的声明见上面的构建脚本。

[主站模板](../resource/templates/layout/app.gohtml)提供页面数据和当前发布的设置。下面的入口只展示页面类型，完整主题需要按页面类型渲染内容：

```js
const page = JSON.parse(document.getElementById('goose-payload').textContent)
const bundle = JSON.parse(document.getElementById('goose-site-bundle').textContent)
document.getElementById('goose-app').textContent = page.component
document.getElementById('goose-splash')?.remove()
```

主题读取 `bundle.settings`；位置声明本身不会渲染插件。主题须处理 `bundle.slots`，并在位置消失时卸载插件。字段按声明顺序生成表单，例如：

```json
{"fields":[{"key":"footerNote","type":"text","label":"侧栏页脚附言","maxLength":100}]}
```

## 插件兼容性

- 格式 1：主题专属包，保留 theme、slot、contract 和各主题版本的独立配置。
- 格式 2：不填 theme。全局插件设置 `"target":"global"`，省略 slot 和 contract。每个插件独立挂载到主站根节点外的容器，导出 `mount(container, {settings, signal})`，可异步返回清理函数。页面级生命周期，不随站内路由重新挂载。
- 格式 2：标准侧栏插件设置 `"target":"slot","slot":"sidebar","contract":1`。内嵌主题支持。外部主题在 sidebar 位置声明 `"standard":true` 并实现 sidebar v1 接口；同名位置不会自动兼容。主题专属插件占用时标准插件暂停，解除占用或换回兼容主题后恢复。全局插件使用保留的 @global 位置，由平台负责加载。

[示例插件声明](../resource/examples/notice/plugin.json)与[侧栏加载器](../resource/packages/theme-default/src/site/layout/sidebar-plugin.tsx)约定 sidebar 的 contract 为 1。插件 ES 模块导出 `mount(container, {settings, slotSettings, signal})`，可异步返回清理函数。每个挂载实例独立，卸载时中止 signal、移除容器与样式并调用清理函数。脚本加载或挂载失败时只移除该插件。其他主题自行定义挂载接口。当前只注入有启用插件的位置；未注入时按空位置处理。

参考[公告插件入口](../resource/examples/notice/assets/notice.js)。异步任务应响应 `signal`，清理函数移除自己创建的节点和监听器。

## 作者资料

可在 ZIP 内提供 `assets/about.json`，参考[主题资料](../resource/examples/official-site/about.json)和[插件资料](../resource/examples/notice/assets/about.json)。

- JSON 限 32 KiB，format 为 1。author 最多 100 个 Unicode 码点，summary 和位置 description 各最多 500 个。纯文本，不解析 HTML。作者信息由包提供，不代表官方认证。
- links 可选 homepage、source、docs、releases、demo、plugins。外链须为不带用户名和密码的 HTTPS URL，最长 2048 字节。后台不抓取远端内容。
- cover、desktop、mobile 是 ZIP 根目录相对路径，须在 assets/ 下。支持 PNG、JPEG、WebP，单图最多 3 MiB，宽高各不超过 4096，总像素不超过 800 万，前 128 KiB 内需能读取尺寸。截图仅为静态样例。
- slots 以主题声明的插件点 ID 为键，最多 64 项。每项可提供 description、desktop、mobile、docs 和 plugins。位置链接优先于主题链接。资料不会增加插件点，也不会改变兼容性或启停状态。

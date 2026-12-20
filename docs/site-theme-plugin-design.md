# 主站主题包与插件

## 站点插件（当前实现）

安装目录按站点列出，选择主题只影响兼容性预览、专属插件配置。启用状态和实际运行状态分开。全局插件在主站页面运行，不注入管理后台，不提供服务端执行能力。仅安装可信来源的代码。

- 格式 1：原有主题专属包，保留 theme、slot、contract 和各主题版本的独立配置。
- 格式 2：不填 theme。全局插件设置 `"target":"global"`，省略 slot 和 contract。每个插件独立挂载到主站根节点外的容器，导出 `mount(container, {settings, signal})`，可异步返回清理函数。页面级生命周期，不随站内路由重新挂载。
- 格式 2：标准侧栏插件设置 `"target":"slot","slot":"sidebar","contract":1`。内嵌主题支持。外部主题在 sidebar 位置声明 `"standard":true` 并实现 sidebar v1 接口；同名位置不会自动兼容。主题专属插件占用时标准插件暂停，解除占用或换回兼容主题后恢复。全局插件使用保留的 @global 位置，由平台负责加载。

格式 2 配置保存在 site_theme_plugins 的 @site 记录。管理 API 沿用 POST plugins，按插件包摘要及 generation 提交。action 为 disableAll 时停用该版本的所有绑定；remove 只允许卸载无启用引用的版本，移除目录项和绑定，保留位置设置、其他版本、私有原包与节点缓存。删除主题后也可管理遗留插件。以下早期方案中仅限主题的说明适用于格式 1。

后台流程见 [主题与插件管理页设计](theme-plugin-admin-design.md)。P7.1、P7.2 已支持按版本管理和展示作者资料；P7.3 增加以下只读检查，不更新目录、不广播：

- `POST /api/admin/appearance/inspect`：表单提交 kind、file，插件另传目标主题 digest。返回包身份、SHA-256、generation、阻断项或提示。确认安装时重新上传原文件，并带上 expectedDigest 和 generation。
- `POST /api/admin/appearance/check`：提交 action（activate 或 rollback）、digest、generation，回滚时带上目录中的 previousRevision。返回当前与候选生效配置、插件、预期 revision 和节点等待状态。确认时由原写接口重新校验。

## P7.2 作者资料

在主题或插件 ZIP 中增加可选的 `assets/about.json`，与入口脚本同属 assets。参考[主题资料](../resource/examples/official-site/about.json)和[插件资料](../resource/examples/notice/assets/about.json)。运行 `pnpm build:theme`（resource/ 下）生成主题 0.5.0 和公告插件 1.2.0。已有包增加资料后应升版，不能以同版本覆盖原 ZIP。

- JSON 限 32 KiB，format 为 1。author 最多 100 个 Unicode 码点，summary 和位置 description 各最多 500 个。纯文本，不解析 HTML。作者信息由包提供，不代表官方认证。
- links 可选 homepage、source、docs、releases、demo、plugins。外链须为不带用户名和密码的 HTTPS URL，最长 2048 字节。后台不抓取远端内容。
- cover、desktop、mobile 是 ZIP 根目录相对路径，须在 assets/ 下。支持 PNG、JPEG、WebP，单图最多 3 MiB，宽高各不超过 4096，总像素不超过 800 万，前 128 KiB 内需能读取尺寸。截图仅为静态样例。
- slots 以主题声明的插件点 ID 为键，最多 64 项。每项可提供 description、desktop、mobile、docs 和 plugins。位置链接优先于主题链接。资料不会增加插件点，也不会改变兼容性或启停状态。
- 后台两个列表接口通过 about[包摘要] 返回校验后的资料，位置详情在插件接口中提供。资料缺失不影响安装、发布和回滚。结构错误时忽略整份资料；单项链接、图片或文案不合规时隐藏该项并返回 invalid 提示。

## P6.3 插件运行与验收（Beta）

1. 在 resource/ 执行 `pnpm build:theme`，在 /admin/themes 安装 dist/official-site.zip **0.4.0**。旧版 0.3.0 只有声明，没有侧栏加载器。内嵌版不提供插件点。
2. 在 /admin/plugins 选择新版本，安装 dist/notice.zip **1.1.0**，设置公告内容、紧凑布局并启用。启用此主题后整页刷新，侧栏页脚上方出现公告。主站同源执行 JS，插件 CSS 作用于整个文档，只安装可信来源的包。管理页面不加载插件。
3. 改公告、停用、回滚、切到内嵌再切回，检查侧栏内容、节点 revision 和配置摘要。旧标签页继续使用原快照。执行 `TEST_THEME_ZIPS=1 go test ./app/service/sitebundle -run TestExamplePlugin -count=1` 可用上述产物验证独立缓存、静态路由与版本恢复。

[示例插件声明](../resource/examples/notice/plugin.json)与[侧栏加载器](../resource/packages/theme-default/src/site/layout/sidebar-plugin.tsx)约定 sidebar 的 contract 为 1。插件 ES 模块导出 `mount(container, {settings, slotSettings, signal})`，可异步返回清理函数。每个挂载实例独立，卸载时中止 signal、移除容器与样式并调用清理函数。脚本加载或挂载失败时只移除该插件。其他主题自行定义挂载接口。当前只注入有启用插件的位置；未注入时按空位置处理。

管理接口在 /api/admin/appearance 下：GET plugins?digest=主题摘要，POST plugins/install 使用 multipart 的 digest、generation、file，POST plugins 使用 JSON 的 digest、generation、plugin（插件摘要）、enabled、slotValues、values。插件包走私有附件存储，site_theme_plugins 按主题 ID 保存目录，按主题摘要隔离位置和插件设置。兼容性检查以 theme、slot、contract 为准。每主题最多 64 个插件包，单位置同时启用一个，multiple 暂不开放多选。

升级全部节点后再发布。心跳 pluginRuntime 和 pluginAssets 表示运行时支持与已预取的摘要。发布前确认目标资源已就绪，未就绪时返回 412，可手动重新同步。site_theme_release 增加 slots_json 和 bindings_json；公开配置与启用位置共同计算 settingsHash。管理写入推进 generation，仅公开内容变化推进 revision。回滚同时恢复插件绑定及配置。后文完整方案中的扩展事项不代表已实现。

## 当前可用的主题管理（P0～P5）

### 页面路径

- **浏览**：`/` `/search` `/members` `/links` `/sponsors`
- **帖子**：`/p/post/:id` `/p/post/:id/:postNo`
- **分类**：`/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **用户**：`/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **账号**：`/login` `/reset-password` `/oauth2/consent`
- **个人中心**：`/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **发布与管理**：`/publish` `/moderation` `/theme-preview`
- **不由主题处理**：`/admin` `/admin/*path` `/terms` `/privacy` `/activate`

### 安装与配置

在 resource/ 执行 `pnpm build:theme`（需要 zip 命令），产物为 `resource/dist/official-site.zip`。常规 `pnpm build` 仍生成随 Go 发布的官方资源。管理员进入 /admin/themes 安装 ZIP 后单独启用，下一次整页加载即可看到新主题。可回滚到上一次发布，或选择官方内嵌主题。使用中和回滚目标受删除保护。删除从目录移除记录，磁盘包保留供后续清理。

启动时迁移 site_theme_catalog，首次后台写入前可通过以下配置指定初始主题。保存后数据库成为权威来源。默认包目录为 storage/site-themes，可用 resource.themeDir 指定其他持久目录，路径相对进程工作目录。备份时同时保留数据库和包目录。

```toml
[resource]
siteTheme = "resource/dist/official-site.zip"
```

后台安装时，原始 ZIP 通过文件服务保存到当前私有附件存储，按原始 ZIP 的 SHA-256 寻址。各节点的 resource.themeDir 是独立的本地缓存。先解压到临时目录，再校验并原子改名为 `<sha256>/`。已有本地主题可继续使用，在后台重新上传原始 ZIP 后参与自动分发。卸载保留原包和缓存。

第三方可用任意框架。最小包包含根目录 theme.json 和 assets/main.js。资源路径使用 ASCII 字母、数字、下划线、连字符、点和目录分隔符，使用相对导入。可选 styles 数组按顺序加载包内 CSS，useSiteColors 为 true 时附加站点配色。声明示例

```json
{"format":1,"pageMajor":1,"id":"plain","name":"Plain","version":"1.0.0","entry":"assets/main.js"}
```

最小入口仅演示读取协议与完成首屏。实际主题按 page.component 选择页面，读取 page.props、page.layout 和 page.meta，普通链接交由浏览器整页加载。

```js
const page = JSON.parse(document.querySelector('#goose-payload').textContent)
const bundle = JSON.parse(document.querySelector('#goose-site-bundle').textContent)
const root = document.querySelector('#goose-app')
root.dataset.bundle = bundle.id
root.textContent = page.meta.title
document.querySelector('#goose-splash')?.remove()
```

下文为完整设计，配置表单、插件与能力协商属于后续工作。当前 settings 和 slots 为空对象。

首版允许同时安装多套主题，站长为全站选择一个生效版本。读者的明暗偏好继续独立保存。集群里所有服务实例追踪同一个发布目标。下文第六节定义节点上报、跨节点静态资源访问和发布验收。

## 1. 设计目标

站长可以直接安装一套编译好的主站，配置它提供的插件点，再切回官方主题。第三方作者只交付浏览器资源和声明文件。GoHTML 始终由官方维护，升级 Go 即可统一更新文档结构、SEO、首屏数据、加载失败提示和无脚本降级。

**每个主题拥有自己的插件体系。** GooseForum 认识包、位置、配置和启停状态。只有主题知道某个位置何时出现、接收哪些数据、如何调用插件。两个主题可以有同名位置、同名插件和完全不同的实现。主题也可以声明零个位置。

### P6 首版范围

交付物是第三方可独立使用的主题替换与插件接入规范、示例包和可重复的验收流程。用一个外部主题、一个单选位置、一个示例插件和零位置的内嵌主题验证即可。示例数量不构成协议限制，Go、GoHTML 和 Admin 不得按示例 ID 分支。下文的多选排序、多个插件替换和官方主题插件加载器属于后续扩展。

| 阶段 | 交付与边界 |
| --- | --- |
| P6.1 | 主题独立完成声明、配置、发布、切换和回滚。无插件也能完成验收 |
| P6.2 | Admin 按目标主题声明展示位置，支持上传插件包、校验兼容性、配置、启停。复用 P6.1 表单，不执行插件代码 |
| P6.3 | 主题作者提供位置调用约定和最小示例。验证发布快照、节点同步、浏览器加载、卸载与失败降级，不要求通用运行时 |

以杂志主题为例，站长在「首页头图」启用轮播，设置高度 320、间隔 5 秒。切到官方主题后，主站和插件列表都按官方主题运行。再切回杂志主题，轮播、图片顺序和间隔一起恢复。整个过程只有当前主题的选择发生变化。

## 2. 接入现有代码

| 已核对的实现 | 拟议改动 |
| --- | --- |
| [资源文件系统](../resource/embed.go) 在生产环境内嵌模板和静态文件 | 继续从官方文件系统解析所有模板。外部包使用独立静态路由，限定到包内的 assets 目录 |
| [资源注入](../app/http/controllers/forum/assets.go) 从一个 Vite manifest 解析 index.html 和布局 chunk | 保留官方 Vite 解析器。外部包直接声明已构建的入口与 CSS，两个来源都转换为有序的样式、预加载和模块 URL |
| [主站](../resource/templates/layout/app.gohtml) 和 [后台](../resource/templates/layout/admin.gohtml) 各有布局，[main.tsx](../resource/apps/web/src/main.tsx) 在浏览器内按页面动态导入两个区域 | 由 Go 根据最终渲染布局选择入口。主站与后台之间双向整页导航，确保目标文档带齐自身的入口和配置。区域内继续支持 SPA |
| [页面响应](../app/http/controllers/forum/render.go) 同时处理 HTML 和 X-Goose-Page | 在响应分支前取一次当前发布快照，入口与公开配置使用同一份快照 |
| [页面协议](../app/http/controllers/forum/payload.go) 当前版本 1.0，layout.theme 和 [themeservice](../app/service/themeservice/theme_service.go) 管理配色 | 新增独立的 siteBundle 描述资源包。保留读者明暗偏好。外部包默认自行配色，可通过 useSiteColors 选择加载站点配色 CSS |

后台、安装维护页和独立错误页使用官方资源。特别检查未登录访问后台时实际返回的登录页。提供固定的官方恢复入口，登录及返回后台的整条链路均使用内嵌资源，最终仍由服务端校验管理员权限。

## 3. 文件协议

ZIP 根目录放一份声明和一个 assets/ 目录。包内引用相对自身解析，入口为已编译的浏览器 ES module，动态 chunk、字体和图片由作者使用相对路径引用。构建工具可将 Vite manifest 转换成以下字段。Go 只读取声明并生成标签，不执行包内代码。

### theme.json

```json
{
  "format": 1,
  "id": "magazine",
  "name": "杂志主题",
  "version": "1.2.0",
  "pageMajor": 1,
  "entry": "assets/site.js",
  "styles": ["assets/site.css"],
  "useSiteColors": false,
  "fields": [
    {"key": "columns", "label": "首页列数", "type": "number", "min": 1, "max": 4, "default": 2}
  ],
  "slots": [
    {
      "id": "hero",
      "name": "首页头图",
      "contract": 1,
      "multiple": false,
      "fields": [
        {"key": "height", "label": "高度（像素）", "type": "number", "min": 120, "max": 600, "default": 320}
      ]
    },
    {"id": "aside", "name": "文章侧栏", "contract": 1, "multiple": true}
  ]
}
```

### plugin.json

```json
{
  "format": 1,
  "id": "carousel",
  "name": "轮播图",
  "version": "2.0.0",
  "theme": "magazine",
  "slot": "hero",
  "contract": 1,
  "entry": "assets/carousel.js",
  "styles": ["assets/carousel.css"],
  "fields": [
    {"key": "autoplay", "label": "自动播放", "type": "switch", "default": true},
    {"key": "interval", "label": "间隔（秒）", "type": "number", "min": 2, "max": 60, "default": 5},
    {"key": "slides", "label": "图片", "type": "list", "minItems": 1, "maxItems": 8,
      "fields": [
        {"key": "image", "label": "图片", "type": "image", "required": true},
        {"key": "alt", "label": "图片说明", "type": "text", "required": true, "maxLength": 100}
      ]}
  ]
}
```

### 标识和兼容性

- 主题 ID 全站唯一，插件 ID 在所属主题内唯一。位置 ID 在主题内唯一。ID 使用 `^[a-z][a-z0-9-]{0,63}$`，保留 `default` 作为官方主题。显示名称可改。每个插件版本绑定一个位置，每个主题内同一插件最多启用一次。
- format 是核心读取声明的版本。pageMajor 对应 PagePayload.version 的主版本。版本 1 内只做向后兼容的增量扩展。新增页面组件要提供未知组件的可用降级路径，例如整页进入官方视图。升级核心前检查已安装主题的页面协议。
- version 使用三段非负整数，标识构建版本。相同身份与版本只允许同一份内容。contract 是主题作者为每个位置定义的正整数。改变调用方式、必需上下文或卸载语义时递增。插件启用条件为 theme、slot、contract 三者完全匹配。主题小改版可以继续沿用原约定。
- slots、styles、fields 缺省为空数组，multiple 和 useSiteColors 缺省为 false。其余示例中的包身份、协议、入口及位置身份字段必填。拒绝未知格式、重复键、重复 ID 和无效默认值。停用的包可以保留到兼容版本恢复。

## 4. 后台与动态表单

主题设置的实施细节见 [P6.1 动态表单与配置发布](theme-settings-design.md)。配置按主题包摘要分版，已发布版本单独保留配置快照。以下位置与插件设置属于 P6.2 的接入范围。

「外观 → 主题」展示当前生效版本、已安装版本和兼容状态。选中一个主题即可进入它的设置和插件页，页面标题持续显示目标主题和是否在线。允许先配置未启用的主题。上传只完成安装。切换前列出即将启用、受阻和将退出运行的插件以及具体原因。

Admin 在侧栏「主题管理」下方提供独立的「插件」入口，默认展示当前主题，可切换查看其他版本而不改变线上主题，入口和插件页标题均标记 Beta。主题管理和主题设置不带 Beta。插件页始终显示目标主题和版本，按声明顺序展示位置，每行展示启停、名称、版本和设置。只有声明中存在的位置可供新增绑定。升级后丢失位置的插件在「待处理」中保留，不加载其资源。零位置主题显示作者未开放插件点，不影响主题启用。后续再支持单选替换与多选排序。

| 配置所属 | 示例 | 保存范围 |
| --- | --- | --- |
| 主题 fields | 首页列数 | 主题 ID + 包摘要 |
| 位置 fields | 头图高度 | 主题 ID + 位置 ID |
| 插件 fields | 轮播间隔和图片 | 主题 ID + 插件 ID |

三处共用后台表单和 Go 校验器。字段使用稳定 key、纯文本 label，可选 description、required、default。同层 key 唯一，限定 ASCII 字母开头的字母数字和下划线，最多 64 字符，拒绝原型相关保留键。后台控件文案走现有 i18n，包声明的显示文本直接转义展示。

| type | 值与约束 |
| --- | --- |
| text、textarea | 字符串，maxLength 按 Unicode 码点计，必填拒绝空白 |
| number | 有限数值，min、max 包含边界 |
| switch | 布尔值，false 是有效值 |
| select | options 为唯一 value 和 label 的对象数组，值为其中一个字符串 value |
| color | 六位十六进制 RGB，带 # |
| image | 通过后台图片上传选择公开图片，保存经服务端确认的资源引用，发布时解析成公开 URL |
| list | 有序对象数组，按 fields 校验每一项，支持增删排序及 minItems、maxItems，第一版限一层 |

服务端从已安装声明取得规则。缺失字段采用有效默认值，必填或有正下限的列表缺值时标记待配置。可选字段留空时省略，显式 false、0 和空数组按类型校验。拒绝未知提交字段、未知控件及类型转换。错误定位到如 `slides[1].alt`。已保存的旧值按旧版本保留，升级只复制同名且类型兼容的值并重新校验。表单只接受数据，站点密钥和存储凭据始终留在服务端。

## 5. 从 Go 到浏览器

主站 HTML 保留 #goose-payload 和 #goose-app。在 HTML 中额外输出经过脚本上下文安全编码的 application/json 节点 #goose-site-bundle。以下 URL 的摘要用短字符串代示。

```json
{
  "id": "magazine",
  "version": "1.2.0",
  "revision": 42,
  "settings": {"columns": 2},
  "slots": {
    "hero": {
      "settings": {"height": 320},
      "plugins": [{
        "id": "carousel",
        "version": "2.0.0",
        "entry": "/site-assets/abc123/assets/carousel.js",
        "styles": ["/site-assets/abc123/assets/carousel.css"],
        "settings": {"autoplay": true, "interval": 5, "slides": [{"image": "/images/cover.webp", "alt": "冬日封面"}]}
      }]
    },
    "aside": {"settings": {}, "plugins": []}
  }
}
```

1. Go 取一份已校验的快照，从中生成主站 CSS、入口、公开配置和版本。只下发当前启用且兼容的插件，按位置内顺序排列。后台文档不注入外部包。保留现有 no-store、Vary 和页面 HTTP 状态码。
2. 主题读取两个 JSON 节点，按 PagePayload.component 渲染到 #goose-app。首屏成功后移除 #goose-splash。官方加载页负责入口失败及超时提示，提供重试和本次使用内嵌主题的链接。单次回退只影响当前文档，跳过第三方插件并避免反复重试。
3. 主题决定何时加载插件。杂志主题可以在首页加载轮播样式，动态导入模块，调用 `mount(element, settings, context)`，离开首页时调用返回的清理函数。文章页无需下载轮播。其他主题可自行约定接口。主题负责捕获单插件加载及渲染失败，清理监听和样式，防止异步加载完成后挂到已离开的页面。
4. 普通整页链接即可使用。采用 SPA 的主题在 X-Goose-Page 请求中通过响应头 X-Goose-Site-Revision 比对初始 revision。版本不同或进入后台时交回整页导航，先处理未保存内容。旧页面继续使用初始配置，避免在运行中替换模块。单次官方回退页仅使用整页导航。
5. 保留 [DeploymentID](../resource/deployment.go) 表示程序构建。将 siteRevision 加入[站点状态快照](site-status.md)，主站比较版本并提供刷新或稍后处理，后台管理页按管理版本检查冲突。外部主题至少在 SPA 导航时检查版本。纯整页主题下次打开即生效。

## 6. 持久化与发布

数据库保存目录和发布版本。各实例共用论坛数据库、文件库和可访问的存储连接。管理端上传的 ZIP 使用私有附件写入目标。已安装主题使用原存储连接读取，旧站点默认启用内嵌主题。

| 逻辑表 | 主键或唯一键 | 内容 |
| --- | --- | --- |
| site_package | kind、theme_id、package_id、version | 摘要、已验证声明、安装人和时间。主题的 package_id 等于 theme_id |
| site_theme_profile | theme_id、theme_version | 配置 JSON，包含主题值、位置值、按顺序排列的插件 ID、锁定的插件版本、启停和插件值 |
| site_theme_state | 单例 | 当前主题 ID 和版本、管理写入序号 generation、线上 revision、上一份生效配置与包引用 |

官方包声明从内嵌资源读取，作为保留条目参与同一套配置和插件逻辑。旧站首次写入时初始化单例。generation 每次管理写入增加，revision 只在线上内容变化时递增。版本序号由数据库分配或在条件更新内累加。后台读取完整管理状态时同时返回 generation。

### 安装与启用

1. 管理员上传 ZIP，服务端在私有临时目录流式校验。初始建议限制压缩后 25 MiB、展开后 100 MiB、最多 2000 项、单份声明 256 KiB。按实际读取量执行。拒绝绝对路径、目录穿越、反斜杠、链接、特殊文件及规范化后重名。只接受根声明和 assets 下允许的脚本、CSS、图片、字体和 JSON。检查入口与样式存在、类型正确且均在包内。
2. 以包内容摘要为目录，完成校验后在同一文件系统原子移入 `data/site-packages/<sha256>/`，再登记索引。重复上传相同包返回原记录，同版本不同内容返回冲突。失败时清理本次私有临时文件，共享成品目录按引用清理。禁止包路径覆盖内嵌资源。
3. 新主题建立独立配置。插件上传要求所属主题已安装，默认关闭。编辑当前版本保存后立即生效，编辑其他版本仅修改其配置。激活前按目标版本计算完整结果，列出缺失资源、必填项、位置冲突和不兼容项。
4. 主题入口、页面协议或主题配置错误阻止发布。失效插件逐项列明，管理员可在同次提交中明确停用后继续。Go 同时验证目标版本和 generation，防止预检后有人更换设置。提交成功才替换本机快照。切换无需重启。

### 6.1 一次发布的内容

数据库单例持有 current 和 previous 两份完整发布快照。每份包含 revision、主题身份与包摘要、按位置排序的已启用插件及其包摘要、主题和位置及插件的生效值、所需协议版本。发布时展开默认值，保存规范化后的 JSON 字节及其 SHA-256（releaseDigest）。节点校验原始字节后解码，避免重新序列化带来差异。官方内嵌主题用保留来源 default，实际构建由节点 deploymentId 标识。

| 操作 | 管理 generation | 线上 revision |
| --- | --- | --- |
| 上传包、修改未启用主题、保存仅涉及停用插件的参数 | 变化 | 保持 |
| 切换主题、升级线上包、修改生效设置或插件顺序 | 变化 | 生效内容变化时加一 |
| 回滚至 previous | 变化 | 加一，重新生成快照 |
| 节点重启、重新拉取、手动重发通知 | 保持 | 保持 |

revision 表示站点发布次序，插件版本和主题版本各自独立。比较生效内容时排除 revision 和摘要自身。在一个事务中保存配置、发布快照和序号。节点仅凭 current 就能重建线上状态，禁止从随时可编辑的 profile 拼接运行数据。

### 6.2 跨节点资源访问

`cache.driver` 选择 memory 或 redis，统一使用 siteTheme.changed。数据库提交后刷新本机，Redis 模式额外通知同站点节点。启动、接收通知和每 60 至 65 秒校准时优先检查当前包，再预取其他已安装包。缺少本地资源时从文件服务下载并核验摘要。使用 /admin/themes 的「重新同步」可以提前触发校准。

已预取的包按目录中的摘要提供静态资源，即使节点仍在提供旧版 HTML，也可加载新资源。外部包启用或回滚前检查可见的其他 ready 节点，目录代次不一致、未上报、缺少目标包或 Redis 视图不完整时返回 412。失联或未注册的实例在预检范围之外。恢复内嵌主题可直接执行。

新旧包并存，浏览器打开旧标签页仍可加载旧 chunk。当前、上一份及任一保留配置引用的包一直保留。节点失联或观察不完整时暂停自动物理清理，首版只提供显式清理。滚动升级需先让所有接流量的节点支持静态路由和发布协议，再首次启用外部包。内嵌资源仍按程序升级流程保留旧构建。

### 6.3 接入集群感知

沿用 [cluster.Node](../app/service/cluster/cluster.go) 的协议 1，增加可选的 theme 字段。主题服务通过只读快照提供状态，组装在服务启动层完成。心跳只复制内存值。旧节点缺失字段时显示「未上报」。以下示例中，进程可接收请求，但加载第 42 版失败，仍提供第 41 版。摘要为简写。

```json
{
  "state": "ready",
  "theme": {
    "formats": [1],
    "pageMajors": [1],
    "observedRevision": 42,
    "applied": {
      "revision": 41,
      "releaseDigest": "8c21ac",
      "themeId": "magazine",
      "version": "1.2.0"
    },
    "fallback": false,
    "errorCode": "asset_missing"
  }
}
```

observedRevision 为最近读取到的数据库目标，applied 来自实际渲染快照。首次安装的官方默认状态为 revision 0。冷启动加载失败时 fallback 为 true、applied 为空，显示「内嵌兜底」。主动启用官方主题属于正常发布。读库失败保留上次观测值，报告 target_unavailable。其他错误码包括 incompatible_protocol、digest_mismatch、asset_missing、storage_unavailable 和 invalid_profile。恢复后清空错误。

1. **预检**。后台根据 generation、目标包、配置和已上报节点能力计算差异。当前请求节点检查完整文件和摘要。已知仍接流量的 ready 节点明确不兼容时阻止外部包激活。失联、缺报告或 Redis 不可读时展示覆盖范围未知。预检只反映采样时的能力及本机读取结果。始终允许恢复默认主题并关闭外部插件。
2. **提交**。所有改变线上内容的路径共用发布逻辑，重新检查目标和并发版本。提交后调用 [configbroadcast](../app/bundles/configbroadcast/broadcast.go) 的 siteTheme.changed 域，先刷新本机，再广播。响应分别返回 committed、revision、localApplied、notificationError。提交后通知失败时重发同一目标即可。客户端丢失响应先重读目标，避免重复回滚。
3. **应用**。启动、收到通知或周期校准时读取最新 current。核对协议、快照摘要、所需包与文件。构造完整候选后一次替换内存指针，拒绝旧 revision 覆盖较新快照。同版同摘要可跳过重复加载，同版异摘要报告异常。失败时保留旧快照，首次启动则使用官方兜底。下次校准重试失败目标。启动门放行前完成首次装载或兜底。
4. **反馈**。应用结果随下一轮 10 秒心跳上报。漏收通知的节点由现有 60 至 65 秒周期校准。后台以数据库 current 为基准，按实例 ID 对照最新报告。重启生成的新实例独立计数。A → B → A 快速切换时允许直接追到最后一版。

### 6.4 后台如何判定结果

外观页读取 GET /appearance 的目标 revision、releaseDigest 与现有 GET /cluster/nodes。两个页面共用同一判定逻辑。外观页展示本次发布进度，集群页增加实际主题、版本、发布序号及错误原因。观察期间每 10 秒刷新两份数据，目标变化时更新基准。若节点报告的版本领先，重新读取目标再判断。

| 节点观测 | 展示与统计 |
| --- | --- |
| starting、draining、stopped | 按生命周期单列 |
| 失联、本机心跳过期或报告不完整 | 标明未知范围，保留最后已知信息 |
| ready，缺少 theme | 未上报 |
| ready，fallback 或 errorCode 非空 | 兜底或异常，同时列出实际使用版本 |
| ready，应用版本落后 | 等待同步，超过 90 秒仍落后提示检查 |
| ready，同版不同摘要 | 内容异常 |
| ready，版本和摘要均匹配 | 已应用 |

超时按后台连续观察同一目标的时间计算。只对已观察的 ready 实例计数，零实例展示「暂无可确认节点」。例如「目标 42，已应用 2/3，1 个加载失败，另有 1 个失联」。memory 模式直接读取本机快照。发布成功表示服务端已选择该快照，浏览器脚本执行结果另由页面测试验证。

### 一致性与回滚

- 在写入前准备候选快照。将 generation 条件更新、关联配置变更和上一份线上状态的保存放在同一短事务。冲突返回 409 并要求重读。内存按 revision 单调更新，避免较早请求覆盖新值。读取页面只访问不可变快照，禁止逐请求读取 ZIP、解析声明或查询插件表。
- 复用[配置广播](config-change-broadcast-design.md)的订阅与定期校准机制，新增独立资源配置域。其他节点收到信号后读取最新完整状态。加载失败继续使用上一份可用快照并记录原因，冷启动失败使用内嵌主题和空插件集。后台显示期望版本与本机实际版本，允许重新加载。
- 同一主题升级时从旧配置生成新版本配置，旧版本仍可选。插件升级需显式切换锁定版本。切换主题恢复该主题选定版本的原配置。快速回滚恢复上一次线上发布的整份配置和依赖版本，并生成新 revision。后台显示回滚将覆盖的配置差异。程序升级后仍需重新校验页面协议。
- 禁止删除内嵌主题、线上版本、上一份快照或其他配置引用的包。卸载前展示引用和配置删除范围。解除引用后先移除管理索引，旧摘要资源建议保留 7 天供旧页面加载，运维清理时再次检查引用。备份数据库、包目录及上传图片，恢复后核验摘要与引用。
- 静态 URL 为 `/site-assets/<sha256>/assets/...`，限定到已发布的资源目录，关闭目录列表，使用明确 MIME、nosniff 和长期 immutable 缓存。相同摘要始终返回相同内容。HTML 和配置不进入长期静态缓存。检查现有 PWA 对入口和版本路径的处理。

## 7. 管理接口与权限

以下路径相对现有 adminApi 分组。沿用 SessionAuthCheck、CheckWritableAccount、permission.Admin 和项目响应封装。所有管理写入校验 generation，上传放在 multipart 表单中，其他写入使用 JSON。校验失败返回稳定错误码、目标 ID 和字段路径。

| 方法与路径 | 输入及结果 |
| --- | --- |
| GET /appearance | 返回包目录、当前选择、目标 revision 和 releaseDigest、本机实际版本、generation 和回滚目标 |
| POST /appearance/resync | 指定预期 revision，目标仍匹配时刷新本机并重发通知，不改发布内容 |
| GET /appearance/profile | 按 themeId、version 返回声明、配置、位置顺序及兼容诊断 |
| POST /appearance/install | file，返回身份、摘要、兼容状态，保留既有启用选择 |
| POST /appearance/profile | themeId、version、完整 profile，统一处理设置、插件版本选择、启停和排序 |
| POST /appearance/check | themeId、version，返回当前与候选差异、阻断原因、需停用的插件及 generation |
| POST /appearance/activate | themeId、version、disablePluginIds，服务端重新检查并提交 |
| POST /appearance/rollback | 预期的回滚目标 revision，恢复前重新校验资源与配置 |
| POST /appearance/remove | 指定完整包身份，返回引用冲突或卸载结果 |

例如对 generation 17 的站点，切换杂志主题时显式停用旧版侧栏插件：

```json
{"generation":17,"themeId":"magazine","version":"1.2.0","disablePluginIds":["old-aside"]}
```

同源前端包拥有访问当前用户可用接口的能力。站长安装即信任代码，后台展示来源说明、摘要、目标主题和版本。独立后台入口方便恢复，权限仍由各业务接口强制校验。后台管理页只渲染声明数据。安装、发布、停用和回滚记录操作人、时间、对象、版本及结果。预检只解析数据，运行效果在测试站验证。

## 8. 分工与验收

[集群感知](cluster-awareness-design.md)已提供节点身份和心跳。首个交付切片用内嵌主题与一套无插件外部主题跑通以下双实例演练，再接动态表单与插件。

1. A、B 共用数据库、文件服务和 Redis，分别使用独立缓存目录。A 安装并发布，交叉请求两套 JS、CSS 和懒加载文件。
2. B 漏收广播后由周期校准追上。模拟 B 缓存目录不可写，检查心跳、发布预检与手动恢复。
3. 发布 42 后回滚到 43，向 B 重放旧通知，确认 43 持续生效。重启 B、清空测试 Redis、模拟旧程序缺少 theme 字段，验证未知状态及重注册。
4. 保持主题版本不变，只修改一个插件设置。确认 revision 增加，已打开的编辑器保留输入，下一次整页请求使用新配置。两个管理员同时提交时只有一个 generation 生效。

| 顺序 | 交付 | 验收标准 |
| --- | --- | --- |
| 1. 主站资源选择 | 官方模板、内嵌包适配器、外部入口与静态路由 | 一个纯 JS 测试主题独立打开首页和帖子页，后台直达、登录、退出及恢复可用。检查 SEO、无脚本、404、暗色和移动端 |
| 2. 管理与发布 | 安装、表单、快照、切换和回滚 | 安装后线上无变化，配置后启用，A → B → A 恢复。两个管理员并发保存仅一个成功。刷新失败、重启和多节点校准均有覆盖 |
| 3. 插件对接 | 外部主题提供一个位置和一个独立插件包 | 按下述流程验证兼容、启停、隔离和恢复。插件报错时主站可用，离开页面时卸载 |
| 4. 升级验证 | 旧版兼容、诊断及版本保留 | 删除位置、修改字段类型、缺少 chunk、无效 ZIP、普通用户写入、旧标签页、回滚后恢复旧设置均有测试 |

### 第三方接入验收

1. 作者仅凭文档提供 theme.json、plugin.json 和各自的资源 ZIP，写明位置上下文、入口调用和清理方式。站长无需修改 Go、Admin 或重新编译官方前端。
2. 安装外部主题和示例插件。分别改错 theme、slot、contract，确认后台逐项说明不匹配原因，无法启用且不影响线上。恢复正确声明后配置并启用。
3. 在两个节点确认同一发布版本、资源和配置。停用后新页面不请求插件资源，重新启用保留配置。
4. 切回内嵌主题，新页面不注入原插件配置、不请求其资源。再切回外部主题，绑定、启用状态和配置恢复。回滚时两节点恢复同一份主题和插件快照。

实施时按仓库要求实测普通主题列表与详情改前、改后的 SQL 数量，目标为新增查询 0。新增索引按实际管理查询检查执行计划。校验旧库升级、字段默认值、权限及并发，再执行相关 Go 测试、前端类型检查、包边界检查、国际化检查和浏览器交互测试。

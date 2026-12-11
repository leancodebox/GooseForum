# 主站主题包与主题专属插件

设计提案，供主站、后台和插件开发者共同实现。下文的包格式、接口和数据表均为拟议的 v1 协议。

## 1. 设计目标

站长可以直接安装一套编译好的主站，配置它提供的插件点，再切回官方主题。第三方作者只交付浏览器资源和声明文件。GoHTML 始终由官方维护，升级 Go 即可统一更新文档结构、SEO、首屏数据、加载失败提示和无脚本降级。

**每个主题拥有自己的插件体系。** GooseForum 认识包、位置、配置和启停状态。只有主题知道某个位置何时出现、接收哪些数据、如何调用插件。两个主题可以有同名位置、同名插件和完全不同的实现。主题也可以声明零个位置。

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

「外观 → 主题」展示当前生效版本、已安装版本和兼容状态。选中一个主题即可进入它的设置和插件页，页面标题持续显示目标主题和是否在线。允许先配置未启用的主题。上传只完成安装。切换前列出即将启用、受阻和将退出运行的插件以及具体原因。

「外观 → 插件」按声明顺序展示位置，每行展示启停、名称、版本和设置。单选位置切换插件时，一次提交替换原选择。多选位置支持排序，保存完整顺序。只有声明中存在的位置可供新增绑定。升级后丢失位置的插件在「待处理」中保留，可停用、升级或卸载。零位置主题显示作者未开放插件点。

| 配置所属 | 示例 | 保存范围 |
| --- | --- | --- |
| 主题 fields | 首页列数 | 主题 ID |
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

首版采用本地持久目录，集群使用所有节点可读的同一持久卷。数据库保存包索引和配置。已有站点缺少记录时直接采用内嵌 default 和空插件集。保留现有配色设置与缓存。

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
| GET /appearance | 返回包目录、当前选择、实际生效版本、generation 和回滚目标 |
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

前置阶段先完成[集群感知与配置生效状态](cluster-awareness-design.md)。多实例发布复用节点身份、能力和配置域报告。外观页分别展示数据库目标、各节点实际版本和回退原因。后台提交成功后按最近上报的节点跟踪应用进度。

| 顺序 | 交付 | 验收标准 |
| --- | --- | --- |
| 1. 主站资源选择 | 官方模板、内嵌包适配器、外部入口与静态路由 | 一个纯 JS 测试主题独立打开首页和帖子页，后台直达、登录、退出及恢复可用。检查 SEO、无脚本、404、暗色和移动端 |
| 2. 管理与发布 | 安装、表单、快照、切换和回滚 | 安装后线上无变化，配置后启用，A → B → A 恢复。两个管理员并发保存仅一个成功。刷新失败、重启和多节点校准均有覆盖 |
| 3. 插件对接 | 官方主题声明自身位置，第三方主题实现自己的轮播约定 | 两套主题使用同名位置但不同 contract，各自加载正确插件。测试零位置、单选替换、多选排序、插件报错和页面离开时卸载 |
| 4. 升级验证 | 旧版兼容、诊断及版本保留 | 删除位置、修改字段类型、缺少 chunk、无效 ZIP、普通用户写入、旧标签页、回滚后恢复旧设置均有测试 |

插件开发可立即围绕「主题 ID、位置 ID、位置协议版本、公开配置和资源 URL」对接。官方 React 插件加载器放在默认主题包内。管理表单放在 apps/web 的 admin 区，公共声明类型放在共享 contracts。Go 端将声明解析、配置校验和发布快照集中于独立服务，渲染层只消费快照。

实施时按仓库要求实测普通主题列表与详情改前、改后的 SQL 数量，目标为新增查询 0。新增索引按实际管理查询检查执行计划。校验旧库升级、字段默认值、权限及并发，再执行相关 Go 测试、前端类型检查、包边界检查、国际化检查和浏览器交互测试。

# P6.1 主题动态表单与配置发布

基于 [P0～P5 的主题管理](site-theme-plugin-design.md) 增加主题设置。可在 resource/ 执行 `pnpm build:theme`，安装 dist/official-site.zip 0.2.0，修改「侧栏页脚附言」后整页刷新验证。内嵌主题仍然无需配置。

## 1. 站长操作

在「设置 → 主题管理」里，声明了 fields 的版本显示「设置」。点击打开弹窗，URL 使用 `/admin/themes?digest=<sha256>`。关闭时确认未保存的更改，手机单列，列表项可用上下移按钮排序。

| 当前情况 | 主操作 | 结果 |
| --- | --- | --- |
| 未启用 | 保存设置 | 只保存该包的值，之后启用时发布 |
| 使用中 | 保存并发布 | 有变化时生成一次全站发布，显示逐节点进度 |
| 安装后缺必填值 | 去配置 | 允许安装，完整校验通过后可启用 |
| 恢复默认 | 重置本页输入 | 保存前可取消，有必填缺口时提示补齐 |
| 本机缺包或处于异常回退 | 重新同步 | 加载到匹配的声明后开放编辑，保留恢复内嵌主题的路径 |

设置页打开时固定目标摘要和 generation。后台轮询发现新版本时提示重新加载，保留编辑内容。若编辑期间目标从未启用变成使用中，旧表单提交返回冲突，避免一次普通保存意外发布。首版无需单独的草稿表、预览服务或发布任务。

## 2. 主题作者协议

延用 format 1，在 theme.json 根上增加可选 fields。作者顺序就是控件顺序。省略或空数组表示没有设置。以下是一个可独立实现的示例。

```json
{
  "format": 1,
  "id": "magazine",
  "name": "杂志主题",
  "version": "1.2.0",
  "pageMajor": 1,
  "entry": "assets/site.js",
  "fields": [
    {"key":"columns","type":"select","label":"首页列数","default":"2","options":[
      {"value":"2","label":"两列"},{"value":"3","label":"三列"}
    ]},
    {"key":"showAuthor","type":"switch","label":"显示作者","default":true},
    {"key":"featured","type":"list","label":"精选条目","maxItems":6,"default":[],"fields":[
      {"key":"title","type":"text","label":"标题","required":true,"maxLength":60},
      {"key":"cover","type":"image","label":"封面"}
    ]}
  ]
}
```

主题在启动时从现有 `#goose-site-bundle` 获取已解析的公开值，自己的 JS 决定如何使用。字段描述、管理权限及文件存储信息只在后台传输。一个普通入口就能读取这些值：

```js
const { settings } = JSON.parse(document.getElementById('goose-site-bundle').textContent)
document.getElementById('goose-app').style.setProperty('--columns', settings.columns ?? '2')
```

### 字段语义

每项必需 key、type、label。可选 description、required、default。key 同层唯一，匹配 `^[A-Za-z][A-Za-z0-9_]{0,63}$`，拒绝 constructor、prototype、__proto__。label 和 description 只按纯文本显示，后台控件与报错走现有 i18n。后台只解析声明，禁止执行主题提供的表达式、HTML 或组件。

| type | 输入与规范化 |
| --- | --- |
| text、textarea | 字符串，maxLength 按 Unicode 码点计。必填拒绝纯空白，其他输入保留原文 |
| number | JSON 有限数值，min、max 包含边界，拒绝数字字符串 |
| switch | 布尔值。false 是有效值，required 表示必须提供值 |
| select | 非空 options 数组，value 为互异的非空字符串，label 为纯文本，提交 value |
| color | 六位 RGB 字符串，带 #，统一转小写 |
| image | 复用后台图片上传。编辑态保存服务端可验证的公开图片引用，发布态解析为公开 URL。上传后可替换、清除 |
| list | 有序对象数组，minItems、maxItems 含边界，子项使用同一校验器，首版禁止列表嵌套 |

安装和保存分两次校验。安装时检查声明结构、重复键、未知类型、约束范围和每个已声明的默认值。必填字段允许没有默认值。保存时 Go 从已安装包取得声明，拒绝未知字段、重复键、类型不匹配及越界值，逐项校验列表，返回具体路径。默认值与输入采用同一套规则，图片默认值首版只允许省略。

缺键时依次使用声明默认值、可选省略、必填报错。可选字段显式 null 表示清除并覆盖默认值，公开结果省略该键。恢复默认删除覆盖值。保留 false、0、空字符串和空数组各自的类型语义。required 列表至少一项。建议首版限制字段总数 64、单个列表最多 50 项、单份设置编码后 64 KiB，展开默认值与解析图片后再次检查。禁止填写密钥，所有生效值对访客公开。

## 3. 接口

沿用 `/api/admin/appearance`、permission.Admin 和现有响应封装。以下示例省略外层响应，摘要以短字符串代示。

- GET /appearance 增加每个包的 hasFields、needsSetup，另返回 previousRevision。列表请求读取本地摘要信息，字段定义在打开设置时获取。
- GET /appearance/profile?digest=abc 返回下例数据。接口按摘要查找已安装版本，声明取自本机已校验的 theme.json。编辑值与字段定义按同一代次读取。

```json
{
  "digest":"abc","generation":17,"active":true,"revision":42,
  "fields":[{"key":"showAuthor","type":"switch","label":"显示作者","default":true}],
  "values":{"showAuthor":false}
}
```

- POST /appearance/profile 提交完整覆盖值，mode 为 save 或 publish。服务端检查 mode 与目标当前启用状态相符。POST /appearance/activate 读取该包最近保存的设置并校验。POST /appearance/rollback 携带 generation 和预期 previousRevision，服务端用保存的上一份发布恢复。

```json
{"digest":"abc","generation":17,"mode":"publish","values":{"showAuthor":true}}
```

保存成功返回最新主题目录，与启用接口一致。无效输入返回 422，params 示例为 `{"path":"featured[1].title","code":"required"}`。版本冲突返回 409，发布预检沿用 412。已提交但广播异常时通过节点状态查看进度，可手动重新同步。

## 4. 保存与回滚

现有 [目录表](../app/models/forum/themecatalog/catalog.go) 只有一条记录，catalog 列为 text。将每个主题版本的整份配置追加到目录 JSON 会使目录随安装数量增长，也容易超过 MySQL TEXT 的容量。建议新增两张按需写入的表：

| 表 | 键与内容 |
| --- | --- |
| site_theme_profile | digest 主键，values_json 存归一化覆盖值。每个安装版本一条 |
| site_theme_release | revision 主键，digest、values_json、settings_json、settings_hash。分别保存可恢复的输入、完整公开结果及其摘要 |

两张表使用现有 GORM 迁移注册。JSON 文本按数据库方言选择足够容量，版本字段按现有 uint64，摘要为 64 字符。目录保留 active、previous 和 revision，增加可选 previousRevision。只保留当前与上次生效记录。无历史记录时读取旧目录并采用空设置；首次覆盖旧发布时在同一事务中补齐旧快照。旧版 previous 仅含摘要时沿用原回滚路径一次。内嵌 default 也可作为快照来源，settings 默认空对象。

内嵌主题使用保留键 `default` 代替 digest，由 Go 提供随程序编译的字段声明，不经过 ZIP 查找。未声明字段时保留现有内嵌页面输出；接入设置后才为内嵌页输出同名 JSON 节点。异常回退时不得注入外部包的设置。previousRevision 用 null 表示无历史，0 是有效的初始版本。

保存流程如下：

1. 在事务外按固定包摘要读取声明，校验设置、解析图片、展开默认值并生成规范化 JSON。对象键稳定排序，列表顺序保留。对最终公开字节计算 SHA-256。所有节点直接使用同一份公开结果。
2. 改造目录仓储的条件更新，让 generation 校验、覆盖值、发布记录和目录更新在同一个短事务提交。并发冲突全部回滚。完全相同的重复保存直接返回当前值。仅覆盖值变化但公开结果相同时只增加 generation。
3. 使用中主题的有效变化使 revision 加一。将原生效版本移到 previousRevision，写入新快照。后台在主题列表上方提供独立的「回滚到 r42」操作，允许 active 与 previous 是同一摘要。回滚发布新序号，同时把目标版本的覆盖值恢复到 profile，避免设置页和线上展示不一致。若目标有更新的未启用设置，确认框明确提示将覆盖它们。
4. 卸载同时删除对应 profile。禁止删除当前及上一次发布引用的主题包。图片使用后台上传时登记的 admin_upload 引用，输入为 objectName，发布时批量校验并生成 /file/img/ 路径。切换 A → B → A 时恢复 A 的设置。打开未配置的非活动版本时，若当前主题 ID 相同，GET profile 可返回 copyFrom 和 compatible。可手动复制同名、同类型且通过新版约束的覆盖值，保存时完整复核。

| 操作 | generation | revision | 线上列数 | 可回滚 |
| --- | --- | --- | --- | --- |
| 已启用杂志主题 | 17 | 42 | 两列 | 之前的主题 |
| 改为三列 | 18 | 43 | 三列 | r42 两列 |
| 在另一套未启用主题保存设置 | 19 | 43 | 三列 | r42 两列 |
| 回滚到 r42 | 20 | 44 | 两列 | r43 三列 |

## 5. 节点与页面

- 提交后复用 P5 的 siteTheme.changed。按同一代次读取目录与发布数据，可通过一次联合读取或读取后复核 generation 实现。缓存命中时只替换设置，直接复用已校验的资源。热路径从内存取一次包含入口和 settings 的快照，普通列表与详情新增查询目标为零。
- 心跳新增 settingsHash 和配置协议能力。后台按 revision、digest、settingsHash 比对实际状态。仅修改未启用主题时单独显示目录同步进度，正在使用的配置仍可显示「已应用」。节点失败时保留上次真实生效的三项值，报告 settings 错误，冷启动使用内嵌兜底。旧节点缺少能力时显示未支持，集群升级完成后开放配置发布。
- GoHTML 用经过 HTML 脚本上下文安全编码的 JSON 注入 `#goose-site-bundle`，覆盖现有 settings 占位。测试引号、换行、Unicode 与闭合 script 字符串。已有页面下次整页加载生效，保留正在编辑的内容。
- P5 已安装的包可能带有此前被忽略的 fields。升级时保留原来可访问的页面，声明不兼容则在管理端标记，修复声明或安装新版本后开放设置。没有 fields 的老包继续按现有逻辑启用和回滚。

## 6. 开发边界与验收

P6.1 以零插件的主题替换和配置发布为独立验收目标。只提取可复用的表单与校验逻辑，不引入插件安装、挂载或占位菜单。后续「插件 Beta」使用同一套协议，范围见[总方案](site-theme-plugin-design.md)。

公共字段类型放在 packages/client，后台渲染器仅接收 fields、values、errors、onChange，Go 校验器只负责声明、输入和错误路径。P6.2 可复用它们处理位置和插件设置。与插件开发者先对齐字段类型、缺值语义、图片引用及错误路径，挂载和生命周期留给主题自己定义。

官方外部主题的声明由 resource/scripts/build-theme.mjs 生成。内嵌版未声明 fields，保持原有加载方式。

验收覆盖八类字段、键冲突、超限、图片替换、列表排序、恢复默认、保存冲突、非管理员拒绝、同包回滚、恢复旧版、重启、漏广播校准、节点设置加载失败与恢复。桌面和手机实测管理页，双节点核对 HTML 与心跳中的生效版本。数据库覆盖旧库升级及 SQLite、MySQL、PostgreSQL 的文本容量，按仓库要求比较普通主题列表和详情的查询数。

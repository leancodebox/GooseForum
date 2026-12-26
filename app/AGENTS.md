# 后端开发

## 职责与边界

- http/controllers/、http/middleware/、http/routes/：请求转换、认证、响应和路由装配。
- service/：业务规则与流程协调。
- models/：数据模型和数据库访问，具体约定见 models/AGENTS.md。
- bundles/：配置、连接、分页、缓存等基础能力。
- migration/ 与 service/datamigration/：结构及业务数据迁移，沿用现有注册流程。
- console/：服务启动及 CLI。

数据库查询与更新封装到所属 model 包的 repository 方法，service 调用这些方法协调业务，普通业务 service 和 HTTP 层不获取数据库连接、不传递 `*gorm.DB`、不编写 SQL 或开启事务；可用 `errors.Is` 判断 `gorm.ErrRecordNotFound`。数据迁移、基础设施初始化与测试除外。

复用现有权限、账号限制、结构化消息和缓存失效入口；修改共享写入行为时检查浏览器、管理后台及 Agent API 等调用路径。

## 配置、缓存与异步任务

运行时配置先查 preferences；后台站点设置先查 pageConfig 和 hotdataserve，更新设置时沿用对应缓存失效方法。

- 优先复用现有缓存，明确数据来源、有效期和失效入口。区分进程内与跨实例共享状态，检查各写入路径更新后其他实例能否读到新值。
- 搜索索引等附加能力失败时不阻塞核心流程。外部调用明确超时和失败处理。
- 异步任务优先复用现有事件机制，检查并发上限、积压与重复执行。按业务判断能否丢失，不单为断电保护引入持久化任务或恢复机制。

## 验证

验证按范围运行 `go test ./path/to/package -run TestName` 或 `go test ./...`；在仓库根目录构建 `go build -ldflags="-w -s" .`。数据库共享行为需考虑 SQLite、MySQL 和 PostgreSQL 的差异，不能把单一数据库的结果当成全部支持已验证。

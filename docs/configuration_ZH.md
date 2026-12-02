# GooseForum 配置文档

[中文](configuration_ZH.md) | [English](configuration.md)

本文档说明 GooseForum 的主要配置选项。GooseForum 启动时会自动检查执行目录下是否存在 `config.toml` 文件，如果不存在则会自动创建一个默认配置文件。

## 📋 配置文件结构

配置文件采用 TOML 格式，包含以下主要部分：

- `[app]` - 应用基础配置
- `[server]` - 服务器配置
- `[authsession]` - 登录会话有效期
- `[cache]` - 可替换业务缓存后端
- `[db]` - 数据库配置
- `[storage]` - 文件存储配置
- `[log]` - 日志配置

## 🔧 详细配置说明

### [app] 应用配置

```toml
[app]
env = "production"              # 运行环境: local, production
debug = false                   # 调试模式，可选覆盖项
cdn_url = ""                    # CDN 域名
```

**配置说明：**
- `env`: 影响某些加载逻辑，生产环境建议保持 `production`
- `debug`: 可选覆盖项；不配置时 `local` 默认开启，其他环境默认关闭。开启后会输出更详细的日志信息
- `cdn_url`: CDN 域名，用于静态资源加速

### [server] 服务器配置

```toml
[server]
url = "http://localhost"        # 站点基础 URL
port = 5234                     # 监听端口
readHeaderTimeoutSeconds = 10   # 请求头读取超时
readTimeoutSeconds = 60         # 完整请求读取超时（包括上传体）
writeTimeoutSeconds = 60        # 响应写入超时
idleTimeoutSeconds = 120        # Keep-Alive 空闲超时
```

**配置说明：**
- `url`: 影响 RSS、Sitemap 等功能返回的 URL 地址
- `port`: 服务监听端口，默认 5234
- 四个超时项单位均为秒，设为 `0` 表示不限制；慢速上传至少需要在 `readTimeoutSeconds` 内完成

### [authsession] 登录会话配置

```toml
[authsession]
validTime = 604800 # 滑动会话有效期（秒）
```

**配置说明：**
- `validTime`: 会话有效期，默认 604800 秒（7 天）；剩余不足 1 天时延期。旧配置中的 `jwtopt.validTime` 仍受支持。
- 认证结果最多缓存 15 秒。退出和撤销会清除对应会话快照。改密会推进账号版本，每次认证都会检查当前版本。使用 `cache.driver = "redis"` 时，Redis 配置相同的实例和 CLI 命令共享失效结果。`memory` 用于单实例部署。升级原专用会话缓存时请统一切换全部实例，见[登录会话缓存](cache-design.md#登录会话缓存)。

### [cache] 缓存配置

```toml
[cache]
driver = "memory"
```

默认使用 `memory`。多个 GooseForum 实例需要共享业务缓存时，使用相同的 Redis 7.4 或更新版本的服务地址和前缀。

```toml
[cache]
driver = "redis"

[cache.redis]
url = "redis://127.0.0.1:6379/0"
prefix = "gooseforum"
```

示例中的 URL 和前缀为默认值。不同论坛或环境使用不同的前缀。
URL 支持认证和使用 `rediss://` 连接 TLS。启动时校验并固定后端，修改后需重启。
所选后端用于业务缓存、登录会话缓存、主题「未看过」状态和激活邮件重发配额。
`memory` 模式使用 Badger 保存主题浏览状态和邮件配额，其余缓存使用内存。切到 Redis 后重启即可。阅读进度和重发配额使用 Redis 中已有的记录；首次切到空的 Redis 时会重新计数。

### [db] 数据库配置

```toml
[db]
migration = "on"                           # 数据库迁移: on, off
backupSqlite = true                        # 是否定时备份 SQLite
backupDir = "./storage/databasebackup/"    # 备份目录
keep = 7                                   # 保留备份数量
spec = "0 3 * * *"                         # 备份时间（Cron 表达式）
```

**配置说明：**
- `migration`: 数据库迁移开关，首次启动或版本升级时建议开启
- `backupSqlite`: 是否启用 SQLite 自动备份
- `backupDir`: 备份文件存储目录
- `keep`: 保留的备份文件数量
- `spec`: Cron 表达式，默认每天凌晨 3 点备份

#### [db.default] 主数据库配置

```toml
[db.default]
connection = "sqlite"                          # 数据库类型: sqlite, mysql, postgres
path = "./storage/database/sqlite.db"           # SQLite 路径
url = "user:pass@tcp(host:3306)/db?charset=utf8mb4&parseTime=True&loc=Local"  # MySQL 连接字符串
maxIdleConnections = 3                        # 最大空闲连接数
maxOpenConnections = 5                       # 最大打开连接数
maxLifeSeconds = 300                          # 连接最大生存时间（秒）
```

**SQLite 配置示例：**
```toml
[db.default]
connection = "sqlite"
path = "./storage/database/sqlite.db"
```

**MySQL 配置示例：**
```toml
[db.default]
connection = "mysql"
url = "username:password@tcp(localhost:3306)/gooseforum?charset=utf8mb4&parseTime=True&loc=Local"
maxIdleConnections = 10
maxOpenConnections = 20
maxLifeSeconds = 3600
```

**PostgreSQL 配置示例：**
```toml
[db.default]
connection = "postgres"
url = "host=localhost port=5432 user=gooseforum password=secret dbname=gooseforum sslmode=disable TimeZone=Asia/Shanghai"
maxIdleConnections = 10
maxOpenConnections = 20
maxLifeSeconds = 3600
```

连接名称也可写成 `postgresql`。`url` 支持上面的 PostgreSQL 键值格式，也支持
`postgres://` URL。

### [storage] 文件存储配置

`driver` 可设为 `database` 或 `s3`。使用 S3 时，`endpoint` 用于服务端读写和签名，
`publicUrl` 用于生成页面中的文件访问地址，通常填写绑定到 Bucket 的自定义域名或 CDN：

```toml
[storage]
driver = "s3"

[storage.s3]
endpoint = "https://s3.example.com"
publicUrl = "https://files.example.com"
bucket = "gooseforum"
accessKey = "your-access-key"
secretKey = "your-secret-key"
region = ""
secure = true
pathStyle = false
```

`publicUrl` 可留空；留空时仍通过 GooseForum 的 `/file/img/` 路由访问。它也可以包含路径前缀，
例如 `https://cdn.example.com/forum-files`。已有数据库存储文件不受 S3 自定义域名影响。

浏览器直传使用预签名 `PUT`。对象存储桶的 CORS 规则需要允许站点来源使用 `PUT`，并允许
`Content-Type` 请求头；Cloudflare R2 不支持的 HTML 表单预签名 `POST` 不再使用。

### [log] 日志配置

```toml
[log]
type = "stdout"                   # 日志输出类型: stdout, file
path = "./storage/logs/run.log"   # 日志文件路径
maxage = 10                       # 日志文件最大保存天数
maxsize = 256                     # 单个日志文件最大大小（MB）
maxBackUps = 30                   # 最大保留日志文件数量
```

**配置说明：**
- `type`: `stdout` 输出到控制台，`file` 输出到文件
- 使用文件日志时会自动按大小和保留策略滚动
- `maxage`: 超过指定天数的日志文件会被自动删除
- `maxsize`: 单个日志文件超过指定大小后会自动切割
- `maxBackUps`: 保留的历史日志文件数量

### OAuth 登录配置

OAuth 配置保存在数据库中，通过管理后台的“设置 > OAuth”维护。内置支持
GitHub、Google 和 Discord，也可以添加支持 Discovery 的 OpenID Connect 提供商。

管理后台会显示每个提供商应使用的回调地址。只有启用且 Client ID、Client Secret
配置完整的提供商才会显示在登录和账户绑定页面。旧版本 `[github]` 配置会在首次
启动时迁入数据库；确认迁移成功后即可从 `config.toml` 删除。

## 🔄 配置文件热重载

GooseForum 支持配置文件热重载，修改 `config.toml` 文件后无需重启服务即可生效（部分配置除外）。

**需要重启的配置项：**
- 服务器端口 (`server.port`)
- 数据库连接配置 (`db.*`)
- 日志配置 (`log.*`)

## 🛡 安全建议

1. **会话数据库**：应保护数据库；其中只存储随机登录令牌的 SHA-256 摘要
2. **数据库密码**：使用复杂密码，定期更换
3. **邮箱密码**：使用应用专用密码或授权码
4. **文件权限**：确保配置文件权限设置正确（建议 600）

```bash
# 设置配置文件权限
chmod 600 config.toml
```

## 🔍 故障排除

### 常见问题

1. **服务启动失败**
   - 检查端口是否被占用
   - 检查配置文件语法是否正确
   - 查看日志文件获取详细错误信息

2. **数据库连接失败**
   - 检查数据库服务是否启动
   - 验证连接字符串是否正确
   - 确认数据库用户权限

3. **邮件发送失败**
   - 检查 SMTP 服务器配置（通过管理后台设置）
   - 验证邮箱用户名和密码
   - 确认网络连接正常

### 调试模式

需要强制开启调试模式时可以显式配置：

```toml
[app]
env = "production"
debug = true

[log]
type = "stdout"
```

## 📚 相关文档

- [快速开始](../README_ZH.md#快速开始)
- [英文配置文档](configuration.md)

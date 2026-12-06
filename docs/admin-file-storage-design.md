# 后台文件存储设计

首版已在 dev 实现。目标是让站长在后台配置 S3 和 OpenList，分别选择图片、附件的新上传位置。升级已有站点后，历史文件和已有帖子链接仍可使用。

## 首版范围

| 用途 | 数据库 | S3 | OpenList | 用户访问方式 |
| --- | --- | --- | --- | --- |
| 图片，含头像、后台图片 | 默认，服务端上传 | 保留现有代理上传和预签名直传 | 暂缓 | 保留图片路由、现有图片访问策略和已配置的公开域名 |
| 帖子附件 | 默认 | 独立私有连接，服务端代理 | 私有目录，服务端代理 | 始终经过现有附件 ID、帖子可读权限及文件所有者校验 |

数据库内置可用。后台配置的连接有固定用途；同一站点可以创建多个 S3 桶或 OpenList 目录的连接。附件连接使用禁止匿名访问的远端位置，S3 附件表单不提供公开域名。独立私有桶或受限挂载由站长在远端配置，表单明确说明该前提。首版不搬迁文件、不改编辑器、不新增附件预签名下载。

## 管理员操作

后台增加「文件存储」。上方分别显示图片和附件当前写入位置，下方列出连接名称、用途、类型、位置、状态。新增连接、测试连接、选为写入位置是三个独立操作。连接测试使用随机探测对象，依次写入、读回核对内容、删除，返回失败阶段；清理失败给出探测对象名以便处理。每步有请求截止时间，测试不改用途选择。

站长从桶 A 切到桶 B 时，创建新连接并更改图片或附件的写入位置。旧连接可归档，归档后保留读取、清理、换密钥和处理已开始上传的能力。已归档的连接可恢复到可选列表，恢复后由站长手动选择写入位置。驱动、用途、endpoint、bucket、目录以及图片公开 URL 在创建后固定；名称、认证信息和 S3 region 等非对象位置设置可更新。老桶需要换访问域名时，应继续维护已发布的旧链接。

## 数据与存储路由

采用文件数据库 `db4fileconnect`。它已经保存 `file_data`，存储配置和文件归属可在一个数据库内更新；论坛数据库继续保存帖子及 `attachments`。后台 API 仍走论坛的管理员认证。

| 位置 | 字段与约束 |
| --- | --- |
| 新表 `storage_connections` | `id` varchar(36) 主键，新建用 UUID；`name`、`driver`、`purpose`、`settings_json`、`credentials_ciphertext`、`archived`（默认 false）、时间戳。设置按驱动映射为有类型的 Go 结构。保留标识 `legacy-s3` 供升级使用。 |
| 新表 `storage_settings` | 固定一行，主键 1；`image_connection_id`、`attachment_connection_id` 默认 `database`；`revision` 从 1 开始。内置 `database` 无凭据、无需连接行。 |
| 现有 `file_data` | 在 `storage_driver` 后新增 `storage_connection_id` varchar(36)，非空、默认空串，兼容旧程序插入。新上传在创建 pending 元数据时写入明确 ID，ready 时保留。历史空串按 driver 解释：空值/database → database，s3 → legacy-s3。未知值返回明确错误。无需为兼容逐行更新老文件。 |

论坛库的 `attachments` 增加 `deleting` 布尔列，非空、默认 false。取消操作仅能将属于当前用户且尚未绑定的记录标记为 true，校验和绑定写入均排除 deleting 行。保留现有绑定唯一性及帖子事务。

每次开始上传从该用途选择一个连接，文件的整个生命周期绑定这一选择。Open、Delete、直传 Complete/Abort、pending 超期清理和写失败回滚一律按对象绑定的 ID 定位。读取时核对元数据 driver 与连接类型匹配；找不到连接时返回存储不可用。两条同为 S3 的连接可以同时存在。现有 `Store` 接口继续只负责字节读写，可选 `DirectUploadStore` 继续负责 S3 直传。路由与凭据由上层服务负责。[当前存储服务](../app/service/filestorage/storage.go) · [直传生命周期](../app/service/filestorage/direct_upload.go)

现有图片 URL 从全局 `storage.s3.publicUrl` 拼接，必须改为取**文件所属连接**的公开 URL。覆盖 Metadata、filedata.Entity、FileResource 列表三处路径生成，列表按本页连接 ID 批量取公开字段，避免逐文件查库。继续支持已有 `/file/img/<name>` 和历史 CDN URL；附件对象始终拒绝进入公开图片路由。附件成功响应只给论坛下载地址，后端代理远端数据流。[URL 生成](../app/service/urlconfig/urlconfig.go) · [文件模型与列表](../app/models/filemodel/filedata/filedataRep.go) · [下载权限入口](../app/http/controllers/api/fileController.go)

## 生效时机和并发

每个上传请求开始时，以一次查询读取用途选择、连接设置和 revision；按 ID 访问已有对象时读取对应连接。网络客户端可以按连接 ID 和配置版本复用，后台修改时在同一事务递增全局 revision，实例读到新版本时淘汰旧客户端。首版接受一次索引查询的成本；列表批量取数。集群以共享文件数据库为准，无需广播配置或重启。已经开始的请求可以使用之前取得的客户端完成。

所有配置写操作在文件库事务内先对单例 revision 做条件更新，再修改连接或用途；冲突回滚并返回 409。切换前校验类型、用途、凭据和归档状态，归档当前写入连接返回冲突。网络探测放在事务外。归档保留对象定位能力，故与已经选中旧连接的上传并发时，文件仍可完成并读取。

## 后台 API 和凭据

使用现有管理员路由、SDK 及站点设置页面模式。以下路径以 `/api/admin/storage` 为前缀。普通用户和游客沿用后台拒绝策略。配置读取和测试响应禁止缓存。

| 方法与路径 | 契约 |
| --- | --- |
| GET `/settings` | 返回 revision、两项写入选择、连接列表和各凭据的 configured 标记。 |
| POST `/connections` | 输入 revision、名称、驱动、用途、定位字段和凭据，返回新 ID 与 revision。 |
| PATCH `/connections/:id` | 输入 revision 和变更字段，返回新 revision。不可修改定位字段；拒绝未知字段。 |
| POST `/connections/:id/test` | 测试已保存的连接，返回成功或阶段和可展示的错误码。 |
| PUT `/settings` | 输入 revision 和两个连接 ID；原子切换用途选择。 |
| POST `/connections/:id/archive` | 输入 revision，归档非当前写入连接。 |
| POST `/connections/:id/restore` | 输入 revision，恢复已归档连接。 |

S3 沿用已有 endpoint、region、bucket、secure、pathStyle、publicUrl、accessKey、secretKey、sessionToken；OpenList 使用 baseUrl、dir、username、password。后台凭据编辑框留空表示保留；可选 sessionToken 用显式清除操作移除。后端只返回 configured 标记，操作日志记录连接 ID、动作、结果，屏蔽凭据、签名 URL、请求头以及上游原始错误体。

使用已有 `preferences.SecretKey()` 作为部署密钥，沿用项目 HKDF-SHA256 和 AES-GCM 模式，使用独立派生标签 `gooseforum/storage/credentials/v1`、随机 nonce，并将连接 ID 和 driver 绑定为附加认证数据。密文带格式版本，多个实例使用同一部署密钥；备份需同时保留部署密钥和文件库。密钥不可用时，内置数据库可用，外部连接的创建、导入或解密报明确错误。已有密钥兼容性以当前站点的密钥格式验证；不得静默生成替代密钥。[现有密钥入口](../app/bundles/preferences/preferences.go) · [加密实现参照](../app/service/mfaservice/service.go)

## OpenList 适配器

参考 PR #24 的登录、上传、获取 raw URL 和删除流程，独立接入当前 Store。Put/Delete 同时检查 HTTP 状态和 JSON 业务码；登录及获取文件也检查业务码。识别认证过期后清除该连接的旧 token，重新登录一次；并发刷新合并，晚到的失败响应不能清掉新 token。重放上传只使用可重读的请求体，沿用当前附件服务有大小上限的已验证缓冲区。网络结果不明时返回错误，由现有存储层处理回滚。

下载保留请求 context，验证上游响应成功后再转发文件流，OpenList 登录凭据只发往配置的 API。远端 raw URL 不返回给浏览器。保留论坛元数据 UserId 与附件所有者的一致性检查。取消附件时保证失败可重试：先通过现有条件更新占有未绑定记录，加入可重试的删除中状态；帖子绑定排除该状态，远端和文件元数据删除成功后移除附件行，清理入口可重试删除中记录。对象已不存在按幂等成功处理，鉴权或网络错误保留待清理记录。[附件服务](../app/service/attachmentservice/service.go) · [参考提交](https://github.com/leancodebox/GooseForum/commit/3c539592b98b3ad91bbfc1552826c6282cd7e352)

## 安装、升级与回退

1. 先完成文件库新表及两库新增列的 schema 迁移。存储初始化移到 schema 就绪后、开放 HTTP 请求和启动文件清理作业前。关闭自动迁移的部署先执行相同 schema 升级；所有使用存储的 CLI 与 Web 共用配置读取入口。[现有迁移入口](../app/migration/migration.go) · [服务启动](../app/console/serve.go)
2. 单例配置缺失时执行一次文件库事务。新站点写入两个 database 默认值；旧配置启用了 S3 时，将其按原值加密导入固定 `legacy-s3` 图片连接并选为图片写入位置，附件仍选 database。旧配置当前选 database 但保留完整 S3 参数时，也导入旧连接供历史读取。事务失败可重试；多实例并发以唯一键和单例行保证只导入一次。单例已存在时 TOML 不再参与运行时覆盖。
3. 历史 s3 文件存在、旧 S3 凭据已缺失且默认写入为 database 时，保留 legacy-s3 的未配置占位，在后台提示补齐历史位置和凭据；占位仅允许一次初始化位置。旧配置明确选 S3 却无法导入时报告错误并阻止启用新写入配置。未知 driver 同样报错。新安装模板移除 `[storage.s3]`，文档保留旧字段迁移说明；不改写用户的 TOML 文件。
4. 升级时先完成所有实例更新，再启用新连接或切换位置。旧二进制只认识 driver，无法区分两个桶。切换前可用原 TOML 回退；已有文件写入新连接后，回退需使用支持连接 ID 的版本，或共同恢复升级前的数据库和对象备份。切换默认位置不会移动历史内容。

## 开工顺序与验收

| 交付顺序 | 完成条件 |
| --- | --- |
| 1. 模型、连接路由与兼容导入 | 覆盖空库、旧数据库附件、旧 S3 图片、旧 pending、缺凭据及重复/并发迁移。两个相同 driver 的桶均可读取。三个支持的 SQL 方言验证 schema 默认值和历史查询。 |
| 2. 后台设置与 S3 | 管理员能新增、轮换密钥、探测、切换、归档。普通用户无权访问；读取及日志不泄露密钥。A 节点修改后 B 下一次上传生效。图片在 A 桶 init、切到 B 后 complete/abort 仍访问 A。已有 CDN 链接和列表 URL 正确，比较普通主题与文件列表改前改后 SQL 数及索引。 |
| 3. 私有附件与 OpenList | mock 覆盖业务码失败、token 失效、下载 404、下载中断和重复删除；真实 OpenList 私有挂载及私有 S3 各做一次上传、授权下载、拒绝未授权下载、取消清理。切换后历史数据库附件和旧远端附件仍可访问。 |
| 4. 发布检查 | 运行 Go 全量测试、相关包竞态测试、前端类型检查和后台操作 E2E；在双实例演练升级与切换。记录尚未实测的存储服务或数据库组合。 |

本地已验证共享 SQLite 的两个 GooseForum 进程，以及 S3 兼容服务和 OpenList 的附件生命周期。A 进程切换后，B 进程能立即签发新桶直传，同一旧 revision 的再次提交返回 409。MySQL 和 PostgreSQL 的发布验收需在对应环境执行。

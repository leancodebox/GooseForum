# 缓存边界

## 固定本地缓存

`sharedcache.NewLocal` 为站点主题样式、站点统计和 SEO XML 创建固定的进程内缓存，
即使 `cache.driver = "redis"` 也使用本地内存。静态资源 gzip 使用自身的本地实现。
用户活跃时间和浏览量是写入缓冲，继续由各自的业务服务管理。

## 可替换业务缓存

`app/bundles/sharedcache` 支持单进程 `memory` 和多实例共享的 `redis` 后端。

接入范围：分类、话题列表、页面配置、敏感词配置、用户信息与公开资料、角色权限、
访问组成员与授权、未读状态、举报状态、徽章定义、会话访问权限、图片验证码、ALTCHA 待兑票据、
信任等级、首页最新公开主题 ID 及 MFA 临时状态。

```toml
[cache]
driver = "memory"

# driver = "redis" 时使用以下配置
# [cache.redis]
# url = "redis://127.0.0.1:6379/0"
# prefix = "gooseforum"
```

缺省值为 memory，启动时校验并固定配置，运行期间的配置文件变化不影响后端选择。
修改后重启。未知 driver 和不可用的 Redis 会让启动报错。固定本地缓存不受此配置影响。

每个 Cache 使用稳定且唯一的 Name 标识命名空间。不同值类型、业务或数据来源不能
共用命名空间。memory 后端的每个 Cache 对象独立持有条目。使用自定义数据源的访问权限
Resolver 始终使用独立本地缓存。

Backend 接口负责读写、TTL、删除、命名空间清空、前缀删除及仅更新已有条目。
Take 要求后端在一次原子操作中取出并删除未过期的条目。ALTCHA 用它确保同一票据只能成功兑换一次。
图片验证码也使用 Take，正确和错误的答案都会消耗验证码。验证码有效期为三分钟，使用共享 Redis 时任一实例都可以验码。Redis 不可用时发题和验码失败。
NewWithBackend 支持注入后端。memory 和 NewLocal 共用基于 ttlcache 的内存后端。
GetOrLoadE 返回加载错误；缓存填充失败时返回已加载数据并记录错误。
写入和失效方法返回错误并记录日志，现有调用延续不返回错误的业务行为。
memory 的 singleflight 只合并当前 Cache 对象内同一个 key 的加载。只跟踪正在进行的加载，
完成后清理记录。单 key 写入/失效只解除该 key 的加载关联，前缀删除只影响匹配的
key，清空影响全部 key；失去关联的旧加载不会回填，也不会阻塞新的加载。
即使更新时条目不存在，也解除同 key 的加载关联，避免数据库更新前的旧查询回填。
后端初始化返回错误，失败后允许重试。

失效完成前已开始的请求仍可能返回它读到的旧结果；失效保证的是旧结果不回填、
失效完成后新请求不加入旧加载。这不是中断在途请求或即时撤销授权的保证。
权限敏感写操作若要求执行时重新确认授权，需要在对应业务入口单独校验。

## 有效期较长的状态

主题「未看过」和激活邮件重发配额通过 `sharedcache.ReadState` 和 `sharedcache.UpdateState` 访问。
选用 `memory` 时，这两类状态由 Badger 持久化，普通业务缓存和会话缓存走内存。目录沿用 `badger.path`，默认 `./storage/badger`。
选用 `redis` 时，两类状态进入同一 Redis 前缀下的专用命名空间。主题列表通过一次 `HMGET` 批量读取浏览记录。
状态更新使用原子比较并写入，冲突时重新计算。主题浏览状态沿用 48 小时 TTL，邮件重发沿用每日三次和一分钟冷却。
集群实例使用相同业务时区。Redis 写入出错时，邮件重发请求返回失败。Redis 的内存策略和持久化需能保住当天配额。

### 从 Badger 切到 Redis

1. 停止旧实例对 Badger 的写入，保留原目录。配置目标 Redis 地址和前缀。
2. 预览，再导入。省略目录时使用 `badger.path`。集群以前有多个独立 Badger 写入目录时，在一次导入中列出每个独立来源。同一数据库的副本只列一份。

   ```sh
   ./gooseforum import-badger-state /path/to/badger-a /path/to/badger-b
   ./gooseforum import-badger-state --apply /path/to/badger-a /path/to/badger-b
   ```

3. 确认导入结果后启动所有新实例。旧版已启用 Redis 业务缓存的实例也按此顺序升级。
   如果新实例发现本地 Badger 数据库，启动时会检查目标 Redis 的导入标记。全新部署可直接启动 Redis 模式。

导入只读原目录，只迁移这两类尚未过期的记录，并按原绝对到期时间写入 Redis。
合并同一 key 时，主题浏览进度和用户时间字段分别取较大的值。邮件重发计数累加并封顶为三次，取最晚的发送时间。
合并结果使用最晚的原到期时间。导入先暂存再一次性发布，Redis 目标必须为空，避免覆盖在线状态。
失败的导入可以重试。所有实例切换并产生新写入后，旧 Badger 快照只代表切换前状态。

## 登录会话缓存

登录会话通过 `sharedcache.SessionCache` 访问。缓存后端跟随 `cache.driver`，Redis 客户端和 `auth-sessions` 命名空间由 sharedcache 管理。
会话服务负责数据库查询，并通过回调提供缓存所需的会话 ID、用户 ID 和时间字段。
通用 `Cache[T]` 不能使用会话缓存、长期状态及其导入暂存的保留命名空间。
会话以数据库为准，认证结果最多缓存 15 秒。Redis 按用户使会话缓存失效，阻止撤销前的旧查询回填。
续期和活跃时间更新沿用原缓存过期时间。Redis 读取失败时查询数据库，失效命令失败时其他实例可能在原 TTL 内读到缓存。

## Redis 后端

支持 Redis 7.4 及以上的单一服务端点。共享数据库的 GooseForum 实例使用相同 Redis 地址、
数据库编号和前缀。不同论坛或环境使用不同前缀。Redis 存有业务配置和认证临时状态，
其访问权限按应用数据库的要求管理。

每个命名空间使用一个 Redis Hash，业务条目使用字段级 TTL，数据用 MessagePack 编码。
未命中的条目使用有过期时间的加载标记。本进程按标记合并加载，写回前原子校验标记。
写入和失效移除相应标记，避免其他实例上的旧查询重新填充缓存。
清空原子移除命名空间，前缀删除扫描对应命名空间，耗时随条目数量增长。
`Take` 原子取走票据，`AtomicUpdate` 检测并发修改后重新计算，`UpdateIfPresent` 不会重建已删除条目。

Redis 读取异常时，`GetOrLoad` 和 `GetOrLoadE` 记录错误并执行原加载函数。直接读写、
一次性票据消费和原子更新返回 Redis 错误。业务写入已完成而失效失败时，旧缓存可能保留到 TTL。
Redis 由服务端管理内存，`MaxEntries` 只适用于 memory。整键淘汰也会丢失该命名空间的认证临时状态。

集成测试默认探测本机 6379。可通过 `GOOSEFORUM_TEST_REDIS_URL` 指定测试地址，连不上时跳过。

```sh
go test -race ./app/bundles/sharedcache ./app/service/authsessionservice ./app/bundles/captchaOpt -run '^TestRedis' -count=1
```

## 内存后端验证

可重复运行的基准与并发回归测试位于 `app/bundles/sharedcache`：

```sh
go test -race ./app/bundles/sharedcache -count=30
go test ./app/bundles/sharedcache -run '^$' -bench '^BenchmarkCache' -benchmem -cpu=1,8
```

并发压力用例同时运行 32 个读协程（合计 16,000 次读取）与 1,000 次 key 删除、
前缀删除和清空，检查写入结束后的最终值与加载记录清理。API 回归测试覆盖已预热
角色权限的撤销/删除、配置保存后刷新，以及配置写入失败时不清缓存且返回失败。
主题保存、主题发布和 OIDC 设置的写入失败分支也覆盖在 API 测试中。

本机 Apple M1 的两次 8 并发历史基准结果：sharedcache 内存命中约 440–475 ns/op、零分配。
1% 主动删除时约 0.01 次模拟加载/op。
2,048 条目满缓存的无匹配前缀删除约 112–114 us/op，复杂度为 O(n)，并会持有
该 Cache 的锁。当前未读缓存容量为 2,048；扩大容量或提高失效频率前需要重新评估。

8 并发混合负载（2,048 条目，每 100 次操作执行一次匹配前缀失效）的两次结果为
1.54–1.60 us/op，约 0.0099 次模拟加载/op；相同计时方式的纯读为 0.49–0.53 us/op。
混合基准还按对数桶记录读取延迟的 p95 上界；其值受调度影响，不能当成精确 p95
或服务延迟承诺。当前容量下没有模拟回源放大，但前缀扫描有可测量的吞吐成本。

上述基准使用模拟加载，测量的是缓存封装成本，不代表 HTTP 延迟、真实数据库吞吐量
或 Redis 性能。业务权限读取只加载 effective=1 且未软删除的权限记录。

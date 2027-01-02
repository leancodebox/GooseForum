# 缓存与集群

按键读取使用 `sharedcache`，整份配置用 `configbroadcast.NewSnapshot` 预热并原子发布。普通业务按用途选择展示、认证或授权接口，后端选择留给基础设施和授权服务。已知一批 ID 时批量读取，实时查询直接执行，不跨请求等待凑批。

## 固定本地缓存

`[cache]` 下的 `memoryBudgetMiB` 用于估算部分进程内缓存和事件频道的条目上限，不预分配内存，也不限制进程总内存。默认值 `0` 表示自动估算；设为正数时，启动时取该值、物理内存、容器限制和 Go 内存软上限中有效值的最小值。修改后需重启。

`sharedcache.NewLocal` 和 `sharedcache.NewLocalRefreshing` 始终使用本地内存，包括 Redis 部署中的 SEO XML 缓存。静态资源 gzip 使用自身的本地实现。
独立创建的访问控制 resolver 使用自己的内存缓存；线上默认 resolver 跟随部署配置。
用户活跃时间由 userservice 按用户在本实例限频。首次活动立即更新数据库和已有的共享公开资料，成功后一分钟内复用本地标记。后台阅读心跳跟随这次采样，列表与详情直接更新阅读心跳，同一秒内的重复心跳不重写。主题阅读进度独立更新。用户卡片和主页将五分钟内的活动显示为“最近活跃”。浏览量继续由业务服务缓冲写入。

## 集群与配置同步

单实例使用 memory 即可。多实例共用数据库和文件存储，使用相同的 Redis 配置。后台 `/admin/cluster` 显示节点心跳与版本；memory 模式只显示本机。节点每 10 秒上报一次，心跳不能替代业务健康检查。

发布主题前，在 `/admin/themes` 核对各节点的资源准备情况。管理后台上传的原包保存在私有附件存储，各节点独立缓存解压后的资源。节点未就绪时先检查原包访问权限、本地目录和节点版本。

文件写入目标与全部业务 `pageConfig` 在每个服务实例中保留独立的本地快照。后台保存后先刷新本机，再通过 Redis 发布主题信号。订阅节点重新加载数据库；订阅重连和约一分钟一次的后台校准也会触发刷新。memory 部署直接刷新本机。各实例使用相同的 Redis 地址、数据库编号与站点前缀。发布者忽略自己的广播。选择文件写入目标时核对数据库修订号，读取存储连接时同时查询修订号和凭据。Redis 部署调用已保存的 AI 或外部摘要服务前也查库核对版本，版本不符时拒绝调用。

## 分类、徽章和站点统计

服务开放请求前会加载分类、徽章定义和站点统计。各节点独立保留本地快照，分类和徽章定义的读取不访问数据库或 Redis。后台刷新成功后一次性替换快照，失败时继续提供上一份数据。

分类设置和徽章定义保存后立即刷新本机，并通过与站点配置相同的广播机制通知其他节点。分类主题数量变化只在写入节点合并一秒后刷新，不逐次广播。其他节点的计数通常在下一次校准时更新，可能滞后约 65 秒。订阅重连和约每分钟一次的后台校准会重新读取分类和徽章定义。访问权限仍由访问控制模块判断。

徽章定义变化时，每个节点发布新快照后会清理公开资料和主题列表，降低旧定义再次写入共享缓存的风险。

站点统计预热后，每个节点每 5 秒最多由首个读请求同步刷新一次，其余读者沿用上一份快照。失败同样限频，空闲时不轮询。友情链接数量直接取自站点配置快照。

## 可替换业务缓存

`app/bundles/sharedcache` 支持单进程 `memory` 和多实例共享的 `redis` 后端。

接入范围：话题列表、用户信息与公开资料、角色权限、
访问组成员与授权、未读状态、举报状态、会话访问权限、图片验证码、ALTCHA 待兑票据、
信任等级审核限频、首页最新公开主题 ID 及 MFA 临时状态。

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
共用命名空间。memory 后端的每个 Cache 对象独立持有条目。

业务通过 `Cache[V]` 访问条目。每次写入都要提供正 TTL。`Take` 原子取走一个条目，供验证码和 ALTCHA 一次性消费。图片验证码即使答案错误也会消耗，有效期为三分钟。

`GetOrLoad(ctx, key, ttl, load)` 在命中时直接读取，在未命中时最多调用一次本次加载函数。两种后端都在进程内合并同一代 key 的并发回源。等待者可单独取消，首个加载请求因自身上下文取消而失败时，仍在等待的有效请求可再竞争一次加载机会。其他错误传给同批等待者。写入和读取的指针、切片与映射均按只读值使用，需要修改时先复制。删除、清空或写入新值后，失效前的加载无法重新写入，新请求也无需等待失效前的加载。私聊访问权使用 `NewGrant`，仅在所有写入都能同步失效本地缓存时复用。访问组的本地索引使用 `NewLocalFenced`。这些授权缓存回填前还会检查预留条目是否过期或被淘汰。

`NewRefreshing` 和 `NewLocalRefreshing` 在最后 20% 的有效期内由访问触发后台刷新。主题列表、SEO XML、最新公开主题 ID 的有效期分别为 5 秒、10 秒和 60 秒。每个缓存实例最多同时刷新 4 个不同的 key，同一 key 同时只刷新一次。更新时校验版本，失败保留原截止时间。后台加载失败或 panic 后，该缓存实例暂停后台刷新，时长取 1 秒和 TTL 的 20% 中的较小值。冷启动、明确失效或过期后仍需同步加载。主题列表和 SEO XML 的缓存键包含实际可读分类范围，权限收紧、隐藏内容等变更继续主动失效。新增回复、生成摘要和个人徽章变化复用列表的短 TTL，列表排序和展示字段可能延迟几秒。后台加载使用独立上下文，超时取 TTL 和 5 秒的较小值，停服先取消再等待。加载函数要把上下文传到底层查询，并避免引用请求结束后会被复用或修改的数据。

通知未读状态和 MFA 登录挑战使用 `NewGrouped`，以用户 ID 和冒号作为分组前缀。内存按组索引条目与正在加载的 key，Redis 按组使用独立 Hash。清理一个用户只删除其分组。普通缓存用 `Delete` 删除精确键或用 `Clear` 清空命名空间。分组缓存使用 `DeleteGroup(ctx, "42:")`，不支持任意前缀。

### Redis 集群升级与回滚

从使用旧共享授权缓存或旧分组格式的版本升级时，**不支持新旧版本混跑**。先排空请求，停止所有旧节点、后台任务和旧版管理命令，再启动新版本并恢复流量。新版本不再更新旧版 Redis 授权缓存，混跑时旧节点可能继续放行已撤销的权限。新旧未读状态和 MFA 挑战的分组失效互不作用。未读状态会重新加载，进行中的二次验证可能需要重新登录，数据库中的已有会话不受这次格式切换影响。

回滚前也要排空并停止全部实例和写入任务。确认旧版权限、用户信息和认证临时键已过期，或按站点前缀精确清理这些旧命名空间后再启动旧版。本次升级前的角色权限 TTL 为 10 分钟，从最后一个旧进程停止后计算。保留阅读记录、配额和其他持久状态，勿清空整个 Redis。

### 原子更新

`Update` 原子更新一个 key。内存后端在锁外执行回调，提交时检查条目是否变化。回调可能因并发写入而重算，应将输入视作只读，业务副作用留到成功返回之后。`Keep` 保留值与截止时间，普通和分组缓存未命中时也保留正在进行的加载。`NewFenced` 的未命中 `Keep` 会终止旧加载的回填。`Replace` 修改已有值并保留原截止时间，`SetTTL` 写入并设置新的正 TTL，`Remove` 删除。替换缺失条目返回 `ErrNotFound`。回调返回错误时放弃这次更新。两种后端最多尝试 16 次，共用两秒截止时间，冲突耗尽返回 `ErrConflict`。回调应短小，同步回调本身无法强制中断。

## Go 接入示例

以下代码用独立命名空间演示两种接入方式。实际项目中已有公开主题最大 ID 和分类快照，直接复用 `hotdataserve`。普通缓存首次读取时加载。原子快照在开放请求前调用一次 `Start`，传入服务生命周期上下文，启动失败时返回错误。数据库提交成功后调用对应的变更函数。

```go
package example

import (
    "context"
    "time"

    "github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
    "github.com/leancodebox/GooseForum/app/bundles/sharedcache"
    "github.com/leancodebox/GooseForum/app/models/forum/category"
    "github.com/leancodebox/GooseForum/app/models/forum/topics"
)

var latest = sharedcache.New[uint64]("example-public-max", 1)

func Latest(ctx context.Context) (uint64, error) {
    return latest.GetOrLoad(ctx, "max", time.Minute, topics.PublicMaxID)
}

func PublicationChanged(ctx context.Context) error {
    return latest.Delete(context.WithoutCancel(ctx), "max")
}

type Names map[uint64]string

var names = configbroadcast.NewSnapshot("example.category.names", loadNames)

func loadNames(ctx context.Context) (*Names, error) {
    rows, err := category.AllWithContext(ctx)
    if err != nil {
        return nil, err
    }
    index := make(Names, len(rows))
    for _, row := range rows {
        index[row.Id] = row.Name
    }
    return &index, nil
}

func Start(ctx context.Context) error {
    return names.Start(ctx, nil)
}

func Name(id uint64) (string, bool) {
    current := names.Load()
    if current == nil {
        return "", false
    }
    name, ok := (*current)[id]
    return name, ok
}

func CategoryChanged(ctx context.Context) error {
    return names.Changed(ctx)
}
```

## 有效期较长的状态

主题「未看过」和激活邮件重发配额使用 `sharedcache.State` 的 `ReadMany` 在一个快照中批量读取，使用 `Update` 更新单个条目。
选用 `memory` 时，这两类状态由 Badger 持久化，普通业务缓存走内存。目录沿用 `badger.path`，默认 `./storage/badger`。
选用 `redis` 时，两类状态进入同一 Redis 前缀下的专用命名空间。主题列表通过一次 `HMGET` 批量读取浏览记录。
状态更新使用原子比较并写入，冲突时重新计算。主题浏览状态沿用 48 小时 TTL，邮件重发沿用每日三次和一分钟冷却。
集群实例使用相同业务时区。Redis 写入出错时，邮件重发请求返回失败。Redis 的内存策略和持久化需能保住当天配额。

切换后端时，修改配置并重启即可。主题阅读进度和邮件重发配额使用目标后端已有的记录。首次切到空的 Redis 时，部分主题可能重新显示为未读，当天的邮件重发次数重新计数。

## 登录会话与版主权限

登录会话以数据库为准。每次认证按 token hash 联查有效会话及账号状态。页面复用当前请求的身份、信任等级和授权快照。晋级后重新解析权限，长轮询送达前重新验证。改密或变更 MFA 后，认证会核对最新的账号版本。从缓存认证结果的旧版本升级时，应先停止所有旧实例，避免旧实例继续使用已撤销的授权。

两种部署均缓存用户展示资料和公开卡片，TTL 为两分钟。昵称、头像和管理员标识等展示信息在失效通知丢失时可能延迟更新。公开卡片启用独立的 `user-public-profile-v2` 命名空间，旧条目自行过期。实际授权、账号校验和隐私判断不得依赖展示资料。

单进程可以使用 memory 或 Redis。两种后端的首页和详情都复用系统组分类权限，TTL 为 15 秒。后台修改授权后主动失效，绕过服务直接改库或失效失败时，页面可能在剩余 TTL 内继续显示原来可读的内容。页面从同一份授权中提取游客范围用于分享。自定义组成员关系缓存两分钟，角色菜单和版主标记缓存一分钟。无角色用户跳过角色查询。涉及自定义组、内容管理权限或版主权限时，页面会核对数据库中的当前授权。

写操作、附件鉴权和站点事件送达前不使用页面权限缓存。系统组、当前用户的自定义组及对应分类授权通过一条查询读取。使用 memory 时，版主授权还可使用一分钟的本地索引，私聊访问权使用本地缓存，要求所有写入都由同一进程处理，离线管理命令应在停服时执行。使用 Redis 时，这两项授权按需查库，已有一批用户 ID 时批量读取版主范围。站点事件送达前两种后端都重新查询版主权限。查询失败不授予对应权限。

## Redis 后端

支持 Redis 7.4 及以上的单一服务端点。共享数据库的 GooseForum 实例使用相同 Redis 地址、
数据库编号和前缀。不同论坛或环境使用不同前缀。Redis 存有业务配置和认证临时状态，
其访问权限按应用数据库的要求管理。

普通缓存每个命名空间使用一个 Redis Hash，分组缓存每组一个 Hash。业务条目使用字段级 TTL，数据用 MessagePack 编码。
未命中的条目使用有过期时间的加载标记。本进程按标记合并加载，写回前原子校验标记。
更新未命中时单独预约，回调拒绝或放弃更新时只清除自身预约，异常中断由两秒 TTL 兜底。写入和失效移除相应标记，避免其他实例上的旧查询重新填充缓存。
清空使用 `UNLINK` 原子移除对应的 Hash。
Redis 操作继承调用方上下文，并设置两秒等待上限。一次原子更新的全部冲突重试共用同一截止时间。`GetOrLoad` 的业务加载使用调用方上下文。读取、回填、失效和一次性消费均返回存储错误；连接中断后不自动重放已发出的写入。
Redis 由服务端管理内存，`MaxEntries` 只适用于 memory。整键淘汰也会丢失该命名空间的认证临时状态。

集成测试默认探测本机 6379。可通过 `GOOSEFORUM_TEST_REDIS_URL` 指定测试地址，连不上时跳过。

```sh
go test -race ./app/bundles/sharedcache ./app/service/authsessionservice ./app/bundles/captchaOpt -run 'TestRedis|TestGroupInvalidation' -count=1
```

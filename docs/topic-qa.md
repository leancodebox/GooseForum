# 主题问答与采纳设计

一期由主分类决定主题是否支持问答，提供多条采纳、答案展示与筛选。人工关闭沿用[现有关帖设计](topic-discussion.md)。到期调度安排在下一期。

## 普通主题的查询预算

纯普通主题列表和普通主题的正文及楼层均增加 **0 条 SQL**，详情页的热门推荐按下表单独计入。预算包含冷缓存路径；既有的主题、账号、分类、未读以及楼层查询继续计入原基线。分类快照多读取一个小整数字段，不能据此断言耗时完全相同。

| 入口 | 如何读取问答数据 | 额外 SQL |
| --- | --- | --- |
| 首页或分类页，全是普通主题 | 按本页主题的 main_category_id 从已有分类快照读取类型，问答 ID 集合为空就返回 | 0 |
| 首页或分类页，混合主题 | 从已经过权限过滤、完成分页的结果收集问答 ID，一次查询 `SELECT topic_id FROM topic_solutions WHERE topic_id IN (...)`，在内存中标记已解决 | 冷页最多 1 条，已缓存的完整列表摘要命中时 0 条 |
| 普通主题详情，包括从中间楼层进入 | `buildTopicDetailProps` 已取得主题实体。普通类型跳过采纳查询，复用已有权限快照；后续楼层窗口同样跳过 | 0 |
| 主题详情里的热门推荐 | `buildTopicHotTopics` 复用首页热门排序的完整列表摘要，并显示问答解决状态 | 全部是普通主题或热门列表缓存命中时 0 条；包含问答且缓存未命中时批量读取解决表 1 条 |
| 问答详情 | 一次联查解决记录、采纳关系与可见回复，按采纳顺序返回摘要、原楼层号和 ID；用 ID 集合标注当前窗口。首帖下方的摘要也能指向窗口外的答案 | 答案数据 1 条，与回复数无关。后续窗口若独立请求，可按该窗口的回复 ID 一次匹配 |
| 已解决／未解决筛选 | 在原列表查询内限定主分类属于问答分类集合，按 `topic_solutions.topic_id = topics.id` 使用 EXISTS 或 NOT EXISTS；结果的解决状态由筛选条件确定 | 无额外往返，但查询计划发生变化，需用真实数据验证 |

现有首页、分类页先用 `topics.Page` 取一页实体，再由 `Topics2Vo` 生成可缓存的列表摘要。实现时让调用方显式指定是否展示解决状态；需要展示时，在分页缓存装载阶段批量补齐。共享缓存键区分摘要用途（带／不带解决状态）、筛选、排序、页码、分类及现有访问范围。详情推荐使用首页热门排序的「全部」缓存键。通用的 `Topics2Vo` 和 `buildTopicPayloads` 只做转换，避免搜索、个人资料或侧栏隐式触发数据库读取。发布新缓存结构时更新键版本。修改分类类型、首次采纳和最后一次撤销在提交后使受影响的列表缓存失效；按权限计算的按钮不进入共享缓存。

搜索当前由 Meilisearch 先筛选分页，再按命中 ID 回库并复核可见性。索引文档保留已有 mainCategory 并增加 hasAnswer。全量重建时每批最多 100 个主题共用一次采纳状态查询。搜索时组合当下的问答分类 ID 和 hasAnswer；修改分类类型随即影响筛选，无需重写其主题文档。采纳关系、主分类变更走现有索引更新路径。筛选必须在引擎分页前完成，避免回库后过滤导致结果缺页或总数错误。搜索结果涉及未公开回复的内容仍遵循既有可见性规则。

SQLite 查询计数回归使用相同数据和缓存条件对比一期前后的读取路径。普通首页冷读 3 → 3，缓存命中 0 → 0，普通分类列表 3 → 3，游客普通详情首屏及楼层直达均为 3 → 3，登录楼主详情 4 → 4。这些路径访问问答表的次数均为 0。混合列表冷读批量访问问答表 1 次。以上为测试数据的 SELECT 计数，未测线上延迟。

## 表、字段顺序与索引

### Discourse 的关系与取舍

| Discourse 源表 | 已核对的实现 | GooseForum 的对应设计 |
| --- | --- | --- |
| `discourse_solved_solved_topics` | 每个主题一条解决记录；可空的 `topic_timer_id` 指向该次解决创建的定时器。模型已忽略旧的答案和采纳人字段。[SolvedTopic 模型](https://github.com/discourse/discourse/blob/c3704ac3509c3e077f265f7e700faf6066e25f77/plugins/discourse-solved/app/models/discourse_solved/solved_topic.rb) | `topic_solutions` 保留同一关联方向。创建记录即开始本轮解决，以不可变的 `created_at` 表示本轮解决时间 |
| `discourse_solved_topic_answers` | 每条关系记录解决记录 ID、回复 ID 和采纳人 ID。拆表迁移将已有答案搬到这里，按回复 ID 唯一，按解决记录 ID 建索引。[拆表迁移](https://github.com/discourse/discourse/blob/c3704ac3509c3e077f265f7e700faf6066e25f77/plugins/discourse-solved/db/migrate/20260408165014_add_discourse_solved_topic_answers.rb) | `topic_solution_answers` 保留全局唯一的回复 ID，以 `(solution_id, id)` 支持读取一轮答案并稳定排序。撤销时删除关系 |
| `topic_timers` | 定时器属于主题，保存动作、到期时间、延时及是否按末次回复顺延。Discourse 还处理私有定时器、软删除等场景。[TopicTimer 模型](https://github.com/discourse/discourse/blob/c3704ac3509c3e077f265f7e700faf6066e25f77/app/models/topic_timer.rb) | 二期建立同名通用表，只存待执行计划。解决记录持有可空引用，因此定时器无需认识问答表；完成或取消后删除计划 |

### GooseForum 表定义

以下为 **SQLite 参考 DDL**，分两期执行，用于明确字段顺序、类型、默认值及删除语义。实现时经现有 GORM 迁移适配 SQLite、MySQL 和 PostgreSQL。ID 与被引用的项目 ID 同型（Go `uint64`），时间由应用以 UTC 写入，沿用模型时间戳；所有未声明 DEFAULT 的必填业务字段由写入方提供。数据库实施外键时须启用外键检查。

**一期 · 类型和两张采纳表**

```sql
ALTER TABLE category ADD COLUMN category_type INTEGER NOT NULL DEFAULT 0
    CHECK (category_type IN (0, 1));

CREATE TABLE topic_solutions (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    topic_id   INTEGER NOT NULL REFERENCES topics(id) ON DELETE CASCADE,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE (topic_id)
);

CREATE TABLE topic_solution_answers (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    solution_id INTEGER NOT NULL REFERENCES topic_solutions(id) ON DELETE CASCADE,
    post_id     INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    accepted_by INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at  DATETIME NOT NULL,
    UNIQUE (post_id)
);
CREATE INDEX idx_solution_answers_solution_id_id
    ON topic_solution_answers (solution_id, id);
```

`category_type` 的 0 代表普通讨论，1 代表问答。新表中字段位于 slug 与 sort 之间，旧表升级时物理列可追加到末尾，旧分类默认普通讨论。楼层沿用原回复，摘要按原回复的阅读权限生成。外键保证引用存在；主题归属、回复可见性和撤销最后一条答案后的清理由写事务保证。硬删除采纳账号前须显式处理其关系，避免删账号时悄然改变主题解决状态。

**二期 · 通用定时器和可空引用**

```sql
ALTER TABLE category ADD COLUMN auto_close_days INTEGER NOT NULL DEFAULT 0
    CHECK (auto_close_days BETWEEN 0 AND 36500);

CREATE TABLE topic_timers (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    topic_id           INTEGER NOT NULL REFERENCES topics(id) ON DELETE CASCADE,
    action             INTEGER NOT NULL CHECK (action = 1),
    execute_at         DATETIME NOT NULL,
    duration_minutes   INTEGER NOT NULL CHECK (duration_minutes > 0),
    created_at         DATETIME NOT NULL,
    updated_at         DATETIME NOT NULL,
    UNIQUE (topic_id, action)
);
CREATE INDEX idx_topic_timers_due ON topic_timers (execute_at, id);

ALTER TABLE topic_solutions ADD COLUMN topic_timer_id INTEGER DEFAULT NULL
    REFERENCES topic_timers(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX uq_topic_solutions_timer ON topic_solutions (topic_timer_id);
```

`action = 1` 表示关闭讨论。到期索引支持按时间和 ID 取一批候选。每个主题至多一个待执行的同类动作。可空唯一索引允许多个无计划的解决记录，同时保证一个定时器最多关联一轮解决。模型中 `topic_timer_id` 放在 `topic_id` 后；升级旧表时允许追加。写入时校验两行的 `topic_id` 相同。删除计划会清空解决记录上的引用；反向撤销本轮解决时，由业务事务显式删除该轮持有的计划。软删除主题或回复也走业务清理，不能依靠硬删除级联。

一期沿用现有主题列表排序索引。默认列表不附加类型条件，不为普通主题展示新增索引。专门筛选问答时，小整数类型的选择性和现有排序共同决定查询成本；上线前用问答稀疏和密集两组数据检查首页及分类页的执行计划。只有实际筛选计划扫描过多时，按高频过滤与排序组合补索引。

## 写入与一致性

- 只有已发布、未删除的问答可以采纳。目标回复须属于本主题、楼层号大于 1、已发布且对一般有权读该主题的人可见。版主能查看的隐藏内容不能进入答案摘要。建议允许采纳自己的合格回复，方便楼主补充最终解法。
- 移动主题及采纳使用同一主题行锁。在同一数据库事务内取得主题的写入权，读取并锁定当前主分类，复核分类类型、目标回复状态和现有采纳，再更新两表。MySQL、PostgreSQL 可锁主题行；SQLite 使用数据库写事务，锁冲突时操作可按同一请求重试。同一回复的唯一索引保证重复采纳不会生成重复记录。
- 首次采纳同时创建解决记录和答案关系。后续采纳追加一条关系，保留本轮解决时间；重复采纳保留原采纳人。撤销、删除和屏蔽仅影响指定回复，最后一条移除时删除解决记录。首帖按采纳顺序展示有效答案的摘要和楼层链接，默认显示前三条，其余可就地展开。
- 移动主分类或修改分类类型时保留采纳关系。普通分类隐藏答案并退出问答筛选；回到问答分类后恢复可见答案。附加分类不参与判断。
- 删除、屏蔽已采纳回复，或使其退回不可公开状态时，同一事务撤销该答案；最后一条按上述规则清理。恢复可见后允许重新采纳。删除主题时清理两表。读取摘要仍校验回复归属、发布状态及软删除，防止失效内容泄露。

## 二期主题定时器

后台分类编辑器在问答类型下显示无新回复的天数，0 表示关闭。调整天数只影响下一轮解决，停用会取消该分类的待执行计划，启用时不回填已有解决记录。定时器保存创建时的分钟数。独立的 cron 每分钟按到期索引读取最多 100 条计划，与热门排序独立调度。实际关帖写入系统管理日志。

- 首次采纳时，仅在策略启用且讨论开放时，在同一事务写入解决记录和计划。追加答案或撤销部分答案保留本轮计划；撤销最后一个答案或主分类变更时，按本轮持有的 topic_timer_id 和 topic_id 取消计划。人工关闭一并取消待执行的关帖计划，人工重开后本轮继续开放。
- Worker 取出的 ID 只是候选。执行时取得与回帖、人工关帖和采纳写入相协调的主题行写入权，事务内重读该 ID 对应计划、当前解决记录的 topic_timer_id 及主题状态。若计划已取消、已换轮或已顺延，旧候选直接退出。按本轮解决时间与最新公开回复创建时间中较晚者加延时复算。到期时从回复表读取，涵盖审核先于主题统计同步的情况。没有公开回复时取本轮解决时间，到期则通过通用关帖状态转换写入、记录系统自动关闭原因并消费计划，否则更新 execute_at。自动关闭后的重开按管理者权限处理。
- 普通主题列表、详情和回帖均不访问定时表；问答收到新回复也无需为顺延额外写计划。二期验收应覆盖到期与新回复、撤销后重新采纳、人工关闭后重开以及两个 Worker 重复消费之间的竞态。

## 采纳权限

权限以当前主题主分类为准。每次写入都重新校验账号、主题及分类权限，采纳和撤销使用同一授权规则。详情中的操作能力只控制按钮展示。

| 身份／操作 | 规则 |
| --- | --- |
| 楼主采纳或撤销 | 当前账号可写，满足验证要求，并有主分类回帖权；校验分类回帖权时与讨论开放状态分开 |
| 管理者采纳或撤销 | 当前账号可写并具有 `CanManageCategory(topic.MainCategoryId)`，适用于管理员、全站版主及管辖该主分类的管理者 |
| 普通参与者、游客、写入受限账号 | 仅可查看其有权阅读的答案。普通 Agent 发帖 scope 不授予采纳权限 |
| 关闭中的问答 | 有采纳权的人仍可处理已有答案，新增回复继续受关帖规则约束。采纳、撤销都不触发重开 |
| 分类管理 | 有分类管理权限的管理员可设置分类类型。发帖仍校验主分类发主题权，主题移动沿用原分类变更权限 |

## 发布与分类管理

后台分类管理提供「普通讨论」「问答」两种分类类型，默认普通讨论。发布页选择主分类即可，选中问答分类时在分类说明处显示采纳提示。分类类型适用于以该分类为主分类的所有主题。

采纳权按上表的作者和主分类管理权限计算。发布内容设置沿用已有的楼主关帖开关，其作用范围仅为关闭和重开讨论。解决后自动关闭的天数保存在主分类的 auto_close_days 字段，位于 category_type 后。

## 实施验收

1. 以相同账号、分类、排序和页码对比现有基线，用数据库查询回调记录 SQL 数与涉及表。覆盖游客和登录用户、缓存命中和未命中、首页和分类页、普通详情首屏和后续楼层窗口；专门构造“普通详情 + 热门推荐全是问答”的冷缓存场景。
2. 全普通页访问两张问答表次数为 0；同页 1 条或 20 条问答，冷缓存批量标记均至多 1 条；缓存命中不重复补查。对已解决、未解决筛选同时检查执行计划、分页条数、总数和主分类访问范围。
3. 在 SQLite、MySQL、PostgreSQL 验证旧库升级、唯一约束、多回复采纳与重复操作、撤销最后一条与采纳并发、关闭后采纳、隐藏答案与摘要失效。覆盖主分类变更、附加分类、分类切换后历史答案的保留与清理。

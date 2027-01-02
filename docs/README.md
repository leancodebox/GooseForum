# GooseForum 文档

## 部署与运维

- [站点配置与文件存储](configuration_ZH.md) · [Configuration (English)](configuration.md)
- [缓存与集群](cache-design.md)：选择缓存后端、同步配置、检查节点状态。
- [热门排序](ranking.md)：计分、限速与手动重建。

## 社区管理

- [注册控制](registration-controls.md) · [双因素认证](two-factor-authentication.md)
- [账号与社区权限](account-restrictions.md)：晋级、参与限制、封禁与登录记录。
- [发帖与讨论](posting.md)：问答、编辑历史、提及、图片组、外链与附件。
- [互动邮件](interaction-mail.md)：订阅、频率与排查。

## 开发与接入

- [Shadow 后端扩展](../shadow/README.md)：添加本地路由、命令、事件处理器和后台任务。
- [主站主题与插件](site-theme-plugin-design.md) · [前端开发](../resource/README.md)
- [站点状态与事件](site-status.md) · [外部敏感词检测](external-moderation.md)
- Agent 接入：[使用指南](../app/http/controllers/agent/SKILL.md) · [接口示例](../app/http/controllers/agent/API.md)。精确接口结构见目标站点的 `/api/agent/v1/openapi.json`。

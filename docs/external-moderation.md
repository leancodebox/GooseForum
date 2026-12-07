# 外部敏感词检测协议 v1

在后台「敏感词」设置的「检测方式」下拉框选择「外部 HTTP 服务」，填写检测服务 URL，可选填 Bearer Token，选择待审可见性并保存。设置保存在现有 PageConfig 的 sensitiveWordSettings 中，通过站点配置缓存刷新生效。

选择外部 HTTP 服务 即启用外部审核，跳过内置词库的开关和全部匹配、替换规则。选择「内置词库」即可恢复原有词库规则，选择「关闭检测」即可停用自动审核。已有站点默认使用本地模式。after_review 表示先审核再展示，visible_then_review 表示先展示再审核。修改服务 URL 后如需鉴权，应重新填写 Token。

## HTTP 接口

论坛向配置的 URL 发送 POST，Content-Type 为 application/json。配置 token 时携带 Authorization: Bearer 凭据。请求体是非空数组，每项包含唯一的非空字符串 key 和原文字符串 text。主题标题和首帖一起送检，回复单独送检。检测服务应接受调用方提供的任意键。

```json
[{"key":"title","text":"示例标题"},{"key":"body","text":"示例原文"}]
```

成功时返回 HTTP 200 和 JSON 数组。每个输入键恰好返回一次，顺序任意。decision 必填，只能为 pass 或 sensitive。reason 是可选字符串，供审核人员查看。

```json
[{"key":"body","decision":"sensitive","reason":"命中引流规则"},{"key":"title","decision":"pass"}]
```

论坛校验完整响应后，只要有一项 sensitive 就拒绝该版本，全部 pass 才通过。检测超时（3 秒）、重定向、非 200、响应超过 64 KiB、JSON 或键和判定无效时，本次任务失败并保留待审状态及其可见性。管理员可以在审核列表重新检测。编辑或人工处理导致版本变化时，旧结果失效。

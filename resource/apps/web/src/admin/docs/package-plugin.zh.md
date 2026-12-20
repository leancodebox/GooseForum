### 为一个插件点开发

ZIP 根目录放 `plugin.json`，脚本放 `assets/`。下例是主题专属插件。全局插件使用 `format: 2`、`target: "global"`，去掉 `theme`、`slot`、`contract`。标准侧栏插件使用 `format: 2`、`target: "slot"`、`slot: "sidebar"`、`contract: 1`，不填 `theme`。内嵌主题支持标准侧栏，外部主题需要在位置声明中指定 `standard: true` 并实现相同的挂载接口。

#### plugin.json

`theme`、`slot`、`contract` 必须与目标位置一致。`fields` 生成配置表单，设置会公开，请勿填写密钥。

```json
{{manifest}}
```

#### assets/main.js

以下 ES 模块适用于 `official-site` 的 `sidebar` v1。其他主题即使版本号相同，也可能使用不同的挂载接口，请核对作者文档。

```js
{{entry}}
```

### 挂载与卸载

`settings` 是插件配置，`slotSettings` 是位置配置。使用 `signal` 取消异步任务，在返回的清理函数中移除监听器和节点。

### 安装与调试

```sh
zip -r plugin.zip plugin.json assets
```

选择目标主题，检查并安装 ZIP，填写 `message` 后启用。每个位置只能启用一个插件。主题生效后刷新主站。修改包时递增 `version`。运行 `pnpm build:theme`（在 `resource/` 下）可生成 `dist/notice.zip`。

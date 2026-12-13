### 設置場所に合わせて開発する

ZIP 直下に `plugin.json`、`assets/` にスクリプトを置きます。内蔵テーマには設置場所がありません。未選択の場合は外部サンプルテーマのサイドバーを例にします。

#### plugin.json

`theme`、`slot`、`contract` は対象と一致させます。`fields` で定義した設定は公開されるため、秘密情報を含めないでください。

```json
{{manifest}}
```

#### assets/main.js

この ES モジュールは `official-site` の `sidebar` v1 向けです。同じバージョンでもテーマごとに API が異なります。作者の資料を確認してください。

```js
{{entry}}
```

### マウントと後処理

`settings` はプラグイン、`slotSettings` は設置場所の設定です。`signal` で非同期処理を中止し、返す関数でリスナーと要素を削除します。

### インストールと確認

```sh
zip -r plugin.zip plugin.json assets
```

テーマを選択し、ZIP を検査してインストールします。`message` を入力して有効化し、サイトを再読み込みします。設置場所ごとに有効化できるのは 1 つです。変更時は `version` を上げます。`resource/` で `pnpm build:theme` を実行すると `dist/notice.zip` が生成されます。

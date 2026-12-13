### 最小のテーマを作る

空のディレクトリに次の 2 ファイルを作成します。GoHTML と管理画面は本体が管理します。この例は公開サイトにタイトルだけを表示するので、テスト環境で試してください。

#### theme.json

`format` と `pageMajor` は 1 です。`id` は英小文字で始め、英小文字、数字、ハイフンのみを使います。`default` は予約語です。`fields` から管理フォームが生成され、値は公開されます。

```json
{{manifest}}
```

#### assets/main.js

ページデータと設定を読み取ります。実際のテーマでは `page.component` ごとに画面を描画し、リソースには相対パスを使います。

```js
{{entry}}
```

### プラグインの設置場所を定義する

以下の項目を追加します。テーマ側で `bundle.slots` を読み、プラグインの読み込みと解除を実装してください。呼び出し仕様を変えたら `contract` を増やします。

```json
"slots": [{ "id": "sidebar", "name": "Sidebar", "contract": 1 }]
```

### パッケージ化と確認

```sh
zip -r theme.zip theme.json assets
```

テーマ管理で ZIP を検査してインストールし、設定、有効化の後に再読み込みします。準備中なら再同期してください。変更時は `version` を上げます。`resource/` で `pnpm build:theme` を実行すると `dist/official-site.zip` が生成されます。

### ページのパス

- **閲覧**: `/` `/search` `/members` `/links` `/sponsors`
- **トピック**: `/p/post/:id` `/p/post/:id/:postNo`
- **カテゴリ**: `/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **ユーザー**: `/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **アカウント**: `/login` `/reset-password` `/oauth2/consent`
- **個人ページ**: `/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **投稿と管理**: `/publish` `/moderation` `/theme-preview`
- **テーマの対象外**: `/admin` `/admin/*path` `/terms` `/privacy` `/activate`

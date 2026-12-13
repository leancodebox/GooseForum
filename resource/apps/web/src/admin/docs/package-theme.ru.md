### Минимальная тема

Создайте два файла в пустой папке. За GoHTML и панель управления отвечает ядро. Этот пример выводит на сайте только заголовок, поэтому используйте тестовый сайт.

#### theme.json

Задайте `format` и `pageMajor` равными 1. Начните `id` со строчной латинской буквы. Допустимы только такие буквы, цифры и дефисы. `default` зарезервирован. `fields` описывает форму. Значения общедоступны.

```json
{{manifest}}
```

#### assets/main.js

Прочитайте данные страницы и настройки. В полной теме обработайте каждый `page.component`. Используйте относительные пути.

```js
{{entry}}
```

### Слот для плагина

Добавьте это свойство. Тема сама читает `bundle.slots`, загружает и отключает плагины. При изменении интерфейса увеличьте `contract`.

```json
"slots": [{ "id": "sidebar", "name": "Sidebar", "contract": 1 }]
```

### Сборка и проверка

```sh
zip -r theme.zip theme.json assets
```

Проверьте ZIP, установите, настройте и включите тему. Обновите страницу. Если ресурсы не готовы, повторите синхронизацию. После изменений увеличьте `version`. Команда `pnpm build:theme` в `resource/` создаёт `dist/official-site.zip`.

### Пути страниц

- **Обзор**: `/` `/search` `/members` `/links` `/sponsors`
- **Обсуждения**: `/p/post/:id` `/p/post/:id/:postNo`
- **Категории**: `/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **Пользователи**: `/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **Аккаунт**: `/login` `/reset-password` `/oauth2/consent`
- **Личный раздел**: `/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **Публикация и управление**: `/publish` `/moderation` `/theme-preview`
- **Вне темы**: `/admin` `/admin/*path` `/terms` `/privacy` `/activate`

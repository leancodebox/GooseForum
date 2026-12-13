### Start with a minimal theme

Create these two files in an empty directory. The core owns GoHTML and the admin UI. This example replaces the public site with a title, so use a test site.

#### theme.json

Set `format` and `pageMajor` to 1. Start `id` with a lowercase letter and use only lowercase letters, digits and hyphens. `default` is reserved. `fields` defines the admin form. Values are public.

```json
{{manifest}}
```

#### assets/main.js

Read page data and theme settings. A full theme renders each `page.component`. Use relative asset paths.

```js
{{entry}}
```

### Expose a plugin slot

Add this property to the manifest. The theme must read `bundle.slots` and load and unmount plugins itself. Increment `contract` when the interface changes.

```json
"slots": [{ "id": "sidebar", "name": "Sidebar", "contract": 1 }]
```

### Package and test

```sh
zip -r theme.zip theme.json assets
```

Inspect the ZIP in theme management, install, configure and activate it, then reload the site. Resync if assets are pending. Bump `version` after changes. Run `pnpm build:theme` in `resource/` for the full `dist/official-site.zip` example.

### Page paths

- **Browse**: `/` `/search` `/members` `/links` `/sponsors`
- **Topics**: `/p/post/:id` `/p/post/:id/:postNo`
- **Categories**: `/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **Users**: `/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **Account**: `/login` `/reset-password` `/oauth2/consent`
- **Personal**: `/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **Publishing and management**: `/publish` `/moderation` `/theme-preview`
- **Outside the theme**: `/admin` `/admin/*path` `/terms` `/privacy` `/activate`

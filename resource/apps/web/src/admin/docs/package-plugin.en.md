### Build for a slot

Place `plugin.json` at the ZIP root and the script in `assets/`. The built-in theme has no slots. Without a selection, this example targets the external sample theme’s sidebar.

#### plugin.json

Match `theme`, `slot` and `contract` exactly. `fields` defines the form. Settings are public; never include secrets.

```json
{{manifest}}
```

#### assets/main.js

This ES module targets `official-site` / `sidebar` v1. Other themes may use different mount APIs even at the same version. Check the author’s documentation.

```js
{{entry}}
```

### Mount and clean up

Read plugin values from `settings` and slot values from `slotSettings`. Cancel async work via `signal`. Return a function to remove listeners and DOM nodes.

### Install and debug

```sh
zip -r plugin.zip plugin.json assets
```

Choose the theme, inspect and install the ZIP, fill in `message` and enable the plugin. Only one plugin can run per slot. Reload the active site. Bump `version` after changes. Run `pnpm build:theme` in `resource/` to build `dist/notice.zip`.

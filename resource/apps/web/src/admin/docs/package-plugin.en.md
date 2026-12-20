### Build for a slot

Put `plugin.json` at the ZIP root and scripts in `assets/`. The example below is theme-specific. For a site plugin use `format: 2`, `target: "global"` and omit `theme`, `slot` and `contract`. For the portable sidebar use `format: 2`, `target: "slot"`, `slot: "sidebar"`, `contract: 1` without `theme`. The built-in theme supports this slot; external themes must implement its mount API and declare `standard: true`.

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

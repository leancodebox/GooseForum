# @gooseforum/client

The framework-independent JavaScript client for [GooseForum](https://github.com/leancodebox/GooseForum).
Read the page supplied by the server, navigate to another page, and call forum APIs
from a custom theme. Includes TypeScript declarations and has no runtime dependencies.

## Install

```sh
npm install @gooseforum/client
```

The package ships ES2022 modules. Bundle it with your theme using a tool such as
Vite. A browser cannot resolve the bare package name directly without an import map.
Use a runtime with Fetch and the standard web APIs. TypeScript projects need DOM
and DOM.Iterable declarations.

## Render the first page

Run this in your theme entry module after GooseForum has inserted the page data
and mount point. The first render does not make an HTTP request.

```js
import { createGooseClient } from '@gooseforum/client'

const gf = createGooseClient()
const page = gf.readInitialPayload()
const root = document.getElementById('goose-app')
if (!root) throw new Error('Missing theme mount point')

const title = document.createElement('h1')
title.textContent = page.meta.title
root.replaceChildren(title)
if (page.component === 'home.index') {
  for (const topic of page.props.topics ?? []) {
    const link = document.createElement('a')
    link.href = topic.url
    link.textContent = topic.title
    root.append(link, document.createElement('br'))
  }
}
document.getElementById('goose-splash')?.remove()
```

`gf.readInitialPayload()` reads `#goose-payload`, not the theme settings in
`#goose-site-bundle`. For subsequent navigation, `await gf.pages.fetch('/categories')`
requests a page as JSON. It does not update the DOM or browser history.
Check `page.component` before using component-specific props, including on 404 pages.

## Authentication

Browser requests use the current same-origin session by default. For password
login, use Web Crypto on HTTPS or localhost. Pass the site's CAPTCHA fields
when required. Call the following function from your login form:

```ts
import { createGooseClient, loginWithPassword, type PasswordLoginInput } from '@gooseforum/client'

const gf = createGooseClient()
export async function signIn(input: PasswordLoginInput) {
  const result = await loginWithPassword(gf.api.auth, input)
  return result?.mfaRequired ? 'mfa' : 'signed-in'
}
```

If the result is `mfa`, collect the code and await `gf.api.auth.mfaLogin(code)`
before treating the user as signed in. Use `await gf.api.auth.logout()` to sign out.
For non-browser use, supply `baseURL` and a custom `fetch` to `createGooseClient`
as needed. The SDK does not maintain a server-side cookie jar.

## Requests and errors

The following examples use the same `gf` instance. Topic actions use
`1` to enable and `2` to disable. Only send writes in response to user actions.

```ts
import { GooseClientError, GooseProtocolError } from '@gooseforum/client'

async function setBookmark(topicId: number, enabled: boolean) {
  try {
    return await gf.api.topics.bookmark(topicId, enabled ? 1 : 2)
  } catch (error) {
    if (error instanceof GooseProtocolError) {
      console.error('Unexpected server response', error.status)
    } else if (error instanceof GooseClientError) {
      console.error('Request failed', error.status, error.messageCode)
    }
    throw error
  }
}
```

An HTTP 200 response can still carry a business error. Check the protocol
subclass first. Network errors and cancellations can also come directly from Fetch.
For custom endpoints using the GooseForum response envelope, `gf.request` unwraps
the result and `gf.requestWithMeta` also returns message metadata.

## Long polling

`gf.api.events` performs **one** poll. It does not start a background subscription.

```ts
async function pollOnce(viewerId: number, signal: AbortSignal) {
  const { siteCursor, unreadCursor, reportCursor } = await gf.api.status(signal)
  return gf.api.events(undefined, signal, {
    viewerId, siteCursor, unreadCursor, reportCursor,
  })
}
```

Use the current viewer ID (0 for guests). For a continuous listener, obtain
the snapshot once, apply events in order and advance only the cursors returned
by each event. Preserve unchanged cursors across empty polls. Cancel the request
when leaving the page. On a viewer conflict, discard the old viewer's state
and reload the page. Back off on transient failures.

## Public entry points

| Import | Purpose |
| --- | --- |
| `@gooseforum/client` | Main client, errors, helpers and types. Start here for themes. |
| `@gooseforum/client/contracts` | Page payload types and component names |
| `@gooseforum/client/api` | Site API factory and types |
| `@gooseforum/client/browser` | Browser payload, document and authentication helpers |
| `@gooseforum/client/admin` | Administration API and types; server permissions still apply |
| `@gooseforum/client/i18n/locale` | Locale helpers |
| `@gooseforum/client/trust-limits` | Trust-level limits |
| `@gooseforum/client/trust-validation` | Trust-level validation helpers |

The SDK version and the page protocol version are independent. By default the
client accepts page payloads with major version 1 and known component names.
Envelope validation does not check every field in `props`. Use `pages.validate`
for additional checks. During 0.x, pin the SDK version for reproducible theme
builds and verify against your target server before upgrading.

## License

MIT. See [LICENSE](./LICENSE).

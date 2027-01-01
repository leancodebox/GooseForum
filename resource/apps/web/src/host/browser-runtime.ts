import {
  createGooseSession,
  createSessionApi,
  GooseProtocolError,
  type AnyPagePayload,
  type PagePayload,
} from '@gooseforum/client'
export {
  applyBrowserLocale,
  applyBrowserTheme,
  detectBrowserLocale,
  detectBrowserTheme,
  prepareBrowserDocument as prepareDocument,
  queueBrowserFlash,
} from '@gooseforum/runtime/browser-host'

type BrowserPage = AnyPagePayload | PagePayload<unknown, 'admin.shell'>
export const session = createGooseSession<BrowserPage>({ pages: { components: ['admin.shell'] } })

export const browserPageSource = {
  api: createSessionApi(session.http),
  readInitial() {
    if (hasEmbeddedPagePayload()) return session.readInitialPayload()
    if (import.meta.env.DEV) return undefined
    throw new GooseProtocolError('Missing embedded GooseForum page payload')
  },
  load(url: URL, signal?: AbortSignal) {
    return session.pages.fetch(pageRequestPath(url.pathname + url.search), { signal })
  },
}

function hasEmbeddedPagePayload() {
  return Boolean(document.querySelector('#goose-payload'))
}

export function pageRequestPath(
  pageUrl: string,
  embedded = hasEmbeddedPagePayload(),
  development = import.meta.env.DEV,
) {
  return embedded || !development ? pageUrl : `/__goose_page${pageUrl}`
}

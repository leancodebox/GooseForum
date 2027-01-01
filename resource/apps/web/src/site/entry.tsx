import { createSiteApi, GooseProtocolError, type AnyPagePayload } from '@gooseforum/client'
import type { AreaNavigation } from '@gooseforum/runtime'
import { detectBrowserLocale, readLocalePreference } from '@gooseforum/runtime/browser-host'
import { prepareGoosePage } from '@gooseforum/runtime/prepared-page'
import { prepareGooseTranslations, goosePageNamespaces } from '@gooseforum/runtime/i18n'
import { preloadPageIcons } from '@gooseforum/theme-default/app/site-app'
import type { PageSource } from '@gooseforum/runtime/page-source'
import { browserPageSource, session } from '../host/browser-runtime'
import { SiteApp } from './SiteApp'
export { default as stylesheet } from '@gooseforum/theme-default/styles/site.css?url'

const sitePageSource: PageSource = {
  api: createSiteApi(session.http, session.uploads),
  async load(url, signal) {
    const page = await browserPageSource.load(url, signal)
    if (page.component === 'admin.shell') throw new GooseProtocolError('Expected a forum page')
    return page
  },
}

export async function prepare(page: AnyPagePayload, url: URL) {
  const locale = detectBrowserLocale(readLocalePreference(url), page.layout.site.defaultLocale)
  await Promise.all([
    preloadPageIcons(page),
    prepareGooseTranslations(locale, goosePageNamespaces(page.component)),
    prepareGoosePage(page.component),
  ])
  return (navigateArea: AreaNavigation, ready: () => void) =>
    <SiteApp key={url.href} pageSource={sitePageSource} initialPage={page} navigateArea={navigateArea} onInitialContentReady={ready} />
}

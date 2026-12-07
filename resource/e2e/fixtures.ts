import { test as base, expect, type Route } from '@playwright/test'
import { fileURLToPath } from 'node:url'
import { renderMarkdown } from '../packages/markdown/src/index'

export function fulfillSiteEvents(route: Route, events: object[]) {
  const viewerId = new URL(route.request().url()).searchParams.get('viewerId')
  return route.fulfill({ json: events, headers: viewerId === null ? undefined : { 'X-Goose-Event-Viewer': viewerId } })
}

export function fulfillSiteSnapshot(route: Route, snapshot: object) {
  if (new URL(route.request().url()).pathname === '/api/forum/events') {
    return fulfillSiteEvents(route, [{ channel: 'site', type: 'status.snapshot', data: snapshot }])
  }
  return route.fulfill({ json: { code: 0, result: snapshot } })
}

// These UI tests run Vite without Go. Individual tests override routes as needed.
export const test = base.extend({
  page: async ({ page }, use) => {
    await page.route(/\/api\/forum\/(?:status|events)(?:\?.*)?$/, route => fulfillSiteSnapshot(route, { deploymentId: 'e2e', unread: { notifications: false, messages: false } }))
    await page.route('**/file/attachments/policy', route => route.fulfill({
      json: { code: 0, result: { enabled: true, maxFileSizeKb: 5120, maxFilesPerPost: 5, extensions: ['.txt', '.pdf', '.zip'] } },
    }))
    await page.route('**/api/markdown-preview', route => {
      const { content, sourceVersion } = route.request().postDataJSON()
      return route.fulfill({ json: { code: 0, result: renderMarkdown(content, sourceVersion) } })
    })
    await page.route('**/api/admin/announcement-preview', route => {
      const { content } = route.request().postDataJSON()
      return route.fulfill({ json: { code: 0, result: renderMarkdown(content, 0) } })
    })
    await page.route('**/static/**', route => route.fulfill({
      path: fileURLToPath(new URL(`../${new URL(route.request().url()).pathname.slice(1)}`, import.meta.url)),
    }))
    await use(page)
  },
})
export { expect }

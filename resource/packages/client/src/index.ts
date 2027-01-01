import { readInitialPayload as readBrowserPayload } from './browser.js'
import { createHttpClient, type GooseClientOptions } from './http/client.js'
import { createPageClient, type PageClientOptions } from './pages.js'
import type { ImageUploadPolicy } from './api/image-upload.js'
import { createSiteApi } from './api/site.js'
import { createAdminApi } from './admin/api.js'
import type { AnyPagePayload } from './contracts/page-components.js'
import type { PagePayload } from './contracts/payload.js'

export * from './frames.js'
export * from './contracts/index.js'
export * from './http/client.js'
export * from './http/error.js'
export * from './pages.js'
export * from './api/index.js'
export * from './browser-auth.js'
export * from './document.js'
export * from './i18n/locale.js'
export * from './format.js'
export * from './admin/index.js'
export * from './trust.js'
export type { TrustLimitField } from './trust-limits.js'

export interface CreateGooseClientOptions extends GooseClientOptions {
  pages?: PageClientOptions
}

export function createGooseSession<TPage extends PagePayload = AnyPagePayload>(options: CreateGooseClientOptions = {}) {
  const http = createHttpClient(options)
  const uploads: ImageUploadPolicy = {}
  const pages = createPageClient<TPage>(http, {
    ...options.pages,
    validate(page) {
      options.pages?.validate?.(page)
      uploads.mode = page.layout.site?.imageUploadMode
    },
  })
  return {
    http,
    uploads,
    pages,
    readInitialPayload(root?: ParentNode) {
      return readBrowserPayload(pages, root)
    },
  }
}

export function createGooseClient<TPage extends PagePayload = AnyPagePayload>(options: CreateGooseClientOptions = {}) {
  const { http, uploads, pages, readInitialPayload } = createGooseSession<TPage>(options)
  return {
    pages,
    api: createSiteApi(http, uploads),
    admin: createAdminApi(http, uploads),
    request: http.request,
    requestWithMeta: http.requestWithMeta,
    resolve: http.resolve,
    readInitialPayload,
  }
}

export type GooseClient = ReturnType<typeof createGooseClient>

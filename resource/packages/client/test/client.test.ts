import { describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import {
  createGooseClient,
  formatCompactNumber,
  formatIPLocation,
  GooseClientError,
  GooseProtocolError,
  normalizeLocale,
  pageComponents,
} from '../src/index.js'

function pagePayload(overrides: Record<string, unknown> = {}) {
  return {
    component: 'home.index',
    props: { topics: [] },
    meta: { title: 'GooseForum' },
    layout: {},
    url: '/',
    version: '1.0',
    ...overrides,
  }
}

function jsonResponse(value: unknown, status = 200) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('i18n contracts', () => {
  it.each([
    ['zh-CN', 'zh'],
    ['EN_us', 'en'],
    ['ja,zh;q=0.9', 'ja'],
    ['it-IT', 'it'],
    ['ru-RU', 'ru'],
    ['ko-KR', 'ko'],
    ['fr-CA', 'fr'],
    ['unknown', undefined],
  ])('normalizes %s to %s', (input, expected) => {
    expect(normalizeLocale(input)).toBe(expected)
  })

})

describe('format contracts', () => {
  it('uses the first available nonblank place name when preferred languages are missing', () => {
    const region = { en: ' ', de: 'Bayern' }
    const city = { und: '', it: '   ', de: 'München' }
    expect(formatIPLocation({ region, city }, 'ja')).toBe('Bayern / München')
    expect(formatIPLocation({ region: {}, city: { de: ' ' } }, 'ja')).toBe('')
  })

  it('prefers the current language, English and untagged names over other languages', () => {
    const city = { de: 'München', und: 'Munich (local)', en: 'Munich', it: 'Monaco di Baviera' }
    expect(formatIPLocation({ city }, 'it-IT')).toBe('Monaco di Baviera')
    expect(formatIPLocation({ city }, 'ja')).toBe('Munich')
    expect(formatIPLocation({ city: { ...city, en: '' } }, 'ja')).toBe('Munich (local)')
  })

  it.each([
    [999, '999'],
    [1_250, '1.3k'],
    [12_500, '13k'],
    [1_250_000, '1.3m'],
  ])('formats %d as %s', (value, expected) => {
    expect(formatCompactNumber(value)).toBe(expected)
  })
})

describe('page client', () => {
  it('requests page payloads with the protocol headers', async () => {
    const fetchMock = vi.fn(async () => jsonResponse(pagePayload()))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    const payload = await client.pages.fetch('/?sort=hot')

    expect(payload.component).toBe('home.index')
    expect(fetchMock).toHaveBeenCalledOnce()
    const [url, init] = fetchMock.mock.calls[0]!
    expect(url).toBe('https://forum.example/?sort=hot')
    expect(new Headers(init?.headers).get('X-Goose-Page')).toBe('true')
    expect(new Headers(init?.headers).get('Accept')).toBe('application/json')
  })

  it('accepts a structured 404 page', async () => {
    const client = createGooseClient({
      fetch: async () => jsonResponse(pagePayload({ component: 'error.index' }), 404),
    })

    await expect(client.pages.fetch('/missing')).resolves.toMatchObject({ component: 'error.index' })
  })

  it('rejects incompatible payload versions', async () => {
    const client = createGooseClient({ fetch: async () => jsonResponse(pagePayload({ version: '2.0' })) })

    await expect(client.pages.fetch('/')).rejects.toBeInstanceOf(GooseProtocolError)
  })

  it('rejects unknown page components', async () => {
    const client = createGooseClient({
      fetch: async () => jsonResponse(pagePayload({ component: 'plugin.unknown' })),
    })

    await expect(client.pages.fetch('/')).rejects.toBeInstanceOf(GooseProtocolError)
  })

  it('supports extension page components without weakening the default client', () => {
    const client = createGooseClient({ pages: { components: ['plugin.dashboard'] } })

    expect(client.pages.parse(pagePayload({ component: 'plugin.dashboard' }))).toMatchObject({
      component: 'plugin.dashboard',
    })
  })

  it('can accept future components as generic payloads when explicitly enabled', () => {
    const client = createGooseClient({ pages: { allowUnknownComponents: true } })

    expect(client.pages.parse(pagePayload({ component: 'future.page' })).component).toBe('future.page')
  })

  it.each([
    ['props', undefined, 'props'],
    ['meta', undefined, 'meta'],
    ['layout', undefined, 'layout'],
    ['url', undefined, 'url'],
  ])('rejects payloads missing the %s envelope field', (field, value, expected) => {
    const client = createGooseClient()

    expect(() => client.pages.parse(pagePayload({ [field]: value }))).toThrow(expected)
  })

  it('runs application-specific payload validation', () => {
    const validate = vi.fn(() => { throw new Error('invalid site contract') })
    const client = createGooseClient({ pages: { validate } })

    expect(() => client.pages.parse(pagePayload())).toThrow('invalid site contract')
    expect(validate).toHaveBeenCalledOnce()
  })

  it('reads and validates the embedded initial payload', () => {
    const client = createGooseClient({ fetch: async () => jsonResponse({}) })
    const root = {
      querySelector: () => ({ textContent: JSON.stringify(pagePayload()) }),
    } as unknown as ParentNode

    expect(client.readInitialPayload(root).component).toBe('home.index')
  })

  it('keeps the public page component list unique', () => {
		expect(pageComponents).toHaveLength(21)
    expect(new Set(pageComponents).size).toBe(pageComponents.length)
  })

  it('matches the public page components declared by the Go server', () => {
    const source = readFileSync(
      new URL('../../../../app/http/controllers/forum/page_component.go', import.meta.url),
      'utf8',
    )
    const serverComponents = [...source.matchAll(/PageComponent\w+\s+PageComponent\s*=\s*"([^"]+)"/g)]
      .map((match) => match[1])
      .filter((component) => component !== 'admin.shell')

    expect(serverComponents).toEqual([...pageComponents])
  })
})

describe('API client', () => {
  it('serializes JSON and unwraps the result envelope', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: { id: 42 } }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    const result = await client.request<{ id: number }>('/api/example', {
      method: 'POST',
      json: { title: 'hello' },
    })

    expect(result).toEqual({ id: 42 })
    const [, init] = fetchMock.mock.calls[0]!
    expect(new Headers(init?.headers).get('Content-Type')).toBe('application/json')
    expect(init?.body).toBe(JSON.stringify({ title: 'hello' }))
  })

  it('preserves structured server errors', async () => {
    const client = createGooseClient({
      fetch: async () => jsonResponse({
        code: 1001,
        messageCode: 'topic.notFound',
        params: { id: 7 },
      }),
    })

    const error = await client.request('/api/example').catch((reason) => reason)
    expect(error).toBeInstanceOf(GooseClientError)
    expect(error).toMatchObject({ code: 1001, messageCode: 'topic.notFound', params: { id: 7 } })
  })

  it('preserves successful message metadata when requested', async () => {
    const client = createGooseClient({
      fetch: async () => jsonResponse({
        code: 0,
        messageCode: 'auth.register.success',
        params: { email: 'user@example.com' },
        result: 42,
      }),
    })

    await expect(client.requestWithMeta<number>('/api/example')).resolves.toEqual({
      value: 42,
      message: undefined,
      messageCode: 'auth.register.success',
      params: { email: 'user@example.com' },
    })
  })

  it('sends an optional invitation code when registering', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: true }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.api.auth.register({
      accepted: true,
      username: 'invited-user', email: 'invited@example.com', password: 'password123',
      captchaId: 'captcha', captchaCode: 'answer', invitationCode: 'gf_inv_link', locale: 'en',
    })

    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({
      accepted: true, userName: 'invited-user', email: 'invited@example.com', passWord: 'password123',
      locale: 'en', captchaId: 'captcha', captchaCode: 'answer', invitationCode: 'gf_inv_link',
    }))
  })

  it('exposes typed domain APIs with stable routes and payloads', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: true }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.api.topics.like(42, 1)
    await client.api.notifications.list('unread', 10, 30)
    await client.api.themes.publish()

    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(fetchMock.mock.calls[0]?.[0]).toBe('https://forum.example/api/forum/topics/like')
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({ topicId: 42, action: 1 }))
    expect(fetchMock.mock.calls[1]?.[0]).toBe('https://forum.example/api/forum/notifications?filter=unread&cursor=10&limit=30')
    expect(fetchMock.mock.calls[2]?.[0]).toBe('https://forum.example/api/admin/publish-site-theme')
  })

  it('exposes post revision read APIs with cursor parameters', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: { items: [], nextCursor: 0, hasMore: false } }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.api.posts.revisions(42, 7, 10)
    await client.api.posts.revision(42, 3)

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/forum/posts/revisions?postId=42&cursor=7&limit=10',
      'https://forum.example/api/forum/posts/revision?postId=42&revisionNo=3',
    ])
  })

  it('exposes admin category APIs without coupling them to a UI framework', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.admin.categories.list()
    await client.admin.categories.saveAccess(7, [{ accessGroupId: 3, level: 2 }])
    await client.admin.categories.addModerator(7, { userId: 42 })

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/category-list',
      'https://forum.example/api/admin/category-access/save',
      'https://forum.example/api/admin/category-moderator-add',
    ])
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({
      categoryId: 7,
      grants: [{ accessGroupId: 3, level: 2 }],
    }))
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe(JSON.stringify({ categoryId: 7, userId: 42 }))
  })

  it('exposes access-group administration with stable request bodies', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: 7 }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.admin.accessGroups.save({ name: 'Staff', joinMode: 'invite_only', status: 1 })
    await client.admin.accessGroups.saveMember({ groupId: 7, username: 'goose', memberRole: 'manager' })
    await client.admin.accessGroups.reviewApplication(7, 19, true)

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/access-group/save',
      'https://forum.example/api/admin/access-group/member-save',
      'https://forum.example/api/admin/access-group/application-review',
    ])
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe(JSON.stringify({ groupId: 7, memberId: 19, approve: true }))
  })

  it('exposes role administration with stable request bodies', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.admin.roles.list()
    await client.admin.roles.permissions()
    await client.admin.roles.save({ id: 4, roleName: 'Moderator', permissions: [2, 4] })
    await client.admin.roles.delete(4)

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/role-list',
      'https://forum.example/api/admin/get-permission-list',
      'https://forum.example/api/admin/role-save',
      'https://forum.example/api/admin/role-delete',
    ])
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe(JSON.stringify({ id: 4, roleName: 'Moderator', permissions: [2, 4] }))
  })

  it('exposes user editing and badge administration', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.admin.users.edit({ userId: 9, status: 0, validate: 1, roleId: 3 })
    await client.admin.users.badgeOptions(9)
    await client.admin.users.saveBadges(9, ['helper'])

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/user-edit',
      'https://forum.example/api/admin/user-badge-options',
      'https://forum.example/api/admin/save-user-badges',
    ])
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe(JSON.stringify({ userId: 9, badgeCodes: ['helper'] }))
  })

  it('exposes registration invitation administration with stable request bodies', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.admin.users.registrationInvitations({ page: 1, pageSize: 20 })
    await client.admin.users.createRegistrationInvitation({ maxUses: 2, expiresAt: '2030-01-01T00:00:00Z' })
    await client.admin.users.revokeRegistrationInvitation(17)

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/registration-invitations?page=1&pageSize=20',
      'https://forum.example/api/admin/registration-invitations/create',
      'https://forum.example/api/admin/registration-invitations/revoke',
    ])
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ maxUses: 2, expiresAt: '2030-01-01T00:00:00Z' }))
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe(JSON.stringify({ id: 17 }))
  })

  it('exposes topic moderation with stable routes and request bodies', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: true }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.admin.topics.setCategories(12, [3, 7])
    await client.admin.topics.setPin(12, 20)
    await client.admin.topics.review('post', { id: 44, version: 2, action: 'reject', reason: 'spam' })

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/topics/categories-edit',
      'https://forum.example/api/admin/topics/pin-edit',
      'https://forum.example/api/admin/posts/review',
    ])
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({ topicId: 12, categoryId: [3, 7] }))
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe(JSON.stringify({ id: 44, version: 2, action: 'reject', reason: 'spam' }))
  })

  it('preserves cooldown parameters for avatar upload error messages', async () => {
    const client = createGooseClient({ fetch: async () => jsonResponse({
      code: 1, messageCode: 'upload.cooldown', params: { minutes: 7 },
    }) })
    await expect(client.api.uploads.avatar(new Blob())).rejects.toMatchObject({
      messageCode: 'upload.cooldown', params: { minutes: 7 },
    })
  })

  it('exposes page configuration and image upload contracts', async () => {
    const fetchMock = vi.fn(async (input: string | URL) => {
      const url = input.toString()
      if (url.endsWith('/api/admin/img-upload/init')) return jsonResponse({ code: 0, result: { mode: 'proxy' } })
      if (url.endsWith('/api/admin/img-upload')) return jsonResponse({ code: 0, result: { url: '/file/img/logo.png' } })
      return jsonResponse({ code: 0, result: [] })
    })
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.admin.pages.saveLinks([{ name: 'Friends', links: [] }])
    await client.admin.pages.saveSponsors({ sponsors: { level0: [], level1: [], level2: [], level3: [] }, content: { title: 'Sponsors', description: '' }, contact: { title: '', description: '', buttonText: '', buttonLink: '' }, rules: [] })
    await client.admin.pages.uploadImage(new File(['logo'], 'logo.png', { type: 'image/png' }))

    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/save-friend-links',
      'https://forum.example/api/admin/save-sponsors',
      'https://forum.example/api/admin/img-upload/init',
      'https://forum.example/api/admin/img-upload',
    ])
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({ linksInfo: [{ name: 'Friends', links: [] }] }))
    expect(fetchMock.mock.calls[3]?.[1]?.body).toBeInstanceOf(FormData)
    expect(new Headers(fetchMock.mock.calls[3]?.[1]?.headers).has('Content-Type')).toBe(false)
  })

  it('continues negotiating uploads when an older server omits mode hints', async () => {
    const calls: string[] = []
    const client = createGooseClient({ fetch: async (input) => {
      const path = String(input)
      calls.push(path)
      return jsonResponse({ code: 0, result: path.endsWith('/init') ? { mode: 'proxy' } : { url: '/file/test.png' } })
    } })
    const file = new File(['image'], 'test.png', { type: 'image/png' })
    await client.api.uploads.image(file)
    await client.api.uploads.image(file)
    expect(calls).toEqual(['/file/img-upload/init', '/file/img-upload', '/file/img-upload/init', '/file/img-upload'])
  })

  it('uses page upload hints across the site and admin, and refreshes stale modes', async () => {
    const calls: string[] = []
    const client = createGooseClient({ fetch: async (input, init) => {
      const path = String(input)
      calls.push(path)
      if (path.endsWith('/init')) return jsonResponse({ code: 0, result: { mode: 'proxy' } })
      expect(init?.body).toBeInstanceOf(FormData)
      return jsonResponse({ code: 0, result: { url: '/file/test.png', imageUploadMode: calls.length === 2 ? 'direct' : 'proxy' } })
    } })
    const file = new File(['image'], 'test.png', { type: 'image/png' })
    client.pages.parse(pagePayload({ layout: { site: { imageUploadMode: 'proxy' } } }))
    await client.api.uploads.image(file)
    await client.admin.pages.uploadImage(file)
    await client.api.uploads.image(file)
    await client.api.uploads.image(file)
    expect(calls).toEqual(['/file/img-upload', '/api/admin/img-upload', '/file/img-upload/init', '/file/img-upload', '/file/img-upload'])
  })

  it.each(['success', 'cors', 'http'])('finishes a browser probe after %s', async (outcome) => {
    const path = '/api/admin/storage/connections/test-id/test'
    const calls: string[] = []
    const client = createGooseClient({ fetch: async (input, init) => {
      const url = String(input)
      calls.push(url)
      if (url === path + '?browser=true') return jsonResponse({ code: 0, result: {
        name: 'probe', upload: { url: 'https://bucket.example/probe', method: 'PUT', headers: { 'Content-Type': 'application/octet-stream' } },
      } })
      if (url === 'https://bucket.example/probe') {
        if (outcome === 'cors') throw new TypeError('blocked')
        expect(init?.method).toBe('PUT')
        expect(init?.body).toBe('probe')
        expect(init?.credentials).toBe('omit')
        return new Response(null, { status: outcome === 'success' ? 204 : 403 })
      }
      expect(JSON.parse(String(init?.body))).toEqual({ name: 'probe', uploaded: outcome === 'success' })
      return jsonResponse({ code: 0, result: true })
    } })
    await expect(client.admin.storage.test('test-id', true)).resolves.toBe(outcome === 'success')
    expect(calls).toEqual([path + '?browser=true', 'https://bucket.example/probe', path + '/finish'])
  })

  it('uploads images through a presigned PUT request', async () => {
    const fetchMock = vi.fn(async (input: string | URL) => {
      const url = input.toString()
      if (url.endsWith('/file/img-upload/init')) return jsonResponse({ code: 0, result: {
        mode: 'direct',
        name: '2026/09/image.png',
        upload: {
          url: 'https://bucket.example/image.png?signature=ok',
          method: 'PUT',
          headers: { 'Content-Type': 'image/png' },
          expiresAt: '2026-09-16T12:00:00Z',
        },
      } })
      if (url.startsWith('https://bucket.example/')) return new Response(null, { status: 204 })
      if (url.endsWith('/file/img-upload/complete')) return jsonResponse({ code: 0, result: { url: 'https://cdn.example/image.png' } })
      throw new Error(`unexpected request: ${url}`)
    })
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    const file = new File(['image'], 'image.png', { type: 'image/png' })

    await expect(client.api.uploads.image(file)).resolves.toBe('https://cdn.example/image.png')
    expect(fetchMock.mock.calls.map(([url]) => url.toString())).toEqual([
      'https://forum.example/file/img-upload/init',
      'https://bucket.example/image.png?signature=ok',
      'https://forum.example/file/img-upload/complete',
    ])
    const put = fetchMock.mock.calls[1]?.[1]
    expect(put?.method).toBe('PUT')
    expect(new Headers(put?.headers).get('Content-Type')).toBe('image/png')
    expect(put?.body).toBe(file)
  })

  it('exposes badge and file-resource administration', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    await client.admin.assets.deleteBadge('helper')
    await client.admin.assets.files({ page: 2, pageSize: 20 })
    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/badge-delete',
      'https://forum.example/api/admin/file-resources',
    ])
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ page: 2, pageSize: 20 }))
  })

  it('preserves badge recipient pagination and grant/revoke reasons', async () => {
    const recipients = { list: [{ userId: 9, username: 'alice', source: 'manual', reason: 'Community help' }], page: 2, size: 20, hasNext: false }
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: recipients }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    expect(await client.admin.assets.badgeRecipients({ code: 'helper', page: 2, pageSize: 20, search: 'alice' })).toEqual(recipients)
    await client.admin.assets.updateBadgeRecipient({ code: 'helper', userId: 9, action: 'grant', reason: '感谢贡献' })
    await client.admin.assets.updateBadgeRecipient({ code: 'helper', userId: 9, action: 'revoke', reason: 'Granted in error' })
    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/badge-recipients',
      'https://forum.example/api/admin/badge-recipient-update',
      'https://forum.example/api/admin/badge-recipient-update',
    ])
    expect(fetchMock.mock.calls.map(([, options]) => JSON.parse(String(options?.body)))).toEqual([
      { code: 'helper', page: 2, pageSize: 20, search: 'alice' },
      { code: 'helper', userId: 9, action: 'grant', reason: '感谢贡献' },
      { code: 'helper', userId: 9, action: 'revoke', reason: 'Granted in error' },
    ])
  })

  it('exposes paginated audit records', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: { list: [], page: 1, total: 0 } }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    await client.admin.audit.records({ page: 3, pageSize: 20 })
    expect(fetchMock.mock.calls[0]?.[0]).toBe('https://forum.example/api/admin/opt-record-page')
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({ page: 3, pageSize: 20 }))
  })

  it('exposes site and chrome settings contracts', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: {} }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    await client.admin.settings.saveSite({ siteName:'GooseForum',siteUrl:'https://forum.example',siteLogo:'',siteEmail:'',siteDescription:'',siteKeywords:'' })
    await client.admin.settings.saveChrome({ header:[],mainMenu:[],resources:[],sidebarGroups:[] })
    expect(fetchMock.mock.calls.map(([url])=>url)).toEqual(['https://forum.example/api/admin/save-site-settings','https://forum.example/api/admin/save-site-chrome'])
  })

  it('exposes mail and security settings contracts', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: {} }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    const mail = { enableMail:true,smtpHost:'smtp.example',smtpPort:587,useSSL:true,smtpUsername:'user',smtpPassword:'secret',fromName:'Forum',fromEmail:'noreply@example.com' }
    await client.admin.settings.testMail(mail, 'admin@example.com')
    await client.admin.settings.saveSecurity({ enableSignup:true,enableEmailVerification:true,allowedDomains:['example.com'] })
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({ settings:mail,testEmail:'admin@example.com' }))
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ settings:{ enableSignup:true,enableEmailVerification:true,allowedDomains:['example.com'] } }))
  })

  it('exposes posting and announcement settings contracts', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: {} }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    const posting = { textControl:{minPostLength:5,maxPostLength:50000,minTitleLength:5,maxTitleLength:100,newUserPostCooldownMinutes:0,maxDailyTopicsPerUser:10},uploadControl:{allowAttachments:true,authorizedExtensions:['.png'],maxAttachmentSizeKb:5120,maxDailyUploadsPerUser:10,newUserUploadCooldownMinutes:0} }
    await client.admin.settings.savePosting(posting)
    await client.admin.settings.saveAnnouncement({ enabled:true,content:'Hello' })
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({ settings:posting }))
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ settings:{ enabled:true,content:'Hello' } }))
  })

  it('exposes HTTP notify and sensitive-word contracts', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: { words: [] } }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    await client.admin.settings.saveHttpNotify({ enabled:false,endpoints:[] })
    await client.admin.settings.deleteSensitiveWord(7)
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe(JSON.stringify({ settings:{ enabled:false,endpoints:[] } }))
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ id:7 }))
  })

  it('exposes OAuth and OIDC provider contracts', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: {} }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    await client.admin.settings.saveOAuth({ providers:[] })
    await client.admin.settings.saveOIDCStatus(true)
    await client.admin.settings.rotateOIDCClientSecret('client-id')
    expect(fetchMock.mock.calls.map(([url])=>url)).toEqual(['https://forum.example/api/admin/save-oauth-settings','https://forum.example/api/admin/oidc-provider','https://forum.example/api/admin/oidc-clients/rotate-secret'])
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe(JSON.stringify({ clientId:'client-id' }))
  })

  it('exposes administrator OIDC grant and recovery contracts', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: true }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    await client.admin.settings.oidcClientGrants('client-id', '20', '21')
    await client.admin.settings.revokeOIDCClientGrant('client-id', '21')
    await client.admin.settings.deleteOIDCClient('client-id')
    await client.admin.settings.resetOIDCSigningKey()
    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([
      'https://forum.example/api/admin/oidc-clients/grants?clientId=client-id&after=20&userId=21',
      'https://forum.example/api/admin/oidc-clients/revoke-grant',
      'https://forum.example/api/admin/oidc-clients/delete',
      'https://forum.example/api/admin/oidc-provider/reset-signing-key',
    ])
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ clientId: 'client-id', userId: '21' }))
  })

  it('exposes dashboard statistics and traffic contracts', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })
    await client.admin.dashboard.statistics()
    await client.admin.dashboard.traffic('2026-01-01','2026-01-08')
    await client.admin.dashboard.version()
    expect(fetchMock.mock.calls.map(([url])=>url)).toEqual(['https://forum.example/api/forum/get-site-statistics','https://forum.example/api/admin/traffic-overview','https://forum.example/api/admin/server-version'])
  })

  it('sets JSON accept headers for GET domain APIs', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ fetch: fetchMock })

    await client.api.accessGroups.list()

    expect(new Headers(fetchMock.mock.calls[0]?.[1]?.headers).get('Accept')).toBe('application/json')
  })

  it('lists and revokes OIDC grants through the user API', async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ code: 0, result: [] }))
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await client.api.users.oidcGrants()
    await client.api.users.revokeOIDCGrant('gf_wiki')

    expect(fetchMock.mock.calls[0]?.[0]).toBe('https://forum.example/api/oidc/grants')
    expect(fetchMock.mock.calls[1]?.[0]).toBe('https://forum.example/api/oidc/grants/revoke')
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ clientId: 'gf_wiki' }))
  })

  it('uses raw JSON contracts for OIDC consent endpoints', async () => {
    const fetchMock = vi.fn(async (input: string | URL, init?: RequestInit) => {
      if (init?.method === 'POST') return jsonResponse({ redirect_url: 'https://client.example/callback' })
      return jsonResponse({
        client: { id: 'client-id', name: 'Example', public: true },
        scopes: ['openid'],
        expires_at: '2026-09-14T12:00:00Z',
      })
    })
    const client = createGooseClient({ baseURL: 'https://forum.example', fetch: fetchMock })

    await expect(client.api.oidc.consentDetails('interaction-id')).resolves.toMatchObject({
      client: { id: 'client-id' },
    })
    await expect(client.api.oidc.consentDecision('interaction-id', 'approve')).resolves.toEqual({
      redirect_url: 'https://client.example/callback',
    })

    expect(fetchMock.mock.calls[0]?.[0]).toBe('https://forum.example/oauth2/consent/details?interaction=interaction-id')
    expect(new Headers(fetchMock.mock.calls[0]?.[1]?.headers).get('Accept')).toBe('application/json')
    expect(fetchMock.mock.calls[1]?.[0]).toBe('https://forum.example/oauth2/consent')
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ interaction: 'interaction-id', decision: 'approve' }))
  })

  it('rejects malformed API envelopes', async () => {
    const client = createGooseClient({ fetch: async () => jsonResponse(null) })

    await expect(client.api.status()).rejects.toBeInstanceOf(GooseProtocolError)
  })
})

it('reads the events response directly and handles an empty HTTP 503', async () => {
  const event = [{ channel: 'me', type: 'notifications.changed', data: { notifications: true } }]
  const fetch = vi.fn()
    .mockResolvedValueOnce(jsonResponse(event))
    .mockResolvedValueOnce(new Response(null, { status: 503 }))
  const client = createGooseClient({ fetch })
  await expect(client.api.events(false)).resolves.toEqual(event)
  await expect(client.api.events(true)).rejects.toMatchObject({ status: 503 })
})

it('requires viewer confirmation before delivering events requested for sharing', async () => {
  const events = [{ channel: 'me', type: 'notifications.changed', data: { notifications: true } }]
  const fetch = vi.fn()
    .mockResolvedValueOnce(jsonResponse(events))
    .mockResolvedValueOnce(Response.json(events, { headers: { 'X-Goose-Event-Viewer': '8' } }))
    .mockResolvedValueOnce(Response.json(events, { headers: { 'X-Goose-Event-Viewer': '7' } }))
  const { api } = createGooseClient({ fetch })
  const known = { viewerId: 7 }
  await expect(api.events(undefined, undefined, known)).rejects.toBeInstanceOf(GooseProtocolError)
  await expect(api.events(undefined, undefined, known)).rejects.toBeInstanceOf(GooseProtocolError)
  await expect(api.events(undefined, undefined, known)).resolves.toEqual(events)
})

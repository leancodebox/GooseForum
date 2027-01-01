import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { expect, fulfillSiteEvents, fulfillSiteSnapshot, test } from './fixtures'
import { createHash, generateKeyPairSync } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const languageMenuLabels = ['简体中文', 'English', '日本語', '한국어', 'Français', 'Italiano', 'Русский']

const systemHeaderLinks = [
  { key: 'sponsors', label: 'Sponsors', url: '/sponsors' },
  { key: 'links', label: 'Links', url: '/links' },
]

const homePage = {
  component: 'home.index',
  props: {
    sort: 'latest',
    tabs: [{ key: 'latest', label: 'Latest', url: '/', active: true }],
    topics: [],
    pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: '' },
    announcement: { enabled: false, html: '' },
  },
  layout: {
    site: {
      name: 'GooseForum',
      description: 'Quality smoke test',
      logo: '',
      favicon: '',
      brandType: 'default',
      brandText: '',
      brandImage: '',
    },
    viewer: {
      id: 0,
      username: '',
      email: '',
      avatarUrl: '',
      isAuthenticated: false,
      canAccessAdmin: false,
      isModerator: false,
      requiresEmailVerification: false,
      adminPermissions: [],
    },
    header: [],
    sidebar: { activeKey: 'topics', categories: [] },
    footer: { links: [], primary: [] },
    unread: { notifications: false, messages: false },
    theme: { enabled: false, current: 'gf-light', themeColor: '#fbfdff' },
  },
  meta: { title: 'GooseForum quality smoke test' },
  url: '/',
  version: '1.0',
}

const adminPage = {
  ...homePage,
  component: 'admin.shell',
  props: {},
  layout: {
    ...homePage.layout,
    viewer: {
      ...homePage.layout.viewer,
      id: 1,
      username: 'admin',
      isAuthenticated: true,
      canAccessAdmin: true,
      isModerator: true,
      adminPermissions: [0],
    },
  },
  meta: { title: 'GooseForum admin quality smoke test' },
  url: '/admin',
}

const topicPage = {
  ...homePage,
  component: 'topic.detail',
  props: {
    topic: {
      id: 60,
      title: 'Topic detail',
      description: 'Description',
      url: '/p/test/60',
      topicStatus: 1,
      processStatus: 0,
      author: { id: 7, username: 'alice', avatarUrl: '' },
      participants: [{ id: 7, username: 'alice', avatarUrl: '' }],
      categories: [],
      replyCount: 0,
      maxPostNo: 1,
      viewCount: 10,
      likeCount: 0,
      isLiked: false,
      isBookmarked: false,
      isWatched: false,
      createdAt: '2026-09-14T08:00:00Z',
      updatedAt: '2026-09-14T08:00:00Z',
    },
    postStream: {
      posts: [{
        id: 61,
        topicId: 60,
        postNo: 1,
        content: 'Original body',
        renderedContent: '<p>Original body</p>',
        processStatus: 0,
        isHidden: false,
        canModerate: false,
        author: { id: 7, username: 'alice', avatarUrl: '' },
        createdAt: '2026-09-14T08:00:00Z',
        isOwnPost: true,
      }],
      replyTargets: [],
      beforePostNo: 1,
      afterPostNo: 1,
      hasBefore: false,
      hasAfter: false,
      total: 1,
      maxPostNo: 1,
    },
    hotTopics: [],
    permissions: { isOwnTopic: true, canPost: true, canModerateTopic: false },
  },
  layout: {
    ...homePage.layout,
    viewer: {
      ...homePage.layout.viewer,
      id: 7,
      username: 'alice',
      isAuthenticated: true,
    },
  },
  meta: { title: 'Topic detail' },
  url: '/p/test/60',
}

const publishPage = {
  ...homePage,
  component: 'publish.index',
  props: {
    topicId: 0,
    isEditing: false,
    categories: [{
      id: 4,
      name: 'Coding',
      color: '#8241d6',
      isRestricted: false,
      canCreate: true,
    }],
    topic: { title: '', content: '', categoryIds: [], topicStatus: 0 },
  },
  layout: {
    ...homePage.layout,
    viewer: {
      ...homePage.layout.viewer,
      id: 7,
      username: 'alice',
      isAuthenticated: true,
    },
  },
  meta: { title: 'Publish' },
  url: '/publish',
}

const publishedTopic = {
  id: 99,
  title: 'Freshly published topic',
  description: 'Published body',
  url: '/p/post/99',
  author: { id: 7, username: 'alice', avatarUrl: '' },
  participants: [{ id: 7, username: 'alice', avatarUrl: '' }],
  categories: [{ id: 4, name: 'Coding', url: '/c/Coding/4', color: '#8241d6' }],
  replyCount: 0,
  viewCount: 0,
  pinWeight: 0,
  processStatus: 0,
  activityText: '',
  lastUpdateTime: '2026-09-17T00:00:00Z',
}

const responsiveListBadge = {
  code: 'responsive-list-badge',
  type: 'system',
  grantMode: 'manual',
  name: 'Responsive list badge',
  description: 'Available to themes but hidden by the default topic list',
  iconType: 'image',
  iconKey: 'responsive-list-badge',
  iconUrl: '/responsive-list-badge.svg',
  color: 'blue',
  level: 'special',
  isEnabled: true,
  isWearable: true,
  sortOrder: 1,
  source: 'manual',
  reason: '',
  grantedAt: '2026-09-17T00:00:00Z',
}

const responsiveTopic = {
  ...publishedTopic,
  id: 101,
  title: 'How should a long topic title adapt cleanly across a compact mobile forum list?',
  description: 'The desktop summary remains unchanged.',
  url: '/p/test/60',
  author: { id: 12, username: 'responsive-author', avatarUrl: '', wornBadge: responsiveListBadge },
  participants: [{ id: 12, username: 'responsive-author', avatarUrl: '', wornBadge: responsiveListBadge }],
  categories: [
    { id: 4, name: 'Coding', url: '/c/Coding/4', color: '#8241d6' },
    { id: 5, name: 'Frontend', url: '/c/Frontend/5', color: '#0ea5e9' },
  ],
  replyCount: 128,
  viewCount: 6800,
  pinWeight: 10,
  discussionClosed: true,
  unseen: true,
}

const compactResponsiveTopic = {
  ...responsiveTopic,
  id: 102,
  isQuestion: true,
  solved: true,
  title: '构建编译缺了什么？',
  url: '/p/responsive/102',
  categories: [
    { id: 6, name: 'General', url: '/c/General/6', color: '#22c55e' },
  ],
  replyCount: 0,
  viewCount: 20,
  pinWeight: 0,
  unseen: false,
}

const responsiveTopics = [
  responsiveTopic,
  compactResponsiveTopic,
  ...Array.from({ length: 12 }, (_, index) => ({
    ...compactResponsiveTopic,
    id: 200 + index,
    solved: false,
    title: `A later page topic ${index + 1}`,
    url: '/p/test/60?transition=slow',
  })),
]

const publishedTopicPage = {
  ...topicPage,
  props: {
    ...topicPage.props,
    topic: {
      ...topicPage.props.topic,
      ...publishedTopic,
      topicStatus: 1,
      maxPostNo: 1,
      likeCount: 0,
      isLiked: false,
      isBookmarked: false,
      isWatched: false,
      createdAt: '2026-09-17T00:00:00Z',
      updatedAt: '2026-09-17T00:00:00Z',
    },
    postStream: {
      ...topicPage.props.postStream,
      posts: [{
        ...topicPage.props.postStream.posts[0],
        id: 100,
        topicId: 99,
        content: 'Published body',
        renderedContent: '<p>Published body</p>',
      }],
    },
  },
  meta: { title: 'Freshly published topic' },
  url: '/p/post/99',
}

const messagesPage = {
  ...homePage,
  component: 'messages.index',
  props: {
    conversations: [{
      id: 4,
      peerId: 9,
      peerUsername: 'bob',
      peerAvatar: '',
      lastMsg: 'OK',
      lastMsgTime: '2026-09-16T08:03:00Z',
      unreadCount: 0,
      convId: 4,
      peerUrl: '/u/9',
    }],
    suggestedUsers: [],
  },
  layout: {
    ...homePage.layout,
    viewer: {
      ...homePage.layout.viewer,
      id: 7,
      username: 'alice',
      isAuthenticated: true,
    },
  },
  meta: { title: 'Messages' },
  url: '/messages?userId=9',
}

const chatMessages = {
  list: [1, 2, 3, 4].map(id => ({
    id,
    senderId: 9,
    content: id === 1 ? 'An older, longer message remains visible.' : 'OK',
    msgType: 1,
    isRead: 1,
    createdAt: `2026-09-16T08:0${id}:00Z`,
    isSelf: false,
  })),
  hasMoreBefore: false,
  hasMoreAfter: false,
  nextBeforeId: 0,
  latestId: 4,
}

test.beforeEach(async ({ page }) => {
  let published = false
  await page.route('**/__goose_page/**', async route => {
    const url = route.request().url()
    if (url.includes('/p/test/60') && url.includes('transition=slow')) {
      await new Promise(resolve => setTimeout(resolve, 250))
    }
    await route.fulfill({
      json: url.includes('/admin')
        ? adminPage
        : url.includes('/messages')
          ? messagesPage
        : url.includes('/publish')
          ? publishPage
        : url.includes('/p/post/99')
          ? publishedTopicPage
        : url.includes('/p/test/60')
          ? topicPage
        : url.includes('responsive=topics')
          ? {
              ...homePage,
              props: {
                ...homePage.props,
                topics: responsiveTopics,
              },
            }
          : published
            ? {
                ...homePage,
                props: { ...homePage.props, topics: [publishedTopic] },
              }
            : homePage,
    })
  })
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const { pathname } = new URL(route.request().url())
    if (pathname === '/api/forum/get-site-statistics') return route.fulfill({ json: { code: 0, result: {
      userCount: 1, userMonthCount: 1, topicMaxId: 10, topicMonthCount: 1, postMaxId: 20, linksCount: 0,
    } } })
    if (pathname === '/api/admin/badges' || pathname === '/api/admin/traffic-overview') {
      return route.fulfill({ json: { code: 0, result: [] } })
    }
    if (pathname === '/api/admin/server-version') return route.fulfill({ json: { code: 0, result: { version: 'dev' } } })
    if (pathname === '/api/forum/status' || pathname === '/api/forum/events') return route.fallback()
    if (pathname === '/api/markdown-preview' || pathname === '/api/admin/announcement-preview') return route.fallback()
    if (route.request().url().includes('/api/forum/topics/watch')) {
      await route.fulfill({ json: { code: 0, result: true } })
      return
    }
    if (route.request().url().includes('/api/user-card')) {
      await route.fulfill({
        json: {
          code: 0,
          result: {
            userId: 12,
            username: 'responsive-author',
            nickname: 'Responsive Author',
            avatarUrl: '',
            profileCoverUrl: '',
            bio: '',
            signature: '',
            websiteName: '',
            website: '',
            prestige: 0,
            externalInformation: {},
            isAdmin: false,
            topicCount: 2,
            replyCount: 4,
            likeReceivedCount: 3,
            likeGivenCount: 1,
            followerCount: 5,
            followingCount: 6,
            collectionCount: 0,
            isOnline: true,
            isFollowing: false,
            isSelf: false,
            badges: [],
            lastActiveTime: new Date().toISOString(),
            createdAt: '2026-01-01T00:00:00Z',
          },
        },
      })
      return
    }
    if (route.request().url().includes('/api/admin/announcement')) {
      await route.fulfill({
        json: {
          code: 0,
          result: {
            enabled: true,
            content: '## Maintenance\n\nThe forum will be read-only tonight.',
          },
        },
      })
      return
    }
    if (route.request().url().includes('/api/admin/save-announcement')) {
      await route.fulfill({ json: { code: 0, result: true } })
      return
    }
    if (route.request().url().includes('/api/admin/oauth-settings')) {
      await route.fulfill({
        json: {
          code: 0,
          result: {
            siteUrl: 'https://forum.example/base/',
            providers: [{
              key: 'company-sso',
              displayName: 'Company SSO',
              kind: 'oidc',
              enabled: true,
              clientId: 'company-client',
              clientSecretConfigured: true,
              callbackUrl: 'https://forum.example/base/api/auth/company-sso/callback',
              discoveryUrl: 'https://identity.example/.well-known/openid-configuration',
              scopes: ['openid', 'profile', 'email'],
            }],
          },
        },
      })
      return
    }
    if (route.request().url().includes('/api/forum/chat/messages')) {
      const request = route.request().postDataJSON() as { afterId?: number }
      const result = request.afterId
        ? { ...chatMessages, list: [{ ...chatMessages.list[0], id: 5, content: 'A new message arrived.', createdAt: '2026-09-16T08:05:00Z' }], latestId: 5 }
        : chatMessages
      await route.fulfill({ json: { code: 0, result } })
      return
    }
    if (route.request().url().includes('/api/forum/topics/write')) {
      const input = route.request().postDataJSON() as { title?: string }
      if ((input.title || '').length < 3) {
        await route.fulfill({
          json: {
            code: 1,
            messageCode: 'topic.title.tooShort',
            params: { minLength: 3 },
          },
        })
        return
      }
      published = true
      await route.fulfill({
        json: { code: 0, result: { id: 99, moderationStatus: 'approved' } },
      })
      return
    }
    await route.fulfill({ json: [] })
  })
})

test('presents the OAuth callback as explained copyable segments', async ({ page }, testInfo) => {
  await page.goto('/admin/settings/oauth?lang=zh')
  await expect(page.getByRole('heading', { name: 'OAuth 登录', exact: true })).toBeVisible()

  const callback = page.getByLabel('回调地址', { exact: true })
  await expect(callback).toHaveText('https://forum.example/base/api/auth/company-sso/callback')
  await page.getByText('/api/auth/', { exact: true }).hover()
  await expect(page.getByRole('tooltip')).toHaveText('GooseForum 固定的 OAuth 回调路径。')
  await expect(page.getByRole('button', { name: '复制完整回调地址' })).toBeEnabled()

  const callbackBox = await callback.boundingBox()
  const viewport = page.viewportSize()
  if (!callbackBox || !viewport) throw new Error('OAuth callback layout was not measurable')
  expect(callbackBox.x).toBeGreaterThanOrEqual(0)
  expect(callbackBox.x + callbackBox.width).toBeLessThanOrEqual(viewport.width)

  await page.getByRole('button', { name: '删除提供方' }).click()
  await expect(page.getByRole('dialog')).toContainText('删除这个 OAuth 提供方？')
  await page.getByRole('button', { name: '取消' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await testInfo.attach('oauth-callback-segments', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('composer resizing preserves text and restores the preferred height after maximizing', async ({ page, isMobile }) => {
  await page.route('**/__goose_page/?lang=en', route => route.fulfill({ json: { ...homePage, layout: publishPage.layout } }))
  await page.goto('/?lang=en')
  await page.getByRole('link', { name: 'New topic' }).click()
  const panel = page.getByRole('region', { name: 'Publish topic' })
  const handle = panel.getByRole('separator', { name: 'Resize composer height' })
  const viewport = page.viewportSize()!
  const height = () => panel.evaluate(node => node.clientHeight + node.clientTop * 2)
  if (isMobile) {
    await expect(panel).toBeVisible()
    await expect(handle).toBeHidden()
    await expect.poll(height).toBe(viewport.height)
    return
  }
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const editor = panel.locator('textarea')
  await editor.fill('Selected words stay selected')
  await editor.evaluate(node => node.setSelectionRange(2, 7))
  const drag = async (dy: number) => {
    await handle.hover()
    const box = (await handle.boundingBox())!
    await page.mouse.down()
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2 + dy, { steps: 5 })
    await page.mouse.up()
  }
  const initial = await height()
  await drag(-70)
  await expect.poll(height).toBe(initial + 70)
  await expect.poll(() => page.locator('[data-slot="goose-page-content"]').evaluate(node => getComputedStyle(node, '::after').height)).toBe((initial + 70) + 'px')
  expect(await editor.evaluate(node => [node.selectionStart, node.selectionEnd])).toEqual([2, 7])
  await drag(-160)
  await expect(panel).toHaveCSS('width', viewport.width + 'px')
  await expect.poll(height).toBe(viewport.height)
  await panel.getByRole('button', { name: 'Choose category' }).click()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(panel).toHaveAttribute('data-expanded', 'true')
  await panel.getByRole('button', { name: 'Minimize' }).click()
  await page.getByRole('button', { name: 'Restore window', exact: true }).click()
  await expect(panel).toHaveAttribute('data-expanded', 'true')
  await page.keyboard.press('Escape')
  await expect.poll(height).toBe(initial + 70)
  await expect(editor).toHaveValue('Selected words stay selected')
  await panel.locator('header').dblclick()
  await expect(panel).toHaveAttribute('data-expanded', 'true')
  await panel.getByRole('button', { name: 'Restore window' }).click()
  await handle.dblclick()
  await expect.poll(height).toBe(initial)
  await handle.press('Enter')
  await expect(panel.getByRole('button', { name: 'Restore window' })).toBeFocused()
  const background = page.getByRole('link', { name: 'New topic' })
  await background.evaluate(node => node.focus())
  await expect(panel.getByRole('button', { name: 'Restore window' })).toBeFocused()
  await page.keyboard.press('Escape')
  await background.focus()
  await expect(background).toBeFocused()
})

test('composer resizing remembers reply and topic sizes independently', async ({ page, isMobile }) => {
  await page.goto('/p/test/60?lang=en')
  const reply = page.getByRole('button', { name: 'Reply to topic', exact: true })
  await reply.click()
  const handle = page.getByRole('separator', { name: 'Resize composer height' })
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  await expect(panel).toBeVisible()
  if (isMobile) {
    await expect(handle).toBeHidden()
    await panel.getByRole('button', { name: 'Maximize' }).click()
    await expect(panel).toHaveCSS('height', page.viewportSize()!.height + 'px')
    return
  }
  await handle.press('ArrowUp')
  const preferred = await handle.getAttribute('aria-valuenow')
  await panel.getByRole('button', { name: 'Maximize' }).click()
  await reply.evaluate(node => node.focus())
  await expect(reply).not.toBeFocused()
  await panel.getByRole('button', { name: 'Close', exact: true }).click()
  await reply.click()
  await expect(handle).toHaveAttribute('aria-valuenow', preferred!)
  await page.route('**/__goose_page/?lang=en', route => route.fulfill({ json: { ...homePage, layout: publishPage.layout } }))
  await page.goto('/?lang=en')
  await page.getByRole('link', { name: 'New topic' }).click()
  await handle.press('End')
  await expect(handle).toHaveAttribute('aria-valuenow', String(Math.floor(page.viewportSize()!.height * 0.85)))
  await page.goto('/p/test/60?lang=en')
  await reply.click()
  await expect(handle).toHaveAttribute('aria-valuenow', preferred!)
})

test('keeps the category topic draft across navigation and yields to replies', async ({ page, isMobile }, testInfo) => {
  await page.route('**/__goose_page/c/Coding/4*', route => route.fulfill({ json: {
    ...homePage, component: 'category.index', layout: publishPage.layout, url: '/c/Coding/4',
    props: {
      ...homePage.props, category: publishedTopic.categories[0],
      topics: [{ ...publishedTopic, id: 60, title: 'Existing discussion', url: '/p/test/60' }],
    },
  } }))
  await page.goto('/c/Coding/4?lang=en')
  await page.getByRole('link', { name: 'New topic' }).click()
  const panel = page.getByRole('region', { name: 'Publish topic' })
  await expect(panel.getByRole('button', { name: 'Coding' })).toBeVisible()
  await panel.getByPlaceholder('Enter topic title').fill('Work in progress')
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await panel.locator('textarea').fill('Draft body')
  await expect(panel).toBeInViewport({ ratio: 0.99 })
  await testInfo.attach('publish-dock', { body: await page.screenshot(), contentType: 'image/png' })
  if (!isMobile) {
    await panel.getByRole('button', { name: 'Maximize' }).click()
    await panel.getByRole('button', { name: 'Restore window' }).click()
  }
  await panel.getByRole('button', { name: 'Minimize' }).click()
  await page.getByRole('link', { name: 'Existing discussion' }).click()
  const restore = page.getByRole('button', { name: 'Restore window' })
  await expect(restore).toBeVisible()
  await page.getByRole('button', { name: 'Reply to topic', exact: true }).click()
  await expect(restore).toBeHidden()
  await page.locator('.goose-composer-surface[data-state="open"] header').getByRole('button', { name: 'Close' }).click()
  await restore.click()
  await expect(panel.getByPlaceholder('Enter topic title')).toHaveValue('Work in progress')
  await expect(panel.locator('textarea')).toHaveValue('Draft body')
  await panel.getByRole('button', { name: 'Close', exact: true }).click()
  await page.getByRole('button', { name: 'Continue editing' }).click()
  await expect(panel.locator('textarea')).toHaveValue('Draft body')
})

test('dock switches main category, toggles preview and keeps attachments next to the toolbar', async ({ page, isMobile }) => {
  await page.route('**/__goose_page/?lang=en', route => route.fulfill({ json: { ...homePage, layout: publishPage.layout } }))
  const coding = publishPage.props.categories[0]
  await page.route('**/__goose_page/publish*', route => route.fulfill({ json: {
    ...publishPage, props: { ...publishPage.props, categories: [coding, { ...coding, id: 6, name: 'Design' }, { ...coding, id: 7, name: 'Projects' }] },
  } }))
  await page.route('**/file/attachments/policy', route => route.fulfill({ json: { code: 0, result: {
    enabled: true, maxFilesPerPost: 3, maxFileSizeKb: 512, extensions: ['.txt'],
  } } }))
  await page.route('**/file/attachments', route => route.fulfill({ json: { code: 0, result: {
    id: 401, filename: 'notes.txt', size: 5, url: '/file/attachments/401',
  } } }))
  await page.goto('/?lang=en')
  await page.getByRole('link', { name: 'New topic' }).click()
  const panel = page.getByRole('region', { name: 'Publish topic' })
  await panel.getByRole('button', { name: 'Publish topic' }).click()
  const warning = panel.locator('header').getByRole('alert')
  await expect(warning).toHaveText('Select at least one category before publishing.')
  await panel.getByRole('button', { name: 'Choose category' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Coding' }).click()
  await dialog.getByRole('button', { name: 'Design' }).click()
  await dialog.getByRole('button', { name: 'Projects' }).click()
  await dialog.getByRole('button', { name: 'Set as main category: Design' }).click()
  await page.keyboard.press('Escape')
  await expect(warning).toHaveCount(0)
  await expect(panel.getByRole('button', { name: isMobile ? /Design.*\+2/ : /Design.*Coding.*Projects/ })).toBeVisible()
  const preview = panel.getByRole('button', { name: 'Preview', exact: true })
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await panel.locator('textarea').fill('Draft in source mode')
  await preview.click()
  await expect(preview).toHaveAttribute('aria-pressed', 'true')
  await preview.click()
  await expect(panel.locator('textarea')).toHaveValue('Draft in source mode')
  await panel.getByRole('button', { name: 'Upload attachment' }).click()
  await dialog.locator('input[type=file]').setInputFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('hello') })
  await expect(panel.getByRole('link', { name: 'notes.txt' })).toBeVisible()
  await page.keyboard.press('Escape')
  await panel.getByRole('button', { name: /notes.txt/ }).click()
  await expect(panel.getByRole('link', { name: 'notes.txt' })).toHaveCount(0)
})

test('dock keeps newer Markdown and blocks publication while images upload', async ({ page }) => {
  await page.route('**/__goose_page/?lang=en', route => route.fulfill({ json: { ...homePage, layout: publishPage.layout } }))
  await page.route('**/file/img-upload/init', route => route.fulfill({ json: { code: 0, result: { mode: 'proxy' } } }))
  let release!: () => void
  const pending = new Promise<void>(resolve => { release = resolve })
  await page.route('**/file/img-upload', async route => {
    await pending
    await route.fulfill({ json: { code: 0, result: { url: '/static/pic/icons/icon-192.png' } } })
  })
  await page.goto('/?lang=en')
  await page.getByRole('link', { name: 'New topic' }).click()
  const panel = page.getByRole('region', { name: 'Publish topic' })
  const publish = panel.getByRole('button', { name: 'Publish topic' })
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = panel.locator('textarea')
  await source.fill('First')
  await expect(publish).toBeEnabled()
  await panel.getByRole('button', { name: /Upload images/ }).click()
  const started = page.waitForRequest('**/file/img-upload')
  await page.locator('input[type=file][accept="image/*"]').setInputFiles(fileURLToPath(new URL('../static/pic/icons/icon-192.png', import.meta.url)))
  await started
  await source.fill('First and second')
  const blocked = await publish.isDisabled()
  release()
  await expect(source).toHaveValue(/icon-192.png/)
  await expect(source).toHaveValue(/First and second/)
  expect(blocked).toBe(true)
  await expect(publish).toBeEnabled()
})

test('shows a newly published topic when returning to the cached latest list', async ({ page }, testInfo) => {
  await page.route('**/__goose_page/?lang=en', route => route.fulfill({ json: { ...homePage, layout: publishPage.layout } }))
  await page.goto('/?lang=en')
  await expect(page.getByText('No topics yet')).toBeVisible()
  await page.getByRole('link', { name: 'New topic' }).click()
  await page.getByPlaceholder('Enter topic title').fill('Freshly published topic')
  await expect(page).toHaveURL('/?lang=en')
  await page.getByRole('button', { name: 'Choose category', exact: true }).click()
  await page.getByRole('searchbox', { name: 'Search categories' }).fill('Cod')
  await page.getByRole('dialog').getByRole('button', { name: 'Coding' }).click()
  await page.keyboard.press('Escape')
  await page.getByRole('textbox', { name: 'Write something…' }).fill('Published body')
  await page.getByRole('button', { name: 'Publish topic' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Freshly published topic' })).toBeVisible()

  await page.getByRole('link', { name: 'GooseForum' }).click()

  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('link', { name: 'Freshly published topic' })).toBeVisible()
  await testInfo.attach('published-topic-on-latest-list', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('uses the compact topic information hierarchy only on mobile', async ({ page }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })

  await page.goto('/?responsive=topics&lang=en')
  await expect(page).toHaveTitle('GooseForum quality smoke test')
  await expect(page.locator('vite-error-overlay')).toHaveCount(0)

  const rows = page.locator('[data-slot="topic-row"]')
  const row = rows.first()
  const compactRow = rows.nth(1)
  const mobileAvatar = row.locator('[data-slot="topic-row-mobile-avatar"]')
  const title = row.locator('[data-slot="topic-row-title"]')
  const pin = title.locator('[data-slot="topic-row-pin"]')
  const replies = row.locator('[data-slot="topic-row-mobile-replies"]')
  const metadata = row.locator('[data-slot="topic-row-mobile-meta"]')
  const activity = row.locator('time')

  await expect(title).toBeVisible()
  await expect(pin).toBeVisible()
  await expect(title.locator("svg")).toHaveCount(1)
  await expect(page.getByAltText('Responsive list badge')).toHaveCount(0)
  const unsolvedTitle = rows.nth(2).locator('[data-slot="topic-row-title"]')
  await expect(unsolvedTitle).toHaveText('A later page topic 1')
  await expect(unsolvedTitle.locator('svg')).toHaveCount(0)
  const questionTitle = compactRow.locator('[data-slot="topic-row-title"]')
  const [questionIconBox, questionTextBox, titleFontSize] = await Promise.all([
    questionTitle.getByRole('img').boundingBox(),
    questionTitle.locator('span').boundingBox(),
    questionTitle.evaluate(element => parseFloat(getComputedStyle(element).fontSize)),
  ])
  if (!questionIconBox || !questionTextBox) throw new Error('Missing question title element')
  expect(questionIconBox.width / titleFontSize).toBeCloseTo(1.125)
  const questionIconCenter = questionIconBox.y + questionIconBox.height / 2
  const questionTextCenter = questionTextBox.y + questionTextBox.height / 2
  if ((page.viewportSize()?.width || 0) >= 1024) {
    await expect(mobileAvatar).toBeHidden()
    await expect(page.getByRole('columnheader', { name: 'Replies' })).toBeVisible()
    const categoryBox = await compactRow.locator('[data-slot="topic-category-link"]:visible').boundingBox()
    if (!categoryBox) throw new Error('Missing question category')
    const centers = [questionIconCenter, questionTextCenter, categoryBox.y + categoryBox.height / 2]
    expect(Math.max(...centers) - Math.min(...centers)).toBeLessThanOrEqual(1)
    expect(errors).toEqual([])
    return
  }

  expect(Math.abs(questionIconCenter - questionTextCenter)).toBeLessThanOrEqual(2)
  await expect(mobileAvatar).toBeVisible()
  await expect(replies).toHaveText('128')
  await expect(metadata).toContainText('Coding')
  await expect(metadata).not.toContainText('responsive-author')
  await expect(activity).toBeVisible()

  const [rowBox, avatarBox, titleBox, repliesBox, metadataBox, activityBox] = await Promise.all([
    row.boundingBox(),
    mobileAvatar.boundingBox(),
    title.boundingBox(),
    replies.boundingBox(),
    metadata.boundingBox(),
    activity.boundingBox(),
  ])
  if (!rowBox || !avatarBox || !titleBox || !repliesBox || !metadataBox || !activityBox) {
    throw new Error('The responsive topic row did not produce measurable layout boxes')
  }

  expect(avatarBox.x).toBeLessThan(titleBox.x)
  expect(titleBox.height).toBeGreaterThan(30)
  const titleLineRects = await title.evaluate((element) => {
    const titleNode = element.querySelector("span")
    if (!titleNode) return []
    const range = document.createRange()
    range.selectNodeContents(titleNode)
    return Array.from(range.getClientRects()).map(rect => ({ x: rect.x, y: rect.y }))
  })
  expect(titleLineRects.length).toBeGreaterThanOrEqual(2)
  expect(titleLineRects[1].x).toBeLessThan(titleLineRects[0].x)
  expect(Math.abs(titleLineRects[1].x - titleBox.x)).toBeLessThan(2)
  expect(repliesBox.x).toBeGreaterThan(titleBox.x)
  expect(repliesBox.x + repliesBox.width).toBeLessThanOrEqual(rowBox.x + rowBox.width)
  expect(metadataBox.y).toBeGreaterThan(titleBox.y)
  expect(Math.abs(metadataBox.y - activityBox.y)).toBeLessThan(8)

  const compactRowBox = await compactRow.boundingBox()
  if (!compactRowBox) {
    throw new Error('The compact topic row did not produce a measurable layout box')
  }
  expect(compactRowBox.height).toBeLessThan(70)

  await testInfo.attach('mobile-topic-information-hierarchy', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })

  await mobileAvatar.getByRole('link').click()
  await expect(page.getByLabel('Responsive Author')).toBeVisible()
  await expect(page.getByText('Recently active', { exact: true })).toBeVisible()
  await page.keyboard.press('Escape')

  const deepTitle = rows.last().locator('[data-slot="topic-row-title"]')
  await deepTitle.scrollIntoViewIfNeeded()
  const previousScrollY = await page.evaluate(() => window.scrollY)
  expect(previousScrollY).toBeGreaterThan(0)

  await deepTitle.click()
  await page.waitForTimeout(100)
  expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Topic detail' })).toBeVisible()
  expect(await page.evaluate(() => window.scrollY)).toBe(0)
  await expect(row).toBeHidden()
  await testInfo.attach('topic-detail-after-transition', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
  expect(errors).toEqual([])
})

test('keeps participant frames behind the next avatar until hovered', async ({ page, isMobile }) => {
  test.skip(isMobile, 'Participant stacks are desktop only')
  const participants = [responsiveTopic.author, { id: 13, username: 'bob', avatarUrl: '' }]
  await page.route('**/__goose_page/*stack-test*', route => route.fulfill({ json: {
    ...homePage,
    props: { ...homePage.props, topics: [{ ...responsiveTopic, participants }] },
  } }))
  await page.route('**/api/avatar-frames/display', route => route.fulfill({
    json: { code: 0, result: [{ userId: 12, url: '/test-frame.svg' }] },
  }))
  await page.route('**/test-frame.svg', route => route.fulfill({
    contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><circle cx="20" cy="20" r="16" fill="none" stroke="red"/></svg>',
  }))
  await page.goto('/?stack-test=1&lang=en')
  const stack = page.locator('[data-slot="avatar-stack"]').first()
  const frame = stack.locator('img[src="/test-frame.svg"]')
  await expect(frame).toBeVisible()
  // Include the decorative frame in hit testing to inspect paint order in the overlap.
  await frame.evaluate(img => { img.style.pointerEvents = 'auto' })
  const topUser = () => stack.evaluate(el => {
    const { right, top, height } = el.querySelector('a')!.getBoundingClientRect()
    return document.elementFromPoint(right - 1, top + height / 2)?.closest('a')?.getAttribute('href')
  })
  await expect.poll(topUser).toBe('/u/13')
  await stack.locator('a').first().hover()
  await expect.poll(topUser).toBe('/u/12')
})

test('shows the last confirmed avatar frame during reload and removes it on revalidation', async ({ page }) => {
  await page.route('**/__goose_page/*frame-reload*', route => route.fulfill({ json: {
    ...homePage, props: { ...homePage.props, topics: [responsiveTopic] },
  } }))
  const url = '/static/frames/goose.svg'
  let reloading = false
  let release!: () => void
  const blocked = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/avatar-frames/display', async route => {
    const result = reloading ? [] : [{ userId: responsiveTopic.author.id, url }]
    if (reloading) await blocked
    await route.fulfill({ json: { code: 0, result } })
  })
  await page.goto('/?frame-reload=1&lang=en')
  const frame = page.locator('img[src*="/frames/goose.svg"]:visible').first()
  await expect(frame).toBeVisible()
  reloading = true
  const requested = page.waitForRequest('**/api/avatar-frames/display')
  await page.reload()
  await requested
  try {
    await expect(frame).toBeVisible()
  } finally {
    release()
  }
  await expect(frame).toHaveCount(0)
})

test('shows topic category icons and link feedback after waterfall loading', async ({ page, isMobile }) => {
  const nextUrl = '/?topic-category-icons=1&page=2'
  const longName = 'A category name that needs to truncate on mobile'
  const catalogRequests: string[] = []
  page.on('request', request => {
    if (new URL(request.url()).pathname.endsWith('/lucide.json')) catalogRequests.push(request.url())
  })
  await page.route(url => url.pathname === '/__goose_page/' && url.searchParams.has('topic-category-icons'), route => {
    const isNextPage = new URL(route.request().url()).searchParams.get('page') === '2'
    return route.fulfill({ json: {
      ...homePage,
      url: isNextPage ? nextUrl : '/?topic-category-icons=1',
      layout: { ...homePage.layout, icons: {} },
      props: {
        ...homePage.props,
        topics: isNextPage ? [{
          ...publishedTopic, id: 500, title: 'Second page topic',
          categories: [{ id: 10, name: longName, url: '/c/guides/10', color: '#8241d6', icon: 'lucide:book-open' }],
        }] : [{
          ...responsiveTopic,
          categories: [
            { ...responsiveTopic.categories[0], icon: 'lucide:code' },
            responsiveTopic.categories[1],
          ],
        }, ...responsiveTopics.slice(1)],
        pagination: isNextPage ? homePage.props.pagination : { page: 1, nextPage: 2, hasNext: true, nextUrl },
      },
    } })
  })

  await page.goto('/?topic-category-icons=1&lang=en')
  const rows = page.locator('[data-slot="topic-row"]')
  const firstRow = rows.first()
  const code = firstRow.getByRole('link', { name: 'Coding', exact: true })
  await expect(code.locator('.lucide-code')).toBeVisible()
  await expect(code).toHaveAttribute('href', '/c/Coding/4')
  const fallback = firstRow.getByRole('link', { name: 'Frontend', exact: true })
  const dot = fallback.locator('span[style]')
  await expect(dot).toHaveCSS('background-color', 'rgb(14, 165, 233)')
  expect(await dot.evaluate(element => element.getBoundingClientRect().left - element.parentElement!.getBoundingClientRect().left))
    .toBeCloseTo(1)
  const labelOffset = (label: Element) => label.getBoundingClientRect().left - label.parentElement!.getBoundingClientRect().left
  expect(await fallback.getByText('Frontend').evaluate(labelOffset))
    .toBeCloseTo(await code.getByText('Coding').evaluate(labelOffset))

  if (!isMobile) {
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      await expect(page.locator('html')).toHaveAttribute('data-theme', `gf-${colorScheme}`)
      await firstRow.locator('[data-slot="topic-row-title"]').hover()
      const rest = await code.evaluate(element => {
        const { backgroundColor, borderColor } = getComputedStyle(element)
        return { backgroundColor, borderColor }
      })
      await code.hover()
      await expect(code).not.toHaveCSS('background-color', rest.backgroundColor)
      await expect(code).not.toHaveCSS('border-color', rest.borderColor)
      await firstRow.locator('[data-slot="topic-row-title"]').focus()
      await page.keyboard.press('Tab')
      await expect(code).toBeFocused()
      await expect(code).toHaveCSS('outline-width', '2px')
      await expect(code).toHaveCSS('outline-style', 'solid')
      await page.keyboard.press('Tab')
    }
  }

  await rows.last().scrollIntoViewIfNeeded()
  const appendedTag = page.getByRole('link', { name: longName, exact: true })
  await expect(appendedTag.locator('.lucide-book-open')).toBeVisible()
  await expect(code.locator('.lucide-code')).toBeVisible()
  expect(catalogRequests).toHaveLength(1)
  if (isMobile) {
    await expect(appendedTag).toHaveAttribute('data-compact', 'true')
    expect(await appendedTag.locator('.truncate').evaluate(label => label.scrollWidth > label.clientWidth)).toBe(true)
    await appendedTag.scrollIntoViewIfNeeded()
    const box = await appendedTag.boundingBox()
    if (!box) throw new Error('The category link did not produce a layout box')
    const rest = await appendedTag.evaluate(element => getComputedStyle(element).backgroundColor)
    const touch = await page.context().newCDPSession(page)
    try {
      await touch.send('Input.dispatchTouchEvent', {
        type: 'touchStart', touchPoints: [{ x: box.x + box.width / 2, y: box.y + box.height / 2 }],
      })
      await expect(appendedTag).not.toHaveCSS('background-color', rest)
    } finally {
      await touch.send('Input.dispatchTouchEvent', { type: 'touchCancel', touchPoints: [] })
      await touch.detach()
    }
    await expect(appendedTag).toHaveCSS('background-color', rest)
  }
})

test('keeps recent profile topic dates on one line and highlights the hovered category', async ({ page, isMobile }) => {
  await page.setViewportSize(isMobile ? { width: 320, height: 760 } : { width: 1024, height: 850 })
  await page.clock.install({ time: new Date('2026-11-29T08:00:00Z') })
  const olderDate = '2026-11-14T08:00:00Z'
  await page.route('**/__goose_page/u/7?*', route => route.fulfill({ json: {
    ...homePage,
    component: 'user.profile',
    url: '/u/7',
    props: {
      user: {
        userId: 7, username: 'alice', nickname: 'Alice', avatarUrl: '', bio: '', createdAt: olderDate,
        isOnline: true, lastActiveTime: '2026-11-29T08:00:00Z',
        topicCount: 2, replyCount: 0, likeReceivedCount: 0, likeGivenCount: 0, followerCount: 0,
        followingCount: 0, collectionCount: 0, prestige: 0,
      },
      section: 'summary',
      tabs: [{ key: 'summary', url: '/u/7', active: true }],
      topics: [
        {
          ...publishedTopic, title: 'Earlier discussion', lastUpdateTime: olderDate,
          categories: [{ id: 10, name: 'HelpMe', url: '/c/help-me/10', color: '#39cc32' }],
        },
        {
          ...publishedTopic, id: 100, title: 'Recent discussion', url: '/p/post/100', lastUpdateTime: '2026-11-29T07:55:00Z',
          categories: [{ id: 11, name: 'GooseForum', url: '/c/gooseforum/11', color: '#39cc32', icon: 'lucide:heart' }],
        },
      ],
      badges: [],
      activities: [],
    },
  } }))
  await page.goto('/u/7?lang=zh')

  await expect(page.getByText('最近活跃', { exact: true })).toBeVisible()
  const row = page.getByRole('link', { name: /Earlier discussion/ })
  const date = row.locator('time')
  await expect(date).toBeVisible()
  await expect(date).toHaveText('2026-11-14')
  await expect(date).toHaveAttribute('datetime', olderDate)
  await expect(date).toHaveCSS('white-space', 'nowrap')
  const recentRow = page.getByRole('link', { name: /Recent discussion/ })
  await expect(recentRow.locator('time')).toHaveText('5 分钟前')
  await expect(recentRow.locator('.lucide-heart')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)

  if (!isMobile) {
    const tag = row.locator('[data-slot="badge"]').filter({ hasText: 'HelpMe' })
    const rowBackground = await row.evaluate(element => getComputedStyle(element).backgroundColor)
    const tagBorder = await tag.evaluate(element => getComputedStyle(element).borderColor)
    await row.getByText('Earlier discussion', { exact: true }).hover()
    await expect(tag).toHaveCSS('border-color', tagBorder)
    await tag.hover()
    await expect(tag).not.toHaveCSS('border-color', tagBorder)
    await expect(row).toHaveCSS('background-color', rowBackground)
  }
  await page.clock.fastForward(300_000)
  await expect(page.getByText('最近活跃', { exact: true })).toHaveCount(0)
  await expect(page.getByText(/上次活跃：5\s*分钟前/)).toBeVisible()
})

test('keeps localized desktop topic headers on one line', async ({ page }) => {
  test.skip((page.viewportSize()?.width || 0) < 1024, 'Desktop table header only')
  await page.goto('/?responsive=topics&lang=ja')

  const activity = page.getByRole('columnheader', { name: '活動' })
  await expect(activity).toBeVisible()
  const box = await activity.boundingBox()
  expect(box).not.toBeNull()
  expect(box!.height).toBeLessThanOrEqual(20)
  expect(box!.width).toBe(96)
  expect(await activity.evaluate(element => getComputedStyle(element).whiteSpace)).toBe('nowrap')

  const rowActivity = page.locator('[data-slot="topic-row"]').first().getByRole('cell').last()
  const rowBox = await rowActivity.boundingBox()
  expect(rowBox).not.toBeNull()
  expect(rowBox!.x).toBe(box!.x)
  expect(rowBox!.width).toBe(box!.width)
})

test('translates backend validation codes on the publish page', async ({ page }, testInfo) => {
  await page.goto('/publish?lang=en')
  await page.getByPlaceholder('Enter topic title').fill('x')
  await page.getByRole('button', { name: 'Coding' }).click()
  await page.getByRole('textbox', { name: 'Write and format the body directly' }).fill('Published body')
  await page.getByRole('button', { name: 'Publish topic' }).click()

  await expect(page.getByText('The title must be at least 3 characters.')).toBeVisible()
  await expect(page.getByText('topic.title.tooShort')).toHaveCount(0)
  await testInfo.attach('translated-publish-validation', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('serves workspace client source during development', async ({ page }) => {
  const clientRequests: string[] = []
  page.on('request', request => {
    if (request.url().includes('/packages/client/')) clientRequests.push(request.url())
  })
  await page.goto('/?lang=en')
  await expect(page.getByText('No topics yet')).toBeVisible()
  expect(clientRequests.some(url => url.includes('/packages/client/src/'))).toBe(true)
  expect(clientRequests.filter(url => url.includes('/packages/client/dist/'))).toEqual([])
})

test('uses matching hover menus for theme and language', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'chromium', 'Desktop hover interaction')
  await page.goto('/?lang=en')
  const theme = page.getByRole('button', { name: 'Choose theme' })
  await expect(theme.locator('svg')).toHaveAttribute('data-icon', 'system-theme')
  await theme.hover()
  const system = page.getByRole('menuitemradio', { name: 'System', exact: true })
  await expect(system).toBeVisible()
  await expect(system).toHaveAttribute('aria-checked', 'true')
  await system.hover()
  await expect(system).toBeVisible()
  await page.getByRole('menuitemradio', { name: 'Light', exact: true }).click()
  await expect(theme.locator('svg')).toHaveClass(/lucide-sun/)
  await theme.hover()
  await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).click()
  await expect(theme.locator('svg')).toHaveClass(/lucide-moon/)
  await theme.hover()
  await page.getByRole('button', { name: 'Switch language' }).hover()
  await expect(system).not.toBeVisible()
  await expect(page.getByRole('menuitemradio', { name: 'English' })).toBeVisible()
  await theme.hover()
  await expect(page.getByRole('menuitemradio', { name: 'English' })).not.toBeVisible()
  await expect(system).toBeVisible()
  await page.getByText('No topics yet').hover()
  await expect(system).not.toBeVisible()
})

test('checks the browser language by default and remembers a manual selection', async ({ page }) => {
  await page.route('**/__goose_page/**', route => {
    const search = new URL(route.request().url()).search
    return route.fulfill({ json: { ...homePage, url: '/' + search } })
  })
  await page.goto('/?keep=1')
  await page.getByRole('button', { name: 'Switch language' }).click()
  await expect(page.getByRole('menuitemradio')).toHaveText(languageMenuLabels)
  await expect(page.getByRole('menuitemradio', { name: 'English' })).toHaveAttribute('aria-checked', 'true')
  await expect.poll(() => page.evaluate(() => document.cookie)).not.toMatch(/(?:^|; )lang=/)
  await page.getByRole('menuitemradio', { name: 'Italiano' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'it')
  await expect.poll(() => page.evaluate(() => document.cookie)).toContain('lang=it')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('lang', 'it')
  await page.getByRole('button', { name: 'Cambia lingua' }).click()
  await expect(page.getByRole('menuitemradio', { name: 'Italiano' })).toHaveAttribute('aria-checked', 'true')
  await expect(page).toHaveURL(/keep=1/)
})

for (const [locale, preferred, newTopic] of [
  ['ko', 'ko-KR', '새 글 쓰기'],
  ['fr', 'fr-CA', 'Nouveau sujet'],
] as const) {
  test(`loads the forum in the browser’s ${locale} language`, async ({ page }) => {
    await page.addInitScript(({ preferred }) => {
      Object.defineProperty(navigator, 'languages', { get: () => [preferred] })
    }, { preferred })
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('lang', locale)
    const text = locale === 'ko' ? '아직 게시글이 없습니다' : 'Aucun sujet pour le moment'
    await expect(page.getByText(text, { exact: true })).toBeVisible()
    await expect(page.getByText(newTopic, { exact: true }).first()).toBeVisible()
  })
}

test('returns to the current URL after switching language and signing out', async ({ page }) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...homePage, url: '/' + new URL(route.request().url()).search,
    layout: { ...homePage.layout, viewer: adminPage.layout.viewer },
  } }))
  await page.route('**/api/logout', route => route.fulfill({ json: { code: 0, result: true } }))
  await page.goto('/?lang=ja&keep=1#top')
  await page.getByRole('button', { name: '言語を切り替え' }).click()
  await page.getByRole('menuitemradio', { name: 'Italiano' }).click()
  await page.getByRole('button', { name: 'admin', exact: true }).click()
  await Promise.all([
    page.waitForEvent('framenavigated', frame => frame === page.mainFrame()),
    page.getByRole('menuitem', { name: 'Esci' }).click(),
  ])
  await expect(page).toHaveURL(/\/\?keep=1#top$/)
  await expect(page.locator('html')).toHaveAttribute('lang', 'it')
})

test('loads the destination topic dictionary in the URL language during SPA navigation', async ({ page }) => {
  await page.addInitScript(() => performance.setResourceTimingBufferSize(4000))
  await page.goto('/')
  await expect(page.getByText('No topics yet')).toBeVisible()
  await page.route('**/__goose_page/p/test/60*', route => route.fulfill({
    json: { ...topicPage, url: '/p/test/60?lang=ja' },
  }))
  await page.evaluate(() => {
    history.pushState(history.state, '', '/p/test/60?lang=ja')
    window.dispatchEvent(new PopStateEvent('popstate', { state: history.state }))
  })
  await expect(page.locator('html')).toHaveAttribute('lang', 'ja')
  await expect(page.getByText('Original body', { exact: true }).first()).toBeVisible()
  const prepared = await page.evaluate(async () => {
    const loader = performance.getEntriesByType('resource').find(entry => entry.name.includes('/runtime/src/i18n/loader.ts'))
    if (!loader) throw new Error('Vite translation loader was not loaded')
    const { cachedGooseResources } = await import(/* @vite-ignore */ loader.name)
    const resources = cachedGooseResources()
    return {
      japanese: Boolean(resources.ja?.['site.topic']),
      englishFallback: Boolean(resources.en?.['site.topic']),
      unrelatedLocales: Boolean(resources.it?.['site.topic'] || resources.ru?.['site.topic']),
    }
  })
  expect(prepared).toEqual({ japanese: true, englishFallback: false, unrelatedLocales: false })
})

test('requests role and permission labels in the page language', async ({ page }) => {
  const requests: string[] = []
  for (const endpoint of ['role-list', 'get-permission-list']) {
    await page.route('**/api/admin/' + endpoint + '*', route => {
      requests.push(endpoint + new URL(route.request().url()).search)
      return route.fulfill({ json: { code: 0, result: endpoint === 'role-list' ? { list: [] } : [] } })
    })
  }
  await page.goto('/admin/roles?lang=ja')
  await expect.poll(() => requests).toEqual(expect.arrayContaining(['role-list?lang=ja', 'get-permission-list?lang=ja']))
})

test('replaces and restores the site icon through its preview', async ({ page }) => {
  await page.route('**/api/admin/site-settings', route => route.fulfill({ json: { code: 0, result: {
    siteLogo: '/old-logo.png', disableDefaultAvatar: true, builtinAvatarFiles: [],
  } } }))
  await page.route('**/api/admin/save-site-settings', route => route.fulfill({ json: { code: 0 } }))
  const sizes: number[] = []
  await page.route("**/api/admin/img-upload/init", route => route.fulfill({ json: { code: 0, result: { mode: "proxy" } } }))
  await page.route('**/api/admin/img-upload', route => {
    const body = route.request().postDataBuffer()!
    const header = body.indexOf(Buffer.from('89504e470d0a1a0a', 'hex'))
    expect(header).toBeGreaterThan(-1)
    const size = body.readUInt32BE(header + 16)
    expect(body.readUInt32BE(header + 20)).toBe(size)
    sizes.push(size)
    return route.fulfill({ json: { code: 0, result: { url: '/icons/' + size + '.png' } } })
  })
  await page.goto('/admin/settings/site-info?lang=en')
  const icon = page.getByRole('button', { name: /Site icon/ })
  const chooser = page.waitForEvent('filechooser')
  await icon.click()
  await (await chooser).setFiles(fileURLToPath(new URL('../static/pic/icons/icon-512.png', import.meta.url)))
  await page.getByRole('dialog').getByRole('button', { name: /upload/i }).click()
  await expect(icon.locator('img')).toHaveAttribute('src', '/icons/512.png')
  expect(sizes).toEqual([32, 180, 192, 512])
  const save = page.getByRole('button', { name: 'Save', exact: true })
  let request = page.waitForRequest('**/api/admin/save-site-settings')
  await save.click()
  expect((await request).postDataJSON().settings.siteIcon.touch).toBe('/icons/180.png')
  await page.getByRole('button', { name: 'Restore default' }).click()
  await expect(icon.locator('img')).toHaveAttribute('src', '/static/pic/icon.webp')
  request = page.waitForRequest('**/api/admin/save-site-settings')
  await save.click()
  const settings = (await request).postDataJSON().settings
  expect(settings.siteIcon).toBeUndefined()
  expect(settings.siteLogo).toBe('/static/pic/icon.webp')
})

test('selects and saves the default site language', async ({ page }) => {
  await page.route('**/api/admin/site-settings', route => route.fulfill({ json: { code: 0, result: {
    defaultLocale: 'en', disableDefaultAvatar: true, builtinAvatarFiles: [],
  } } }))
  await page.route('**/api/admin/save-site-settings', route => route.fulfill({ json: { code: 0 } }))
  await page.goto('/admin/settings/site-info?lang=en')
  const selector = page.getByRole('combobox', { name: 'Default site language' })
  await expect(selector).toHaveText('English')
  await selector.click()
  await expect(page.getByRole('listbox').getByRole('option')).toHaveText(languageMenuLabels)
  await page.getByRole('option', { name: '日本語' }).click()
  await expect(selector).toHaveText('日本語')
  const saved = page.waitForRequest('**/api/admin/save-site-settings')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  expect((await saved).postDataJSON().settings.defaultLocale).toBe('ja')
})

test('detects Russian on login and offers it as the site default', async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, 'languages', { get: () => ['ru-RU'] }))
  await page.route('**/__goose_page/login**', route => route.fulfill({ json: {
    ...homePage, component: 'auth.login', props: { initialMode: 'login', redirectUrl: '/', oauthProviders: [] }, url: '/login',
  } }))
  await page.goto('/login')
  await expect(page.getByRole('heading', { name: 'Вход в аккаунт' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')
  await page.getByRole('button', { name: 'Сменить язык' }).click()
  await expect(page.getByRole('button', { name: 'Русский' })).toHaveAttribute('aria-pressed', 'true')
  await page.route('**/api/admin/site-settings', route => route.fulfill({ json: { code: 0, result: {
    defaultLocale: 'en', disableDefaultAvatar: true, builtinAvatarFiles: [],
  } } }))
  await page.route('**/api/admin/save-site-settings', route => route.fulfill({ json: { code: 0 } }))
  await page.goto('/admin/settings/site-info')
  await page.getByRole('combobox', { name: 'Язык сайта по умолчанию' }).click()
  await page.getByRole('option', { name: 'Русский' }).click()
  const saved = page.waitForRequest('**/api/admin/save-site-settings')
  await page.getByRole('button', { name: 'Сохранить', exact: true }).click()
  expect((await saved).postDataJSON().settings.defaultLocale).toBe('ru')
})

test('uses the site default in the admin when browser languages are unsupported', async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, 'languages', { get: () => ['nl-NL'] }))
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...adminPage, layout: { ...adminPage.layout, site: { ...adminPage.layout.site, defaultLocale: 'it' } },
  } }))
  await page.goto('/admin')
  await expect(page.locator('html')).toHaveAttribute('lang', 'it')
  await page.getByRole('button', { name: 'Cambia lingua' }).click()
  await expect(page.getByRole('menuitemradio', { name: 'Italiano' })).toHaveAttribute('aria-checked', 'true')
  await page.getByRole('menuitemradio', { name: '日本語' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'ja')
})

test('shares theme preferences between login and registration', async ({ page }) => {
  await page.route('**/__goose_page/login**', route => route.fulfill({ json: {
    ...homePage, component: 'auth.login', url: '/login', props: {
      initialMode: 'login', oauthProviders: [], registrationCaptcha: 'none',
    },
  } }))
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/login?lang=en')
  const trigger = page.getByRole('button', { name: 'Choose theme' })
  await trigger.click()
  await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).click()
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await page.getByRole('tab', { name: 'Sign up' }).click()
  await expect(page.locator('#register-username')).toBeVisible()
  await trigger.click()
  await expect(page.getByRole('menuitemradio', { name: 'Dark' })).toHaveAttribute('aria-checked', 'true')
  await page.getByRole('menuitemradio', { name: 'System' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-light')
})

test('follows the system theme and remembers explicit preferences across reloads', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/?lang=en')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-light')
  await page.getByRole('button', { name: 'Choose theme' }).press('ArrowDown')
  await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).click()
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await page.getByRole('button', { name: 'Choose theme' }).press('ArrowDown')
  await page.getByRole('menuitemradio', { name: 'System', exact: true }).click()
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-light')
  expect(await page.evaluate(() => localStorage.getItem('goose-site-theme'))).toBe('system')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
})

test('forum Markdown groups headings with their links and separates sections', async ({ page }, testInfo) => {
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = [
    '<h1>关于 Agent Harness，推荐几篇值得阅读的文章</h1>',
    '<p>最近看了一些关于 Harness Engineering 的文章，挑选了几篇个人认为比较有参考价值的，分享一下。</p>',
    '<h3>1. OpenAI — Unrolling the Codex Agent Loop</h3>',
    '<p><a href="https://openai.com/">阅读原文</a></p>',
    '<p>从一次用户输入开始，详细介绍 Codex 的执行循环、工具调用、上下文管理以及退出机制。建议第一篇阅读。</p>',
    '<h3>2. Pi — What I learned building an opinionated and minimal coding agent</h3>',
    '<p><a href="https://example.com/">阅读原文</a></p>',
    '<p>Pi 作者分享构建极简 Coding Agent 的经验与设计取舍。尤其推荐给准备自己实现 Harness 的开发者。</p>',
  ].join('')
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  const post = page.locator('.gf-prose-post').filter({ hasText: 'Unrolling' }).first()
  await expect(post).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  const layout = await post.evaluate(root => {
    const blocks = Array.from(root.querySelectorAll(':scope > :is(h1, h3, p)'))
    return {
      typography: blocks.slice(0, 3).map(block => {
        const { fontSize, lineHeight, fontWeight } = getComputedStyle(block)
        return [fontSize, lineHeight, fontWeight]
      }),
      gaps: blocks.slice(1).map((block, i) => block.getBoundingClientRect().top - blocks[i].getBoundingClientRect().bottom),
      overflow: root.scrollWidth > root.clientWidth,
    }
  })
  await post.screenshot({ path: `/tmp/gooseforum-markdown-${testInfo.project.name}.png`, scale: 'css' })
  expect(layout.typography).toEqual([['24px', '32px', '600'], ['16px', '26px', '400'], ['18px', '28px', '600']])
  expect(layout.gaps).toEqual([8, 16, 4, 16, 16, 4, 16])
  expect(layout.overflow).toBe(false)
})

test('Markdown tables preserve readable columns and scroll inside the post', async ({ page }, testInfo) => {
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = `<table><thead><tr><th>序号</th><th>项目名称</th><th>适用人群</th><th>功能说明</th><th align="right">备注</th></tr></thead><tbody><tr><td>10</td><td>付费抓取预算与重试成本守门器</td><td>爬虫、数据团队 · B2B</td><td>请求前预留预算，追踪重试费用，定位异常支出</td><td align="right">研究池；费用规模和买方未证实，内部脚本可能足够</td></tr><tr><td>11</td><td>代理服务</td><td>商户与开发团队</td><td>检查 AI 代理商的服务可用性</td><td>https://example.com/${'long-path'.repeat(10)}</td></tr></tbody></table><table><thead><tr><th>名称</th><th>数量</th></tr></thead><tbody><tr><td>测试</td><td>10</td></tr></tbody></table>`
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  const shell = page.locator('.gf-table-shell').first()
  const viewport = shell.locator('.gf-table-scroll')
  await expect(shell).toHaveAttribute('data-scroll-right', 'true')
  await expect(viewport).toHaveAttribute('tabindex', '0')
  const metrics = await viewport.evaluate(element => {
    const cells = element.querySelectorAll('tbody tr:first-child td')
    return { textWidth: cells[1].getBoundingClientRect().width, numberWrap: getComputedStyle(cells[0]).whiteSpace, align: getComputedStyle(cells[4]).textAlign, pageOverflows: document.documentElement.scrollWidth > innerWidth }
  })
  expect(metrics.textWidth).toBeGreaterThanOrEqual(190)
  expect(metrics.numberWrap).toBe('nowrap')
  expect(metrics.align).toBe('right')
  expect(metrics.pageOverflows).toBe(false)
  await viewport.focus()
  await page.keyboard.press('ArrowRight')
  await expect(shell).toHaveAttribute('data-scroll-left', 'true')
  // Let Chromium finish its native keyboard scroll animation before setting an absolute position.
  await page.waitForTimeout(300)
  await viewport.evaluate(element => { element.scrollLeft = element.scrollWidth })
  await expect(shell).toHaveAttribute('data-scroll-right', 'false')
  const small = page.locator('.gf-table-shell').nth(1)
  await expect(small).toHaveAttribute('data-scroll-right', 'false')
  await expect(small.locator('.gf-table-scroll')).toHaveAttribute('tabindex', '-1')
  await viewport.evaluate(element => { element.scrollLeft = 0 })
  await expect(shell).toHaveAttribute('data-scroll-left', 'false')
  await viewport.blur()
  await shell.screenshot({ path: `/tmp/gooseforum-table-${testInfo.project.name}.png` })
})

function mermaidCardStyle(element: Element) {
  const style = getComputedStyle(element)
  const svg = element.querySelector('svg')!.getBoundingClientRect()
  const card = element.getBoundingClientRect()
  return {
    border: style.borderTop,
    borderRadius: style.borderTopLeftRadius,
    background: style.backgroundColor,
    padding: style.padding,
    centered: Math.abs(card.x + card.width / 2 - svg.x - svg.width / 2) < 1,
  }
}

test('lays out rules and tables the same in the visual editor and preview', async ({ page }) => {
  await page.goto('/publish?lang=en')
  const markdown = page.getByRole('radio', { name: 'Markdown', exact: true })
  const editor = page.getByRole('radio', { name: 'Editor', exact: true })
  const previewMode = page.getByRole('radio', { name: 'Preview', exact: true })
  const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  const visual = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const preview = page.locator('[data-slot="markdown-composer-preview"] [data-content-variant="post"]')
  await markdown.click()
  await body.fill([
    '---', '',
    '| ID | Description | Notes | Count |',
    '| ---: | --- | --- | :---: |',
    '| 10 | A long description to keep the column readable | A note about how to use the editor | 20 |',
    '', '---', '', '## After the rule',
  ].join('\n'))
  await previewMode.click()
  await expect(preview.locator('.gf-table-scroll td').first()).toHaveClass('gf-table-compact')
  await page.evaluate(() => document.fonts.ready)

  function layout(root: Element) {
    const bounds = root.getBoundingClientRect()
    const padding = getComputedStyle(root)
    const left = bounds.x + parseFloat(padding.paddingLeft)
    const top = bounds.y + parseFloat(padding.paddingTop)
    return ['hr', '.gf-table-shell', 'th', 'td', 'h2'].flatMap(selector =>
      Array.from(root.querySelectorAll(selector), element => {
        const { x, y, width, height } = element.getBoundingClientRect()
        const style = getComputedStyle(element)
        return {
          frame: [x - left, y - top, width, height].map(Math.round),
          fontSize: style.fontSize,
          color: style.color,
          background: style.backgroundColor,
          border: style.borderTop,
          padding: style.padding,
          align: style.textAlign,
        }
      }),
    )
  }
  const previewLayout = await preview.evaluate(layout)
  await editor.click()
  const cells = visual.locator('.gf-table-scroll td')
  await expect(cells.first()).toHaveClass('gf-table-compact')
  expect(await visual.evaluate(layout)).toEqual(previewLayout)

  const viewport = visual.locator('.gf-table-scroll')
  if (page.viewportSize()!.width < 500) {
    await expect(viewport).toHaveAttribute('tabindex', '0')
    await viewport.evaluate(element => { element.scrollLeft = element.scrollWidth })
    await expect(visual.locator('.gf-table-shell')).toHaveAttribute('data-scroll-left', 'true')
    await viewport.evaluate(element => { element.scrollLeft = 0 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)
  }

  await cells.first().click()
  await cells.first().evaluate(element => window.getSelection()?.collapse(element, element.childNodes.length))
  await page.keyboard.insertText(' longer value')
  await expect(cells.first()).toHaveText('10 longer value')
  await expect(cells.first()).not.toHaveClass('gf-table-compact')
  await previewMode.click()
  await expect(preview.locator('.gf-table-scroll td').first()).toHaveText('10 longer value')
  await expect(preview.locator('.gf-table-scroll td').first()).toHaveCSS('text-align', 'right')
  await expect(preview.locator('.gf-table-scroll td').last()).toHaveCSS('text-align', 'center')
  await expect(preview.locator('.gf-table-scroll td').first()).not.toHaveClass('gf-table-compact')

  await markdown.click()
  await body.fill('---')
  await editor.click()
  await expect(visual).toBeFocused()
  await page.keyboard.insertText('Before')
  await expect(visual.locator('p').first()).toHaveText('Before')
  await visual.locator('p').last().evaluate(element => window.getSelection()?.collapse(element, 0))
  await page.keyboard.insertText('After')
  await markdown.click()
  await expect(body).toHaveValue('Before\n\n---\n\nAfter')
})

test('loads KaTeX on a topic when a formula needs typesetting', async ({ page }) => {
  const requests: string[] = []
  page.on('request', request => {
    const path = new URL(request.url()).pathname
    if (/\/katex(?:-[^/]+)?\.m?js$|\/katex\/dist\//.test(path)) requests.push(path)
  })
  const payload = structuredClone(topicPage)
  const post = payload.props.postStream.posts[0]
  post.renderedContent = '<p>Cost $20 and literal <code>$x^2$</code>.</p>'
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  await expect(page.locator('[data-slot="post-body"] code')).toHaveText('$x^2$')
  await page.waitForLoadState('networkidle')
  expect(requests).toEqual([])

  post.renderedContent += '<p><span data-math="inline" data-math-source="x^2">$x^2$</span></p>'
  await page.reload()
  await expect(page.locator('[data-slot="post-body"] math msup')).toBeVisible()
  expect(requests.length).toBeGreaterThan(0)
})

test('Onebox displays a responsive outbound link without fetching the remote site', async ({ page }, info) => {
  const payload = structuredClone(topicPage)
  const href = '/outbound?url=https%3A%2F%2Fgo.dev%2Fdoc%2Fgc-guide'
  const requests: string[] = []
  page.on('request', request => { if (new URL(request.url()).hostname === 'go.dev') requests.push(request.url()) })
  payload.props.postStream.posts[0].renderedContent = `<p>最近在排查 Go 服务的内存占用，这篇指南把调优的取舍讲得很清楚。</p>
    <p data-onebox="1"><a class="onebox" href="${href}" target="_blank" rel="nofollow ugc noopener noreferrer"><span class="onebox-content"><span class="onebox-host">go.dev</span><span class="onebox-title">A Guide to the Go Garbage Collector</span><span class="onebox-description">A guide to the Go garbage collector, its costs, and the trade-offs between CPU time and memory use in Go applications.</span></span></a></p>
    <p>重点看内存限制那一节。</p>`
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  const card = page.locator('[data-slot="post-body"] a.onebox').first()
  await expect(card).toBeVisible()
  await expect(card).toHaveAttribute('href', href)
  await expect(card).toHaveCSS('display', 'grid')
  if (info.project.name.startsWith('mobile')) await expect(card.locator('.onebox-description')).toBeHidden()
  else await expect(card.locator('.onebox-description')).toHaveCSS('-webkit-line-clamp', '2')
  expect(await card.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await card.screenshot({ path: `/tmp/goose-onebox-${info.project.name}.png` })
  expect(requests).toEqual([])
})

test('loads syntax highlighting only for supported fenced code', async ({ page }) => {
  const requests: string[] = []
  page.on('request', request => {
    const path = new URL(request.url()).pathname
    if (/highlight(?:\.js|__js|-code)/.test(path)) requests.push(path)
  })
  const payload = structuredClone(topicPage)
  const post = payload.props.postStream.posts[0]
  post.renderedContent = [
    '<p><code>inline()</code></p>',
    '<pre><code>const unlabelled = 1</code></pre>',
    '<pre><code class="language-unknown">example</code></pre>',
    `<pre><code class="language-python">${'a'.repeat(30_001)}</code></pre>`,
  ].join('')
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  const code = page.locator('[data-slot="post-body"] code')
  await expect(code.first()).toHaveText('inline()')
  await page.waitForLoadState('networkidle')
  expect(requests).toEqual([])

  post.renderedContent += '<pre><code class="language-js">const example = "&lt;img&gt;"</code></pre>'
  await page.reload()
  const highlightedBlock = page.locator('[data-slot="post-body"] code.language-js')
  const highlighted = highlightedBlock.locator('.hljs-keyword')
  await expect(highlighted).toHaveText('const')
  await expect(highlightedBlock).toHaveText('const example = "<img>"')
  await expect(code.locator('img')).toHaveCount(0)
  await expect(page.locator('[data-slot="post-body"] code.hljs')).toHaveCount(1)
  await expect(highlighted).not.toHaveCSS('color', await highlighted.evaluate(element => getComputedStyle(element.parentElement!).color))
  expect(requests.some(path => path.includes('highlight-code'))).toBe(true)
  expect(requests.some(path => path.includes('javascript'))).toBe(true)
  expect(requests.some(path => path.includes('python'))).toBe(false)
})

test('loads Mermaid on a topic only when a diagram is present', async ({ page }) => {
  const requests: string[] = []
  page.on('request', request => {
    const path = new URL(request.url()).pathname
    if (/\/mermaid(?:\.core)?(?:-[^/]+)?\.m?js$|\/mermaid\/dist\//.test(path)) requests.push(path)
  })
  const payload = structuredClone(topicPage)
  const post = payload.props.postStream.posts[0]
  post.renderedContent += '<pre><code class="language-javascript">const example = 1</code></pre>'
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  await expect(page.locator('[data-slot="post-body"] code')).toHaveText('const example = 1')
  await page.waitForLoadState('networkidle')
  expect(requests).toEqual([])

  post.renderedContent += '<pre><code class="language-mermaid">flowchart TD\n A --&gt; B</code></pre>'
  await page.reload()
  await expect(page.locator('[data-gf-enhanced="mermaid"] svg')).toBeVisible()
  expect(requests.length).toBeGreaterThan(0)
})

test('switches a topic Mermaid block between its diagram and original code', async ({ page }) => {
  const payload = structuredClone(topicPage)
  const source = 'flowchart LR\n  A[Draft] --> B[Review]\n'
  payload.props.postStream.posts[0].renderedContent = `<pre><code class="language-mermaid">${source.replaceAll('>', '&gt;')}</code></pre>`
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')

  const block = page.locator('[data-slot="post-body"] .mermaid-topic-block')
  const toolbar = block.locator('.mermaid-topic-toolbar')
  const diagram = block.locator('[data-gf-enhanced="mermaid"] svg')
  const original = block.locator('pre > code')
  const showDiagram = toolbar.getByRole('button', { name: 'Diagram' })
  const showCode = toolbar.getByRole('button', { name: 'Code' })
  await expect(diagram).toBeVisible()
  await expect(original).toBeHidden()
  await expect(block.getByRole('button')).toHaveCount(2)

  if (await page.evaluate(() => matchMedia('(hover: hover)').matches)) {
    await page.mouse.move(0, 0)
    await expect(toolbar).toHaveCSS('opacity', '0')
    await block.hover()
  }
  await expect(toolbar).toHaveCSS('opacity', '1')
  await expect(block).toHaveCSS('padding-top', '6px')
  await expect(showDiagram).toHaveCSS('height', '24px')
  await expect(showDiagram).toHaveAttribute('aria-pressed', 'true')
  await showCode.click()
  await expect(showCode).toHaveAttribute('aria-pressed', 'true')
  await expect(diagram).toBeHidden()
  await expect(original).toBeVisible()
  await expect(block.locator('pre')).toHaveCSS('border-top-width', '0px')
  await expect(block).toHaveCSS('border-top-width', '1px')
  expect(await original.textContent()).toBe(source)

  await showDiagram.click()
  await expect(diagram).toBeVisible()
  await expect(original).toBeHidden()
})

test('renders Mermaid diagrams and math while preserving invalid source', async ({ page }) => {
  const elkRequests: string[] = []
  page.on('request', request => { if (/\/elk-[^/]+\.(?:m?js)/.test(request.url())) elkRequests.push(request.url()) })
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = [
    '<pre><code class="language-mermaid">flowchart LR\n A["$$x^2$$"] --&gt; B["Done"]</code></pre>',
    '<pre><code class="language-mermaid">not a valid diagram</code></pre>',
    '<pre><code class="language-mermaid">sequenceDiagram\n Alice-&gt;&gt;Bob: Hello</code></pre>',
  ].join('')
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  const diagrams = page.locator('[data-gf-enhanced="mermaid"]')
  await expect(diagrams).toHaveCount(2, { timeout: 30_000 })
  await expect(diagrams.first().locator('svg')).toBeVisible()
  await expect(diagrams.first().locator('.katex')).toHaveCount(1)
  await expect(diagrams.last()).toContainText('Hello')
  await expect(page.locator('pre[data-gf-enhancement="mermaid-error"] > code')).toHaveText('not a valid diagram')
  expect(elkRequests).toEqual([])
})

test('Mermaid charts follow site tokens and preserve author styles', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = [
    'flowchart LR\n A[Start] --> B{Decision}\n style B fill:#ffaabb',
    'sequenceDiagram\n A->>B: Request',
    'stateDiagram-v2\n [*] --> Ready',
    'pie\n "Go" : 55\n "React" : 45',
    'xychart\n x-axis [Jan, Feb]\n y-axis 0 --> 10\n bar [4, 6]',
    'packet-beta\n 0-7: "Header"\n 8-15: "Payload"',
    'sankey-beta\nSource,Destination,10',
    '---\nconfig:\n  theme: base\n  themeVariables:\n    primaryColor: "#fca5a5"\n---\nflowchart LR\n A --> B',
  ].map(source => `<pre><code class="language-mermaid">${source.replaceAll('>', '&gt;')}</code></pre>`).join('')
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')

  const diagrams = page.locator('[data-gf-enhanced="mermaid"] svg')
  await expect(diagrams).toHaveCount(8, { timeout: 30_000 })
  const process = diagrams.nth(0).locator('.node > rect.label-container')
  const decision = diagrams.nth(0).locator('.node > polygon.label-container')
  const message = diagrams.nth(1).locator('.messageLine0')
  const state = diagrams.nth(2).locator('.node > rect.label-container')
  const series = diagrams.nth(3).locator('.pieCircle')
  const bar = diagrams.nth(4).locator('.bar-plot-0 rect').first()
  const packet = diagrams.nth(5).locator('rect.packetBlock').first()
  const sankey = diagrams.nth(6).locator('.nodes rect')
  const authored = diagrams.last().locator('.node > rect.label-container').first()
  const light = await message.evaluate(element => getComputedStyle(element).stroke)

  await page.evaluate(() => {
    const { style } = document.documentElement
    style.setProperty('--gf-color-primary', '#1456a2')
    style.setProperty('--gf-color-accent', '#ad6858')
    style.setProperty('--gf-color-line', 'rgb(0 0 0 / 20%)')
    style.setProperty('--gf-radius-box', '13px')
  })
  await expect(message).toHaveCSS('stroke', 'rgb(20, 86, 162)')
  await expect(series.first()).toHaveCSS('fill', 'rgb(236, 236, 255)')
  await expect(series.last()).toHaveCSS('fill', 'rgb(255, 255, 222)')
  await expect(bar).toHaveCSS('fill', 'rgb(20, 86, 162)')
  await expect(sankey.first()).toHaveCSS('fill', 'rgb(20, 86, 162)')
  await expect(sankey.last()).toHaveCSS('fill', 'rgb(173, 104, 88)')
  await expect(process).toHaveCSS('rx', '13px')
  await expect(process).toHaveCSS('stroke', 'rgba(0, 0, 0, 0.2)')
  await expect(diagrams.nth(1).locator('rect.actor-top').first()).toHaveCSS('rx', '13px')
  await expect(state).toHaveCSS('rx', '13px')
  await expect(packet).toHaveCSS('rx', '13px')
  await expect(decision).toHaveCSS('fill', 'rgb(255, 170, 187)')
  await expect(authored).toHaveCSS('fill', 'rgb(252, 165, 165)')

  await page.evaluate(() => document.documentElement.style.removeProperty('--gf-color-primary'))
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await expect(message).not.toHaveCSS('stroke', light)
  await expect(message).not.toHaveCSS('stroke', 'rgb(20, 86, 162)')
  await expect(series.first()).toHaveCSS('fill', 'rgb(11, 0, 0)')
  await expect(authored).toHaveCSS('fill', 'rgb(252, 165, 165)')
})

test('Mermaid timeline and Git branch labels contrast with their fills in both themes', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  const payload = structuredClone(topicPage)
  const timeline = 'timeline\n  1991 : HTML\n  1996 : CSS\n  2009 : Node.js\n  2013 : React\n  2015 : ES6\n  2020 : Deno'
  const gitGraph = 'gitGraph\n  commit\n  branch develop\n  commit\n  checkout main\n  merge develop'
  const mindmap = 'mindmap\n  Root\n    Branch'
  const authoredPie = '---\nconfig:\n  theme: base\n  themeVariables:\n    pie1: "#ff66aa"\n---\npie\n  "First" : 50\n  "Second" : 50'
  payload.props.postStream.posts[0].renderedContent = [timeline, gitGraph, mindmap, authoredPie]
    .map(source => `<pre><code class="language-mermaid">${source}</code></pre>`).join('')
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  const diagrams = page.locator('[data-gf-enhanced="mermaid"] svg')
  const timelineNodes = diagrams.nth(0).locator('.timeline-node')
  const branches = diagrams.nth(1).locator('g.branchLabel')
  const mindmapFill = diagrams.nth(2).locator('.mindmap-node.section-0 rect').first()
  const authoredFill = diagrams.nth(3).locator('.pieCircle').first()
  await expect(timelineNodes).toHaveCount(12)
  await expect(branches).toHaveCount(2)

  async function lowContrastLabels() {
    return page.evaluate(() => {
      function luminance(element: Element, brightness: number) {
        const channels = getComputedStyle(element).fill.match(/[\d.]+/g)!.slice(0, 3).map(channel => {
          const value = Math.min(Number(channel) * brightness, 255) / 255
          return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
        })
        return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2]
      }
      function contrast(label: Element, fill: Element) {
        const event = fill.closest('.eventWrapper')
        const brightness = event ? Number(getComputedStyle(event).filter.match(/brightness\(([\d.]+)\)/)?.[1] ?? 1) : 1
        const fg = luminance(label, brightness)
        const bg = luminance(fill, brightness)
        return {
          label: label.textContent,
          foreground: getComputedStyle(label).fill,
          background: getComputedStyle(fill).fill,
          brightness,
          ratio: (Math.max(fg, bg) + 0.05) / (Math.min(fg, bg) + 0.05),
        }
      }
      const nodes = document.querySelectorAll('[data-gf-enhanced="mermaid"] .timeline-node')
      const labels = document.querySelectorAll('[data-gf-enhanced="mermaid"] g.branchLabel')
      return [
        ...Array.from(nodes, node => contrast(node.querySelector('text')!, node.querySelector('.node-bkg')!)),
        ...Array.from(labels, label => contrast(label.querySelector('text')!, label.previousElementSibling!)),
      ].filter(label => label.ratio < 4.5)
    })
  }

  const timelineFill = timelineNodes.first().locator('.node-bkg')
  const branchFill = diagrams.nth(1).locator('.branchLabelBkg').first()
  await expect(timelineFill).toHaveCSS('fill', 'rgb(134, 134, 255)')
  await expect(branchFill).toHaveCSS('fill', 'rgb(0, 0, 236)')
  await expect(mindmapFill).toHaveCSS('fill', 'rgb(255, 255, 120)')
  await expect(authoredFill).toHaveCSS('fill', 'rgb(255, 102, 170)')
  await expect.poll(lowContrastLabels).toEqual([])
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await expect(timelineFill).toHaveCSS('fill', 'rgb(31, 32, 32)')
  await expect(branchFill).toHaveCSS('fill', 'rgb(121, 125, 125)')
  await expect(mindmapFill).toHaveCSS('fill', 'rgb(11, 0, 0)')
  await expect(authoredFill).toHaveCSS('fill', 'rgb(255, 102, 170)')
  await expect.poll(lowContrastLabels).toEqual([])
})

test('loads the Mermaid ELK layout only when requested by a diagram', async ({ page }) => {
  const elkRequests: string[] = []
  page.on('request', request => { if (/\/elk-[^/]+\.(?:m?js)/.test(request.url())) elkRequests.push(request.url()) })
  await page.goto('/?lang=en')
  await expect(page.getByText('No topics yet')).toBeVisible()
  expect(elkRequests).toEqual([])
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = '<pre><code class="language-mermaid">---\nconfig:\n  layout: elk\n---\nflowchart LR\n A[Start] --&gt; B[Finish]</code></pre>'
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  await expect(page.locator('[data-gf-enhanced="mermaid"] svg')).toBeVisible({ timeout: 30_000 })
  expect(elkRequests.length).toBeGreaterThan(0)
})

test('loads, responds to a primary control, and meets automated WCAG checks', async ({ page }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })

  await page.goto('/?lang=en')
  await expect(page).toHaveTitle('GooseForum quality smoke test')
  await expect(page.getByText('No topics yet')).toBeVisible()
  await expect(page.locator('meta[name="theme-color"]')).toHaveAttribute('content', '#fbfdff')
  expect(await page.evaluate(() =>
    getComputedStyle(document.documentElement)
      .getPropertyValue('--gf-color-base-100')
      .trim(),
  )).toBe('#fbfdff')

  const themeButton = page.getByRole('button', { name: 'Choose theme' })
  await themeButton.click()
  await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await expect(page.getByRole('button', { name: 'Choose theme' })).toBeVisible()
  await expect(page.getByRole('menu')).toHaveCount(0)

  const accessibility = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  expect(accessibility.violations).toEqual([])
  expect(errors).toEqual([])
  await testInfo.attach('verified-page', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('retries only the settings read after saving a summary', async ({ page }) => {
  let writes = 0
  let readsAfterSave = 0
  await page.route('**/api/admin/topic-summary/settings', route => {
    if (route.request().method() === 'POST') {
      writes++
      return route.fulfill({ json: { code: 0 } })
    }
    if (writes && ++readsAfterSave === 1) return route.fulfill({ status: 503, json: { code: 1 } })
    return route.fulfill({ json: { code: 0, result: { method: 'local', revision: 1 + writes } } })
  })
  await page.goto('/admin/settings/topic-summary?lang=en')
  const save = page.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  const reload = page.getByRole('button', { name: 'Reload settings' })
  await expect(reload).toBeVisible()
  await expect(save).toHaveCount(0)
  await reload.click()
  await expect(save).toBeEnabled()
  expect(writes).toBe(1)
  expect(readsAfterSave).toBe(2)
})

test('prepares fresh admin lists before switching and restores their query on return', async ({ page, isMobile }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  let requests = 0
  let failUsers = false
  let releaseUsers!: () => void
  const usersReady = new Promise<void>(resolve => { releaseUsers = resolve })
  await page.route('**/api/admin/user-list', async route => {
    requests++
    if (requests === 1) await usersReady
    if (failUsers) {
      await route.fulfill({ json: { code: 1, message: 'User list unavailable' } })
      return
    }
    const input = route.request().postDataJSON()
    await route.fulfill({ json: { code: 0, result: {
      list: Array.from({ length: 20 }, (_, index) => ({ userId: index + 7, username: index ? `user-${index}` : `alice-${requests}`, roleList: [], restrictionStatus: 'normal', createTime: '2026-10-01', lastActiveTime: '2026-10-11' })),
      total: 35, page: input.page, pageSize: input.pageSize,
    } } })
  })
  await page.route('**/api/admin/topics/list', route => route.fulfill({ json: { code: 0, result: { list: [], total: 0, page: 1, hasNext: false } } }))
  let categories = 0
  await page.route('**/api/admin/category-list', route => route.fulfill({
    json: ++categories === 1 ? { code: 1, message: 'Offline' } : { code: 0, result: [] },
  }))
  async function selectPage(path: string) {
    if (isMobile) await page.getByRole('button', { name: 'Open menu', exact: true }).click()
    const sidebar = isMobile ? page.getByRole('dialog') : page.locator('#goose-desktop-sidebar')
    await sidebar.locator(`a[href="${path}"]`).click()
  }
  await page.goto('/admin?lang=en')
  await expect(page.getByRole('heading', { level: 2, name: 'Dashboard' })).toBeVisible()
  await selectPage('/admin/users')
  await expect(page.getByRole('progressbar')).toBeVisible()
  await expect(page.getByRole('heading', { level: 2, name: 'Dashboard' })).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin')
  await page.screenshot({ path: testInfo.outputPath('admin-navigation-pending.png') })
  releaseUsers()
  await expect(page.getByRole('heading', { level: 2, name: 'Users' })).toBeVisible()
  await expect(page.getByRole('progressbar')).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'alice-1', exact: true })).toBeVisible()
  expect(requests).toBe(1)
  await page.getByPlaceholder('Search username…').fill('alice')
  await page.getByRole('button', { name: 'Search', exact: true }).click()
  await expect.poll(() => requests).toBe(2)
  await expect(page.getByRole('button', { name: 'Next', exact: true })).toBeEnabled()
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await expect.poll(() => new URL(page.url()).searchParams.get('page')).toBe('2')
  await expect.poll(() => requests).toBe(3)
  await page.evaluate(() => window.scrollTo(0, 300))
  const returnScroll = await page.evaluate(() => window.scrollY)
  await selectPage('/admin/posts')
  await expect.poll(() => new URL(page.url()).pathname).toBe('/admin/posts')
  const unavailable = page.getByRole('alert').filter({ hasText: 'Failed to load categories' })
  await unavailable.getByRole('button').click()
  await expect(unavailable).toHaveCount(0)
  await expect(page.getByRole('combobox', { name: /all categories/i })).toBeVisible()
  expect(categories).toBe(2)
  failUsers = true
  await page.goBack()
  await expect(page.getByRole('alert')).toContainText('User list unavailable')
  await expect.poll(() => new URL(page.url()).pathname).toBe('/admin/posts')
  expect(requests).toBe(4)
  failUsers = false
  await page.goBack()
  await expect(page.getByRole('heading', { level: 2, name: 'Users' })).toHaveCount(1)
  await expect(page.getByPlaceholder('Search username…')).toHaveValue('alice')
  expect(new URL(page.url()).searchParams.get('page')).toBe('2')
  await expect(page.getByRole('link', { name: 'alice-5', exact: true })).toHaveCount(1)
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(returnScroll)
  expect(requests).toBe(5)
  await page.screenshot({ path: testInfo.outputPath('admin-navigation-restored.png') })
  expect(errors).toEqual([])
})

test('loads the admin dashboard shell and deferred chart without accessibility regressions', async ({ page }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })
  await page.route('https://api.github.com/repos/leancodebox/GooseForum/releases', route =>
    route.fulfill({ json: [] }),
  )

  await page.goto('/admin?lang=en')
  await expect(page).toHaveTitle('Dashboard - GooseForum')
  await expect(page.getByRole('heading', { level: 2, name: 'Dashboard' })).toBeVisible()
  await expect(page.getByText('Traffic overview')).toBeVisible()

  const accessibility = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  expect(accessibility.violations).toEqual([])
  expect(errors).toEqual([])
  await testInfo.attach('verified-admin-page', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('dashboard date picker applies only complete ranges and reopens on the selected month', async ({ page, isMobile }) => {
  await page.clock.setFixedTime(new Date(2026, 11, 15, 12))
  await page.route('https://api.github.com/repos/leancodebox/GooseForum/releases', route =>
    route.fulfill({ json: [] }),
  )
  const requests: Array<{ startDate: string; endDate: string }> = []
  await page.route('**/api/admin/traffic-overview', route => {
    requests.push(route.request().postDataJSON())
    return route.fulfill({ json: { code: 0, result: [] } })
  })
  await page.goto('/admin?lang=en')
  const trigger = page.locator('[data-slot="dashboard-date-range-trigger"]')
  const dialog = page.getByRole('dialog')
  const apply = dialog.getByRole('button', { name: 'Apply' })
  const day = (date: string) => dialog.locator(`[data-day="${date}"]`).getByRole('button')
  await expect.poll(() => requests.length).toBe(1)
  await trigger.click()
  await expect(dialog.getByRole('grid')).toHaveCount(isMobile ? 1 : 2)
  await expect(dialog.getByRole('button', { name: 'Last 7 days' })).toHaveAttribute('aria-pressed', 'true')
  await expect(dialog.getByRole('button', { name: 'Go to the Next Month' })).toBeDisabled()
  await expect(day('2026-12-16')).toBeDisabled()
  await expect(apply).toBeDisabled()
  if (isMobile) await dialog.getByRole('button', { name: 'Go to the Previous Month' }).click()
  await day('2026-11-10').click()
  await expect(dialog.getByText(/Select an end date/)).toBeVisible()
  await expect(apply).toBeDisabled()
  await day('2026-11-07').click()
  await expect(apply).toBeEnabled()
  expect(requests).toHaveLength(1)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  expect(requests).toHaveLength(1)

  await trigger.click()
  await expect(dialog.getByRole('button', { name: 'Last 7 days' })).toHaveAttribute('aria-pressed', 'true')
  if (isMobile) await dialog.getByRole('button', { name: 'Go to the Previous Month' }).click()
  await day('2026-11-10').click()
  await day('2026-11-07').click()
  await apply.click()
  await expect.poll(() => requests.at(-1)).toEqual({ startDate: '2026-11-07', endDate: '2026-11-10' })
  expect(requests).toHaveLength(2)
  await trigger.click()
  await expect(dialog.getByRole('grid').first()).toHaveAccessibleName('November 2026')

  await day('2026-11-12').click()
  await expect(apply).toBeDisabled()
  await day('2026-11-12').click()
  await apply.click()
  await expect.poll(() => requests.at(-1)).toEqual({ startDate: '2026-11-12', endDate: '2026-11-12' })
  expect(requests).toHaveLength(3)

  await trigger.click()
  await dialog.getByRole('button', { name: 'Last 30 days' }).click()
  await expect(dialog).toBeHidden()
  await expect.poll(() => requests.at(-1)).toEqual({ startDate: '2026-11-16', endDate: '2026-12-15' })
  expect(requests).toHaveLength(4)
})

test('cold-loads the badges route after preparing its assets translations', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })

  await page.goto('/admin/badges?lang=en')
  await expect(page).toHaveTitle('Badges - GooseForum')
  await expect(page.getByRole('heading', { level: 2, name: 'Badges' })).toBeVisible()
  await expect(page.getByText('Manage system and custom badges.')).toBeVisible()
  expect(errors).toEqual([])
})

test('shows a share card export error and can save the card after reopening', async ({ page }) => {
  await page.goto('/p/test/60?lang=en')
  const share = page.getByRole('button', { name: 'Share topic', exact: true })
  await share.waitFor()
  await page.evaluate(() => {
    const original = HTMLCanvasElement.prototype.toBlob
    HTMLCanvasElement.prototype.toBlob = function (...args) {
      if (this.width === 720) {
        HTMLCanvasElement.prototype.toBlob = original
        throw new DOMException('Canvas export failed', 'SecurityError')
      }
      original.apply(this, args)
    }
  })
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  await share.click()
  const dialog = page.getByRole('dialog', { name: 'Share topic' })
  await expect(dialog.getByRole('alert')).toHaveText('Could not create the image. Please try again.')
  const save = dialog.getByRole('button', { name: 'Save card' })
  await expect(save).toBeDisabled()
  await expect(dialog.getByRole('button', { name: 'Copy link' })).toBeEnabled()
  await dialog.getByRole('button', { name: 'Close' }).click()
  await expect(dialog).toBeHidden()
  await share.click()
  const download = page.waitForEvent('download')
  await save.click()
  expect((await download).suggestedFilename()).toBe('topic-60-1.png')
  expect(errors).toEqual([])
})

test('places the short-topic reply after the post and shares one composer action row', async ({ page }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })

  await page.goto('/p/test/60?lang=en')
  await expect(page).toHaveTitle('Topic detail')
  await expect(page.getByRole('heading', { level: 1, name: 'Topic detail' })).toBeVisible()

  const actions = page.locator('[data-slot="topic-actions"]')
  const reply = actions.getByRole('button', { name: 'Reply to topic' })
  const watch = actions.getByRole('button', { name: 'Watch comments' })
  await expect(reply).toBeInViewport()
  await expect(page.locator('[data-post-no="1"]').getByRole('button', { name: 'Reply', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Reply to topic' })).toHaveCount(1)
  await expect(watch).toHaveAttribute('aria-pressed', 'false')
  const [bodyBox, replyBox, watchBox] = await Promise.all([
    page.locator('[data-slot="post-body"]').boundingBox(),
    reply.boundingBox(),
    watch.boundingBox(),
  ])
  expect(replyBox!.x).toBeGreaterThan(watchBox!.x)
  expect(replyBox!.x + replyBox!.width).toBeCloseTo(bodyBox!.x + bodyBox!.width)
  expect(replyBox!.y - bodyBox!.y - bodyBox!.height).toBeLessThan(32)
  expect(replyBox!.height).toBe(watchBox!.height)

  await watch.click()
  const watched = page.getByRole('button', { name: 'Watching comments' })
  await expect(watched).toHaveCount(1)
  await expect(watched).toHaveAttribute('aria-pressed', 'true')

  await reply.click()
  const toolbar = page.locator('[data-slot="markdown-composer-toolbar"]')
  await expect(toolbar.getByRole('button', { name: 'Post reply' })).toBeVisible()
  await expect(toolbar.getByRole('radio', { name: 'Markdown' })).toBeVisible()
  await expect(toolbar.getByRole('button', { name: 'Preview' })).toBeVisible()
  if (testInfo.project.name === 'mobile-chromium') {
    const editor = page.locator('.markdown-composer-content').filter({ visible: true }).first()
    expect(await editor.evaluate(element => parseFloat(getComputedStyle(element).fontSize))).toBeGreaterThanOrEqual(16)
  }
  expect(errors).toEqual([])
  await testInfo.attach('verified-topic-composer', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('keeps the floating topic controls within the discussion', async ({ page, isMobile }) => {
  await page.setViewportSize(isMobile ? { width: 320, height: 780 } : { width: 1680, height: 900 })
  const payload = structuredClone(topicPage)
  const original = payload.props.postStream.posts[0]
  Object.assign(original, { renderedContent: '<p>Main post</p><div style="height:1600px">Long main post</div>' })
  payload.props.postStream.posts.push({
    ...original, id: 62, postNo: 2, isOwnPost: false,
    renderedContent: '<p>First comment</p><div style="height:1600px">Long comment</div>',
  })
  Object.assign(payload.props.topic, { replyCount: 1, maxPostNo: 2 })
  Object.assign(payload.props.postStream, { afterPostNo: 2, total: 2, maxPostNo: 2 })
  Object.assign(payload.props, { hotTopics: Array.from({ length: 18 }, (_, index) => ({
    ...publishedTopic, id: 100 + index, title: `Related topic ${index + 1}`, url: `/p/post/${100 + index}`,
  })) })
  await page.route('**/__goose_page/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')

  const first = page.locator('[data-slot="topic-reply-first"]')
  const floating = page.locator('[data-slot="topic-reply-floating"]')
  const position = page.getByRole('button', { name: 'Reply position', exact: true })
  await expect(first).toBeAttached()
  await expect(page.locator('[data-post-no="2"]').getByRole('button', { name: 'Reply', exact: true })).toHaveCount(1)
  await expect(first).not.toBeInViewport()
  await expect(floating).toBeHidden()

  await page.evaluate(() => window.scrollTo(0, 400))
  await expect(floating).toBeInViewport()
  const replyBounds = (await floating.boundingBox())!
  const bodyBounds = (await page.locator('[data-slot="post-body"]').first().boundingBox())!
  expect(Math.abs(replyBounds.x + replyBounds.width - bodyBounds.x - bodyBounds.width)).toBeLessThan(2)
  expect(page.viewportSize()!.height - replyBounds.y - replyBounds.height).toBeCloseTo(16)
  if (isMobile) {
    const positionBounds = (await position.boundingBox())!
    expect(positionBounds.x).toBeCloseTo(bodyBounds.x)
    expect(positionBounds.x + positionBounds.width).toBeLessThan(replyBounds.x)
    expect(positionBounds.y).toBeCloseTo(replyBounds.y)
    await position.focus()
    await page.keyboard.press('Tab')
    await expect(floating).toBeFocused()
  }

  await first.evaluate(button => button.scrollIntoView({ block: 'center' }))
  await expect(first).toBeInViewport()
  await expect(floating).toBeHidden()

  await page.locator('[data-post-no="2"]').evaluate(post => {
    window.scrollBy(0, post.getBoundingClientRect().top + 400)
  })
  await expect(floating).toBeInViewport()
  const scroll = await page.evaluate(() => scrollY)
  await floating.click()
  const composer = page.locator('.goose-composer-surface[data-state="open"] section')
  await expect(composer.getByRole('button', { name: 'Post reply' })).toBeVisible()
  await expect(composer.getByText(/^Reply to .* · #/)).toHaveCount(0)
  await expect(floating).toBeHidden()
  expect(await page.evaluate(() => scrollY)).toBe(scroll)
  await composer.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(floating).toBeInViewport()

  const end = page.getByText('All replies shown')
  await end.evaluate(node => node.scrollIntoView({ block: 'center' }))
  await expect(end).toBeInViewport()
  await expect(floating).toBeInViewport()
  const discussion = (await page.locator('[data-event-delegation="image-viewer"]').boundingBox())!
  const parkedReply = (await floating.boundingBox())!
  const endBounds = (await end.boundingBox())!
  expect(discussion.y + discussion.height - parkedReply.y - parkedReply.height).toBeGreaterThanOrEqual(8)
  expect(parkedReply.y + parkedReply.height / 2).toBeCloseTo(endBounds.y + endBounds.height / 2)
  expect(parkedReply.x).toBeGreaterThanOrEqual(endBounds.x + endBounds.width)
  if (isMobile) {
    await expect(position).toBeInViewport()
    const parkedPosition = (await position.boundingBox())!
    expect(parkedPosition.y).toBeCloseTo(parkedReply.y)
    expect(parkedPosition.x + parkedPosition.width).toBeLessThanOrEqual(endBounds.x)
  }
  await expect(page.getByRole('button', { name: 'Reply to topic' })).toHaveCount(2)

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  await expect(floating).not.toBeInViewport()
  if (isMobile) await expect(position).not.toBeInViewport()

  await first.evaluate(button => button.scrollIntoView({ block: 'center' }))
  await expect(first).toBeInViewport()
  await expect(floating).toBeHidden()
})

test('keeps short-message avatars inside every message row', async ({ page }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })

  await page.goto('/messages?userId=9&lang=en')
  await expect(page).toHaveTitle('Messages')
  const items = page.locator('[data-slot="message-scroller-item"]')
  await expect(items).toHaveCount(4)
  const itemCount = await items.count()
  for (let index = 0; index < itemCount; index += 1) {
    const item = items.nth(index)
    const avatar = item.locator('[data-slot="message-avatar"]')
    await expect(avatar).toBeVisible()
    const [itemBox, avatarBox] = await Promise.all([
      item.boundingBox(),
      avatar.boundingBox(),
    ])
    expect(itemBox).not.toBeNull()
    expect(avatarBox).not.toBeNull()
    expect(avatarBox!.y).toBeGreaterThanOrEqual(itemBox!.y)
  }
  expect(errors).toEqual([])
  await testInfo.attach('verified-message-avatars', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('refreshes the active chat with the after cursor', async ({ page }) => {
  await page.clock.install()
  const requests: number[] = []
  page.on('request', request => {
    if (request.url().includes('/api/forum/chat/messages')) {
      const body = request.postDataJSON() as { afterId?: number }
      requests.push(body.afterId || 0)
    }
  })
  await page.goto('/messages?userId=9&lang=en')
  await expect(page.locator('[data-slot="message-scroller-item"]')).toHaveCount(4)
  await page.clock.fastForward(15_000)
  await expect.poll(() => requests).toEqual([0, 4])
  await expect(page.getByRole('region', { name: 'Private conversation' }).getByText('A new message arrived.')).toBeVisible()
  await page.clock.fastForward(15_000)
  await expect.poll(() => requests).toEqual([0, 4, 5])
  await expect(page.getByRole('region', { name: 'Private conversation' }).getByText('A new message arrived.')).toHaveCount(1)
})

test('edits, previews, and saves an announcement in Markdown', async ({ page }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })

  await page.goto('/admin/settings/announcement?lang=en')
  await expect(page).toHaveTitle('Announcement - GooseForum')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Announcement content' })
  await expect(editor).toHaveValue(/Maintenance/)
  await editor.fill('## Updated announcement\n\n**Everything is ready.**')
  await expect(page.getByRole('button', { name: '1. Updated announcement' })).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('radio', { name: 'Preview' }).click()
  const preview = page.locator('[data-slot="announcement-markdown-preview"]')
  await expect(preview.getByRole('heading', { name: 'Updated announcement' })).toBeVisible()
  await expect(preview.getByText('Everything is ready.')).toBeVisible()

  const saveRequest = page.waitForRequest(request =>
    request.url().includes('/api/admin/save-announcement'),
  )
  await page.getByRole('button', { name: 'Save' }).click()
  expect((await saveRequest).postDataJSON()).toMatchObject({
    settings: { enabled: true, content: '', items: [{ id: 'legacy', title: '', enabled: true, content: '## Updated announcement\n\n**Everything is ready.**' }] },
  })
  expect(errors).toEqual([])
  await testInfo.attach('verified-announcement-markdown-editor', {
    body: await page.screenshot({ fullPage: false }),
    contentType: 'image/png',
  })
})

test('keeps the avatar edit overlay below the worn badge', async ({ page }, testInfo) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })
  const badge = {
    code: 'early-member', name: 'Early member', description: 'Early forum member',
    iconUrl: '/static/badges/early-member.svg', color: 'green', level: 'normal',
    grantedAt: '2026-01-01T00:00:00Z', isWearable: true,
  }
  const contributor = { ...badge, code: 'contributor', name: 'Contributor', iconUrl: '/static/badges/contributor.svg' }
  const firstPost = { ...badge, code: 'first-post', name: 'First post', iconUrl: '/static/badges/first-post.svg', isWearable: false }
  await page.route('**/__goose_page/settings**', route => route.fulfill({ json: {
    ...homePage,
    component: 'settings.index',
    props: {
      currentPresetFile: '/static/pic/1.webp',
      avatarPresets: [
        { file: '/static/pic/1.webp', url: '/static/pic/1.webp?t=1791244800' },
        { file: '2026/goose.webp', url: '/file/img/2026/goose.webp' },
      ],
      user: {
        id: 7, username: 'avatar-editor', nickname: 'Avatar Editor', email: 'avatar@example.test',
        locale: 'en', avatarUrl: '/static/pic/1.webp?t=1791244800', profileCoverUrl: '',
        bio: '', signature: '', websiteName: '', website: '', prestige: 0,
        createdAt: '2026-01-01T00:00:00Z', externalInformation: {},
        wornBadgeCode: badge.code, badges: [badge, contributor, firstPost], wearableBadges: [badge, contributor], wornBadge: badge,
      },
      stats: {
        topicCount: 0, replyCount: 0, followerCount: 0, followingCount: 0,
        likeReceivedCount: 0, likeGivenCount: 0, collectionCount: 0,
        createdAt: '2026-01-01T00:00:00Z',
      },
      tabs: [{key:'profile'},{key:'appearance'}],
    },
    layout: {
      ...homePage.layout,
      viewer: { ...homePage.layout.viewer, id: 7, username: 'avatar-editor', isAuthenticated: true },
    },
    meta: { title: 'Avatar settings' },
    url: '/settings?lang=en',
  } }))
  await page.route('**/file/img/2026/goose.webp', route => route.fulfill({
    contentType: 'image/webp', path: fileURLToPath(new URL('../static/pic/2.webp', import.meta.url)),
  }))
  await page.route('**/api/set-preset-avatar', route => {
    expect(route.request().postDataJSON()).toEqual({ avatarUrl: '2026/goose.webp' })
    return route.fulfill({ json: { code: 0, result: { avatarUrl: '/file/img/2026/goose.webp' } } })
  })
  const frames = [
    { code: 'goose', name: 'goose', url: '/static/frames/goose.svg', enabled: true },
    { code: 'crown', name: 'crown', url: '/static/frames/crown.svg', enabled: true },
  ]
  const motionCodes = ['peek', 'comet']
  frames.push(...motionCodes.map(code => ({ code, name: code, url: '/static/frames/motion/' + code + '.svg', enabled: true })))
  await page.route('**/api/avatar-frames', route => route.fulfill({ json: {code:0, result:{
    frames, grants:[{id:42,code:'goose',userId:7,grantedAt:'2026-01-01T00:00:00Z',reason:'Test'}],
  }}}))
  await page.route('**/api/avatar-frames/display', route => route.fulfill({json:{code:0,result:[]}}))
  await page.route('**/api/avatar-frames/wear', route => {
    expect(route.request().postDataJSON()).toEqual({id:42})
    return route.fulfill({json:{code:0,result:true}})
  })
  await page.route('**/api/wear-badge', route => {
    const { badgeCode } = route.request().postDataJSON()
    if (badgeCode === '') return route.fulfill({ json: { code: 1, message: 'Badge update failed.' } })
    expect(badgeCode).toBe(contributor.code)
    return route.fulfill({ json: { code: 0, result: true } })
  })
  await page.goto('/settings?lang=en')
  await expect(page).toHaveTitle(/Avatar settings/)
  await page.getByRole('tab',{name:'Appearance',exact:true}).click()
  const picker = page.getByRole('heading',{name:'Appearance'}).locator('../..')
  await expect(picker.getByRole('tab').first()).toHaveText('Badges')
  await expect(picker.getByRole('tab', { name: 'Badges' })).toHaveAttribute('aria-selected', 'true')
  await picker.getByRole('tab', { name: 'Avatar frames' }).click()
  const preview = picker.locator('[data-slot="look-preview"] > span').first()
  const position = () => preview.evaluate(el => {
    const rect = el.getBoundingClientRect()
    const parent = el.closest('section')!.getBoundingClientRect()
    return [rect.x-parent.x,rect.y-parent.y,rect.width,rect.height]
  })
  const crown = picker.locator('img[src*="/frames/crown.svg"]').first()
  await expect.poll(() => crown.evaluate(el => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  const animations = picker.locator('img[src*="/frames/motion/"]')
  const loaded = (motion: boolean) => animations.evaluateAll((items, play) =>
    items.filter(item => item instanceof HTMLImageElement && item.naturalWidth > 0 && /\?v=[a-f0-9]{12}(&motion#play)?$/.test(item.currentSrc) && item.currentSrc.endsWith('#play') === play).length, motion)
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await expect.poll(() => loaded(true)).toBe(motionCodes.length)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect.poll(() => loaded(false)).toBe(motionCodes.length)
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  const before = await position()
  await picker.getByRole('button', { name: /Peekaboo goose/ }).click()
  await expect(picker.locator('[data-slot="look-preview"] img[src*="/peek.svg?v="]')).toHaveCount(2)
  await expect(picker.getByRole('button', { name: 'Save look' })).toBeDisabled()
  const goose = picker.getByRole('button', { name: /Goose sighting/ })
  await expect(goose).toHaveCSS('border-top-width', '0px')
  await picker.getByRole('button',{name:/Coronation/}).click()
  await expect(picker.getByRole('button',{name:'Save look'})).toBeDisabled()
  await goose.click()
  const artwork = readFileSync(new URL('../static/frames/goose.svg', import.meta.url))
  const version = createHash('sha256').update(artwork).digest('hex').slice(0, 12)
  const frame = goose.locator('img[src*="/goose.svg"]')
  await expect(frame).toHaveAttribute('src', '/static/frames/goose.svg?v=' + version)
  await expect.poll(() => frame.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
  await expect(goose).toHaveCSS('border-top-width', '0px')
  await expect(goose.locator('svg.lucide-check')).toBeVisible()
  expect(await position()).toEqual(before)
  await picker.locator('[data-slot="look-preview"]').scrollIntoViewIfNeeded()
  const badgeOnTop = await picker.locator('[data-slot="look-preview"] > span').evaluateAll(items =>
    items.map(item => {
      const badge = item.querySelector<HTMLElement>('img[alt="Early member"]')!.parentElement!
      const frame = item.querySelector<HTMLElement>('img[src*="frames/goose"]')!
      const rect = badge.getBoundingClientRect()
      badge.style.pointerEvents = frame.style.pointerEvents = 'auto'
      try {
        const layers = document.elementsFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2)
        return layers.indexOf(badge) >= 0 && layers.indexOf(badge) < layers.indexOf(frame)
      } finally {
        badge.style.pointerEvents = frame.style.pointerEvents = ''
      }
    }))
  expect(badgeOnTop).toEqual([true, true])
  await picker.getByRole('button',{name:'Save look'}).click()
  const button = page.getByRole('button', { name: 'Change avatar', exact: true })
  await expect(button.locator('img[src*="frames/goose"]')).toBeVisible()
  await picker.screenshot({path:'/tmp/gf-frames-'+testInfo.project.name+'.png'})
  await expect(button).toBeVisible()
  await expect(button.locator('[data-slot="avatar-image"]')).toBeVisible()
  const badgeImage = button.getByRole('img', { name: badge.name, exact: true })
  await expect(badgeImage).toBeVisible()
  await expect.poll(() => badgeImage.evaluate((image: HTMLImageElement) => image.naturalWidth)).toBeGreaterThan(0)
  await picker.getByRole('tab',{name:'Badges',exact:true}).click()
  const wornChoice = page.getByRole('button', { name: badge.name, exact: true })
  const availableChoice = page.getByRole('button', { name: contributor.name, exact: true })
  const unavailableChoice = page.getByRole('button', { name: firstPost.name, exact: true })
  const noBadgeChoice = page.getByRole('button', { name: 'No badge', exact: true })
  const noBadgeIcon = noBadgeChoice.locator('svg.lucide-badge-minus')
  await expect(noBadgeIcon).toBeVisible()
  await expect(noBadgeIcon.locator('..')).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  await expect(noBadgeChoice.locator('..')).toHaveCSS('column-gap', '4px')
  for (const [choice, name] of [[wornChoice, badge.name], [availableChoice, contributor.name], [unavailableChoice, firstPost.name]] as const) {
    const icon = choice.getByRole('img', { name }).locator('..')
    await expect(icon).toHaveCSS('clip-path', /^polygon\(/)
    await expect(icon).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  }
  for (const choice of [wornChoice, availableChoice, unavailableChoice, noBadgeChoice]) {
    await expect(choice).toHaveCSS('border-top-width', '0px')
  }
  await expect(wornChoice).toHaveAttribute('aria-pressed', 'true')
  await expect(wornChoice.locator('svg.lucide-check')).toBeVisible()
  await expect(wornChoice).toHaveCSS('box-shadow', 'none')
  await expect(availableChoice).toHaveAttribute('aria-pressed', 'false')
  await expect(availableChoice).toBeEnabled()
  await expect(unavailableChoice).toBeDisabled()
  await expect(unavailableChoice).toHaveAccessibleDescription('Cannot be worn')
  await expect(unavailableChoice).toHaveCSS('filter', 'none')
  await expect(unavailableChoice).toHaveCSS('opacity', '1')
  await expect(unavailableChoice.locator('svg.lucide-ban')).toBeVisible()
  await unavailableChoice.press('Enter')
  await expect(wornChoice).toHaveAttribute('aria-pressed', 'true')
  await availableChoice.click()
  await expect(availableChoice.locator('svg.lucide-check')).toBeVisible()
  await expect(wornChoice).toHaveAttribute('aria-pressed', 'false')
  const saveBadge = page.getByRole('button', { name: 'Save look', exact: true })
  await saveBadge.click()
  await expect(saveBadge).toBeDisabled()
  await noBadgeChoice.click()
  await expect(noBadgeChoice).toHaveAttribute('aria-pressed', 'true')
  await expect(noBadgeChoice.locator('svg.lucide-check')).toBeVisible()
  await expect(noBadgeChoice).toHaveCSS('box-shadow', 'none')
  await expect(noBadgeChoice).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  await saveBadge.click()
  await expect(page.locator('[data-sonner-toast][data-type="error"]')).toHaveText('Badge update failed.')
  await expect(page.getByRole('main').getByText('Badge update failed.')).toHaveCount(0)
  await testInfo.attach('badge-selection', {
    body: await noBadgeChoice.locator('..').screenshot(),
    contentType: 'image/png',
  })
  await wornChoice.click()
  const presets = page.getByRole('button', { name: 'Select preset avatar' })
  await expect(presets).toHaveCount(2)
  await expect(presets.first()).toHaveAttribute('aria-pressed', 'true')
  await presets.last().click()
  await page.getByRole('button', { name: 'Apply avatar' }).click()
  await expect(page.getByRole('button', { name: 'Apply avatar' })).toHaveCount(0)
  await expect(button.locator('[data-slot="avatar-image"]')).toHaveAttribute('src', '/file/img/2026/goose.webp')
  await button.hover()
  const overlay = button.locator(':scope > span').last()
  const supportsHover = await page.evaluate(() => matchMedia('(hover: hover)').matches)
  await expect(overlay.locator('svg')).toHaveCSS('opacity', supportsHover ? '1' : '0')
  const order = await button.evaluate(element => {
    const overlay = element.lastElementChild as HTMLElement
    const image = element.querySelector('img[alt="Contributor"]') as HTMLImageElement
    const badge = image.parentElement as HTMLElement
    const avatar = element.querySelector('[data-slot="avatar"]') as HTMLElement
    const rect = badge.getBoundingClientRect()
    const x = rect.left + rect.width * 0.35
    const y = rect.top + rect.height * 0.35
    const originals = [overlay.style.pointerEvents, badge.style.pointerEvents]
    // Include decorative layers in hit testing to inspect their paint order.
    overlay.style.pointerEvents = 'auto'
    badge.style.pointerEvents = 'auto'
    try {
      const layers = document.elementsFromPoint(x, y)
      return {
        badge: layers.indexOf(image), overlay: layers.indexOf(overlay), avatar: layers.indexOf(avatar),
      }
    } finally {
      overlay.style.pointerEvents = originals[0]
      badge.style.pointerEvents = originals[1]
    }
  })
  expect(order.badge).toBeGreaterThanOrEqual(0)
  expect(order.overlay).toBeGreaterThan(order.badge)
  expect(order.avatar).toBeGreaterThan(order.overlay)
  const fileChooser = page.waitForEvent('filechooser')
  await button.click()
  await fileChooser
  expect(errors).toEqual([])
  await testInfo.attach('avatar-overlay-below-badge', {
    body: await page.screenshot({
      path: testInfo.outputPath('avatar-overlay-below-badge.png'), fullPage: false,
    }), contentType: 'image/png',
  })
})

async function openThemeMenu(page: Page) {
  const trigger = page.getByRole('button', { name: 'Choose theme' })
  if (await page.evaluate(() => matchMedia('(hover: hover)').matches)) await trigger.hover()
  else await trigger.click()
}

test('theme reveal preserves mounted content and scroll without loading data again', async ({ page }) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...homePage,
    props: { ...homePage.props, announcement: {
      enabled: true, publishedAt: new Date().toISOString(),
      html: Array.from({ length: 24 }, (_, i) => `<p>Notice paragraph ${i}</p>`).join(''),
    } },
  } }))
  const requests: string[] = []
  page.on('request', request => {
    if (/\/(__goose_page|api)\//.test(request.url())) requests.push(request.url())
  })
  await page.goto('/?lang=en')
  // The panel persists; its lazy content can replace the initial Suspense fallback.
  const announcement = page.getByRole('complementary', { name: 'Announcement', exact: true })
  await expect(announcement.locator('.gf-prose-announcement')).toBeVisible()
  const original = await announcement.elementHandle()
  await page.evaluate(() => window.scrollTo(0, 180))
  const scroll = await page.evaluate(() => window.scrollY)
  expect(scroll).toBeGreaterThan(0)
  const count = requests.length
  await openThemeMenu(page)
  await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await expect(page.locator('html')).not.toHaveClass(/goose-theme-transition/)
  expect(await announcement.evaluate((node, old) => node === old, original)).toBe(true)
  expect(await page.evaluate(() => window.scrollY)).toBe(scroll)
  expect(requests).toHaveLength(count)
})

for (const fallback of ['reduced motion', 'unsupported API']) {
  test(`theme choice works with ${fallback}`, async ({ page }) => {
    if (fallback === 'reduced motion') await page.emulateMedia({ reducedMotion: 'reduce' })
    else await page.addInitScript(() => Object.defineProperty(document, 'startViewTransition', { value: undefined, configurable: true }))
    await page.goto('/?lang=en')
    await openThemeMenu(page)
    await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
    await expect(page.locator('html')).not.toHaveClass(/goose-theme-transition/)
    await expect(page.getByText('No topics yet')).toBeVisible()
  })
}

test('announcement folding keeps read status independent and loads no data', async ({ page }) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...homePage,
    props: { ...homePage.props, announcement: {
      enabled: true, html: '<p>Foldable notice</p>', publishedAt: new Date().toISOString(),
    } },
  } }))
  const requests: string[] = []
  page.on('request', request => {
    if (/\/(__goose_page|api)\//.test(request.url())) requests.push(request.url())
  })
  await page.goto('/?lang=en')
  await expect(page.getByText('Foldable notice')).toBeVisible()
  const count = requests.length
  await page.getByRole('button', { name: 'Collapse announcement' }).click()
  await expect(page.getByText('Foldable notice')).not.toBeVisible()
  await expect(page.getByRole('button', { name: 'Mark announcement as read' })).toBeVisible()
  expect(await page.evaluate(() => localStorage.getItem('goose:announcement:last-read-published-at'))).toBeNull()
  await page.getByRole('button', { name: 'Expand announcement' }).click()
  await expect(page.getByText('Foldable notice')).toBeVisible()
  await page.getByRole('button', { name: 'Mark announcement as read' }).click()
  await expect(page.getByRole('button', { name: 'Mark announcement as read' })).toHaveCount(0)
  expect(requests).toHaveLength(count)
})

test('reply transitions preserve height and resume the same draft without double prompting', async ({ page }) => {
  const prompts: string[] = []
  page.on('dialog', async dialog => { prompts.push(dialog.message()); await dialog.dismiss() })
  await page.addInitScript(() => {
    const animate = Element.prototype.animate
    let paused = false
    Element.prototype.animate = function (...args) {
      const animation = animate.apply(this, args)
      if (!paused && this instanceof HTMLElement && this.classList.contains('goose-composer-surface') && this.dataset.state === 'closed') {
        paused = true
        animation.pause()
      }
      return animation
    }
  })
  await page.goto('/p/test/60?lang=en')
  const reply = page.getByRole('button', { name: 'Reply to topic', exact: true })
  await reply.click()
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await panel.locator('textarea').fill('A draft that must survive transitions')
  const height = await panel.evaluate(node => node.offsetHeight)
  await panel.locator('header').getByRole('button', { name: 'Minimize' }).click()
  const closed = page.locator('.goose-composer-surface[data-state="closed"]')
  // Exit content becomes inert immediately, even before the visual transition ends.
  await expect(closed).toHaveAttribute('inert', '')
  expect(await closed.locator('section').evaluate(node => node.offsetHeight)).toBe(height)
  const bubble = page.locator('.goose-composer-surface[data-state="open"]')
  await bubble.getByRole('button', { name: 'Restore window', exact: true }).click()
  await panel.getByRole('radio', { name: 'Editor', exact: true }).click()
  await expect(panel.locator('[contenteditable="true"]')).toHaveText('A draft that must survive transitions')
  await page.evaluate(() => document.getAnimations().forEach(animation => animation.play()))
  await panel.locator('header').getByRole('button', { name: 'Close', exact: true }).click()
  await expect(page.locator('.goose-composer-surface')).toHaveCount(0)
  await reply.click()
  const editor = panel.locator('[contenteditable="true"]')
  await expect(editor).toHaveText('A draft that must survive transitions')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await editor.fill('Second revision')
  await panel.locator('header').getByRole('button', { name: 'Close', exact: true }).click()
  await expect(panel).toHaveCount(0)
  await page.reload()
  await reply.click()
  const recovery = page.getByRole('dialog', { name: 'Local draft found' })
  await expect(recovery).toContainText('Second revision')
  await page.keyboard.press('Escape')
  await expect(recovery).toHaveCount(0)
  await expect(panel).toHaveCount(0)
  await reply.click()
  await expect(recovery).toContainText('Second revision')
  await recovery.getByRole('button', { name: 'Restore copy' }).click()
  await expect(editor).toHaveText('Second revision')
  expect(prompts).toEqual([])
})

test('reply close resumes the same floor but asks before restoring to a different target', async ({ page }) => {
  const payload = structuredClone(topicPage)
  const first = payload.props.postStream.posts[0]
  payload.props.postStream.posts.push({ ...first, id: 62, postNo: 2, isOwnPost: false, author: { ...first.author, id: 18, username: 'bob' } })
  Object.assign(payload.props.topic, { replyCount: 1, maxPostNo: 2 })
  Object.assign(payload.props.postStream, { total: 2, afterPostNo: 2, maxPostNo: 2 })
  await page.route('**/__goose_page/**', route => route.fulfill({ json: payload }))
  const prompts: string[] = []
  page.on('dialog', async dialog => { prompts.push(dialog.message()); await dialog.dismiss() })
  await page.goto('/p/test/60?lang=en')
  const reply = page.locator('[data-post-no="2"]').getByRole('button', { name: 'Reply', exact: true })
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  const editor = panel.locator('[contenteditable="true"]')
  const close = panel.locator('header').getByRole('button', { name: 'Close', exact: true })
  await reply.click()
  await editor.fill('Only for Bob')
  await close.click()
  await expect(panel).toHaveCount(0)
  await reply.click()
  await expect(editor).toHaveText('Only for Bob')
  await expect(panel.getByText('Reply to bob · #2', { exact: true })).toBeVisible()
  await close.click()
  await expect(panel).toHaveCount(0)
  await page.getByRole('button', { name: 'Reply to topic', exact: true }).first().click()
  await expect(page.getByRole('dialog', { name: 'Local draft found' })).toContainText('Only for Bob')
  await expect(editor).toHaveText('')
  expect(prompts).toEqual([])
})

test('reply close holds unsaved text when browser storage is unavailable', async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(window, 'indexedDB', { value: undefined }))
  await page.goto('/p/test/60?lang=en')
  await page.getByRole('button', { name: 'Reply to topic', exact: true }).click()
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  const editor = panel.locator('[contenteditable="true"]')
  await editor.fill('Not saved')
  const close = panel.locator('header').getByRole('button', { name: 'Close', exact: true })
  await close.click()
  const warning = page.getByRole('dialog')
  await expect(warning).toContainText('Local save failed')
  await warning.getByRole('button', { name: 'Cancel' }).click()
  await expect(editor).toHaveText('Not saved')
  await close.click()
  await warning.getByRole('button', { name: 'Leave without saving' }).click()
  await expect(panel).toHaveCount(0)
})

test('reply close skips a final write after choosing to leave without saving', async ({ page }) => {
  await page.goto('/p/test/60?lang=en')
  const reply = page.getByRole('button', { name: 'Reply to topic', exact: true })
  await reply.click()
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  const editor = panel.locator('[contenteditable="true"]')
  await page.evaluate(() => {
    const put = IDBObjectStore.prototype.put
    IDBObjectStore.prototype.put = function (...args) {
      if (this.name === 'drafts' && !sessionStorage.getItem('allow-draft-save')) throw new DOMException('Storage unavailable')
      return put.apply(this, args)
    }
  })
  await editor.fill('Not saved')
  await panel.locator('header').getByRole('button', { name: 'Close', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('Local save failed')
  await page.evaluate(() => sessionStorage.setItem('allow-draft-save', '1'))
  await page.getByRole('button', { name: 'Leave without saving' }).click()
  await expect(page.locator('.goose-composer-surface')).toHaveCount(0)
  await reply.click()
  await expect(panel.getByRole('button', { name: 'Post reply', exact: true })).toBeEnabled()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(editor).toHaveText('')
})

test('loads post edit history only after the history action is opened', async ({ page }, testInfo) => {
  let historyRequests = 0
  await page.route('**/api/forum/posts/revisions**', async route => {
    historyRequests++
    await route.fulfill({ json: {
      code: 0,
      result: {
        items: Array.from({ length: 10 }, (_, index) => ({ postId: 61, revisionNo: 10 - index, content: `Original body\n${'LongUnbrokenText'.repeat(30)}\n${'More content\n'.repeat(12)}`, createdAt: '2026-09-14T08:00:00Z' })),
        nextCursor: 0,
        hasMore: false,
      },
    } })
  })
  await page.goto('/p/test/60?lang=en')
  await expect(page.getByRole('heading', { name: 'Topic detail' })).toBeVisible()
  expect(historyRequests).toBe(0)

  await page.getByRole('button', { name: 'View edit history' }).click()
  await expect(page.getByRole('dialog', { name: 'Edit history' })).toContainText('Original body')
  expect(historyRequests).toBe(1)
  const dialog = page.getByRole('dialog', { name: 'Edit history' })
  const dimensions = await dialog.locator('.overflow-y-auto').evaluate(element => ({ width: element.clientWidth, scroll: element.scrollWidth }))
  expect(dimensions.scroll).toBeLessThanOrEqual(dimensions.width)
  await dialog.evaluate(element => Promise.all(element.getAnimations().map(animation => animation.finished)))
  const titleBefore = await dialog.getByRole('heading').boundingBox()
  await dialog.locator('.overflow-y-auto').evaluate(element => { element.scrollTop = element.scrollHeight })
  await expect(dialog.locator('article').last()).toBeInViewport()
  expect(Math.abs((await dialog.getByRole('heading').boundingBox())!.y - titleBefore!.y)).toBeLessThan(1)
  await expect(dialog.getByRole('button', { name: 'Close', exact: true })).toBeVisible()
  await dialog.locator('.overflow-y-auto').evaluate(element => { element.scrollTop = 0 })
  await page.screenshot({ path: testInfo.outputPath('edit-history.png') })
  await dialog.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(dialog).toHaveCount(0)
})

test('moderation shows a single underline while switching tabs', async ({ page }) => {
  await page.route('**/__goose_page/moderation**', route => route.fulfill({ json: {
    ...homePage,
    component: 'moderation.index',
    props: { categoryTabs: [], topics: [], pagination: homePage.props.pagination },
    layout: adminPage.layout,
    url: '/moderation?lang=en',
  } }))
  await page.route('**/api/forum/moderation/**', route => route.fulfill({
    json: { code: 0, result: { items: [], nextCursor: 0, hasNext: false } },
  }))
  await page.goto('/moderation?lang=en')
  const list = page.getByRole('tablist', { name: 'Moderator workspace' })
  const indicator = list.locator(':scope > span[aria-hidden="true"]')
  const reports = list.getByRole('tab', { name: 'Reports' })
  const blocked = list.getByRole('tab', { name: 'Blocked posts' })
  const fallbackVisibility = () => list.evaluate(element =>
    Array.from(element.querySelectorAll('[role="tab"]'), tab => getComputedStyle(tab, '::after').visibility),
  )
  await expect(indicator).toBeVisible()
  expect(await fallbackVisibility()).toEqual(['hidden', 'hidden', 'hidden', 'hidden'])
  await blocked.click()
  await expect(blocked).toHaveAttribute('aria-selected', 'true')
  expect(await fallbackVisibility()).toEqual(['hidden', 'hidden', 'hidden', 'hidden'])
  await expect.poll(async () => {
    const underline = (await indicator.boundingBox())!
    const tab = (await blocked.boundingBox())!
    return underline.height === 2 && Math.abs(underline.x - tab.x) < 1 && Math.abs(underline.width - tab.width) < 1
  }).toBe(true)
  await blocked.press('ArrowLeft')
  await expect(reports).toHaveAttribute('aria-selected', 'true')
})

test('settings underline follows variable-width tabs, keyboard selection and resize', async ({ page }) => {
  await page.route('**/api/mfa', route => route.fulfill({ json: {
    code: 0, result: { enabled: false, available: false, remainingCodes: 0 },
  } }))
  await page.route('**/__goose_page/settings**', route => route.fulfill({ json: {
    ...homePage,
    component: 'settings.index',
    props: {
      user: {
        id: 7, username: 'alice', nickname: 'Alice', email: 'alice@example.test',
        locale: 'en', avatarUrl: '', profileCoverUrl: '', bio: '', signature: '',
        websiteName: '', website: '', prestige: 0, createdAt: '2026-01-01T00:00:00Z',
        externalInformation: {}, wornBadgeCode: '', badges: [], wearableBadges: [],
      },
      stats: {
        topicCount: 0, replyCount: 0, followerCount: 0, followingCount: 0,
        likeReceivedCount: 0, likeGivenCount: 0, collectionCount: 0, createdAt: '2026-01-01T00:00:00Z',
      },
      privacy: { showTopics: true, showActivity: true, showFollowing: true },
      tabs: [{ key: 'profile', label: 'Profile' }, { key: 'privacy', label: 'Privacy' }],
    },
    layout: { ...homePage.layout, viewer: { ...homePage.layout.viewer, id: 7, username: 'alice', isAuthenticated: true } },
    url: '/settings?lang=en',
  } }))
  await page.goto('/settings?lang=en')
  await expect(page.getByRole('radio', { name: 'Infinite scroll' })).toBeChecked()
  await page.getByRole('radio', { name: 'Pagination' }).check()
  const list = page.getByRole('tablist', { name: 'Settings sections' })
  const indicator = list.locator(':scope > span[aria-hidden="true"]')
  await expect(list).toHaveAttribute('data-sliding-indicator', 'true')
  const aligned = async () => list.evaluate(element => {
    const tab = element.querySelector('[data-state="active"]')!
    const line = element.querySelector(':scope > span')!
    const button = tab.getBoundingClientRect()
    const underline = line.getBoundingClientRect()
    return Math.abs(button.x - underline.x) < 1 && Math.abs(button.width - underline.width) < 1 && Math.abs(button.bottom - underline.bottom) < 1
  })
  await expect(indicator).toBeVisible()
  await expect.poll(aligned).toBe(true)
  await page.getByRole('tab', { name: 'Privacy', exact: true }).click()
  await expect(page.getByRole('checkbox', { name: 'Show my topics' })).toBeVisible()
  await expect.poll(aligned).toBe(true)
  await page.getByRole('tab', { name: 'Privacy', exact: true }).press('ArrowLeft')
  await expect(page.getByRole('tab', { name: 'Profile', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect.poll(aligned).toBe(true)
  await expect(page.getByRole('radio', { name: 'Pagination' })).toBeChecked()
  await page.setViewportSize({ width: 600, height: 900 })
  await expect.poll(aligned).toBe(true)
})

test('keeps the active reply branch while its submission is pending', async ({ page }) => {
  let complete!: () => void
  const created = { ...topicPage.props.postStream.posts[0], id: 62, postNo: 2, content: 'Submitted reply', renderedContent: '<p>Submitted reply</p>', sourceVersion: 1 }
  await page.route('**/api/forum/posts/create', async route => {
    await new Promise<void>(resolve => { complete = resolve })
    await route.fulfill({ json: { code: 0, result: created } })
  })
  await page.route('**/api/forum/posts/window**', route => route.fulfill({ json: { code: 0, result: {
    ...topicPage.props.postStream, posts: [...topicPage.props.postStream.posts, created], afterPostNo: 2, maxPostNo: 2, total: 2,
  } } }))
  await page.goto('/p/test/60?lang=en')
  const reply = page.locator('[data-slot="topic-reply-first"]')
  await reply.click()
  const panel = page.locator('.goose-composer-surface section')
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await panel.locator('textarea').fill('Submitted reply')
  await panel.getByRole('button', { name: 'Post reply', exact: true }).click()
  await expect(reply).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Edit', exact: true }).first()).toBeDisabled()
  await panel.locator('textarea').fill('Unsubmitted next reply')
  complete()
  await expect(panel.getByRole('button', { name: 'Post reply', exact: true })).toBeEnabled()
  await expect(panel.locator('textarea')).toHaveValue('Unsubmitted next reply')
  await expect(panel).toBeVisible()
})

test('shows a flat suspension notice with the account security entry', async ({ page }, testInfo) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...homePage, layout: { ...homePage.layout, viewer: { ...publishPage.layout.viewer, restrictionStatus: 'suspended', restrictionUntil: '2099-01-01T00:00:00Z', restrictionReason: 'Community moderation decision' } },
  } }))
  await page.goto('/?lang=en')
  await expect(page.getByText('Your account is suspended. You can read and manage account security.')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Account security', exact: true })).toHaveAttribute('href', '/settings?tab=account')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: testInfo.outputPath('account-suspended.png'), fullPage: true })
})

test('filters personal login history with controls that fit the settings panel', async ({ page }, testInfo) => {
  await page.clock.setFixedTime(new Date('2026-10-04T12:00:00Z'))
  await page.route('**/__goose_page/settings**', route => route.fulfill({ json: {
    ...homePage, component: 'settings.index', url: '/settings?tab=sessions&lang=en',
    props: {
      user: {
        id: 7, username: 'alice', nickname: 'Alice', email: 'alice@example.test',
        locale: 'en', avatarUrl: '', profileCoverUrl: '', bio: '', signature: '',
        websiteName: '', website: '', prestige: 0, createdAt: '2026-01-01T00:00:00Z',
        externalInformation: {}, wornBadgeCode: '', badges: [], wearableBadges: [],
      },
      stats: { topicCount: 0, replyCount: 0, followerCount: 0, followingCount: 0, likeReceivedCount: 0, likeGivenCount: 0, collectionCount: 0, createdAt: '2026-01-01T00:00:00Z' },
      privacy: { showTopics: true, showActivity: true, showFollowing: true },
      tabs: [{ key: 'profile', label: 'Profile' }, { key: 'sessions', label: 'Login devices' }],
    },
    layout: { ...homePage.layout, viewer: { ...homePage.layout.viewer, id: 7, username: 'alice', isAuthenticated: true } },
  } }))
  await page.route('**/api/auth-sessions', route => route.fulfill({ json: { code: 0, result: [] } }))
  let method = ''
  let cursor = 0
  let since = ''
  let until = ''
  await page.route('**/api/auth-logs**', route => {
    const query = new URL(route.request().url()).searchParams
    method = query.get('method') || ''
    cursor = Number(query.get('cursor') || 0)
    since = query.get('since') || ''
    until = query.get('until') || ''
    expect(query.has('page')).toBe(false)
    return route.fulfill({ json: { code: 0, result: {
      list: [{id:cursor ? 5 : 45,userId:7,action:'login_success',authMethod:method || 'password',result:'success',oauthProvider:'',clientIp:'127.0.0.1',userAgent:cursor ? 'Older security browser' : 'Recent security browser',createdAt:'2026-10-03T09:00:00Z'}],
      nextCursor:cursor ? 0 : 45,hasMore:cursor === 0,pageSize:20,
    } } })
  })
  await page.goto('/settings?tab=sessions&lang=en')
  await expect(page.getByRole('heading', { name: 'Login and security history' })).toBeVisible()
  const select = page.getByLabel('Method', { exact: true })
  await expect(select).toHaveAttribute('data-slot', 'select-trigger')
  await page.getByRole('button', {name:'Next', exact:true}).click()
  await expect.poll(() => cursor).toBe(45)
  await expect(page.getByText('Older security browser', {exact:true})).toBeVisible()
  await expect(page.getByRole('button', {name:'Next', exact:true})).toBeDisabled()
  await page.getByRole('button', {name:'Previous', exact:true}).click()
  await expect.poll(() => cursor).toBe(0)
  await page.getByRole('button', {name:'Next', exact:true}).click()
  await expect.poll(() => cursor).toBe(45)
  await select.click()
  const menu = page.getByRole('listbox')
  const triggerBounds = await select.boundingBox()
  await expect.poll(async () => Math.abs((await menu.boundingBox())!.width - triggerBounds!.width)).toBeLessThanOrEqual(1)
  await expect.poll(async () => Math.abs((await menu.boundingBox())!.x - triggerBounds!.x)).toBeLessThanOrEqual(1)
  await page.screenshot({path: testInfo.outputPath('personal-log-select.png')})
  await page.getByRole('option', { name: 'Two-factor authentication', exact: true }).click()
  await expect.poll(() => method).toBe('mfa')
  await expect.poll(() => cursor).toBe(0)
  const range = page.getByLabel('Date range', {exact:true})
  await range.click()
  const calendar = page.locator('[data-slot="date-range-picker-content"][data-state="open"]')
  await expect(calendar).toHaveCSS('opacity', '1')
  expect(await calendar.evaluate(element => element.getBoundingClientRect().right <= innerWidth + 1 && element.getBoundingClientRect().left >= 0)).toBe(true)
  await page.screenshot({path:testInfo.outputPath('personal-log-date-range.png')})
  await calendar.locator('[data-day="10/1/2026"]').first().click()
  expect(since).toBe('')
  await calendar.locator('[data-day="10/4/2026"]').first().click()
  await expect.poll(() => since).not.toBe('')
  expect(new Date(since).getDate()).toBe(1)
  expect(new Date(until).getDate()).toBe(4)
  await range.click()
  await page.getByRole('button', {name:'Clear date range',exact:true}).click()
  await expect.poll(() => since).toBe('')
  expect(until).toBe('')
  await expect(select.locator('[data-slot="select-value"]')).toHaveText('Two-factor authentication')
  expect(await select.locator('[data-slot="select-value"]').evaluate(element => element.scrollWidth <= element.clientWidth + 1)).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true)
  await page.getByRole('heading', { name: 'Login and security history' }).scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath('personal-login-logs.png'), fullPage: true })
  await select.click()
  await page.getByRole('option', { name: 'All', exact: true }).click()
  await expect.poll(() => method).toBe('')
})

test('shows cluster nodes in the standard admin layout in local mode', async ({ page }, testInfo) => {
  await page.route('**/__goose_page/admin/cluster**', route => route.fulfill({ json: {
    ...adminPage, url: '/admin/cluster?lang=zh',
  } }))
  await page.route('**/api/admin/cluster/nodes', route => route.fulfill({ json: { code: 0, result: {
    mode: 'memory', instanceId: '76d6218a-7e9', observedAt: new Date().toISOString(), incomplete: false,
    nodes: [{ instanceId: '76d6218a-7e9', name: 'MacBook-Pro-5.local', version: 'dev-dirty',
      deploymentId: '66a5879147ff', startedAt: new Date().toISOString(), state: 'ready' }],
  } } }))
  await page.goto('/admin/cluster?lang=zh')
  const content = page.locator('[data-slot="admin-page"]')
  await expect(content.getByRole('heading', { name: '集群节点' })).toBeVisible()
  await expect(content.getByText('当前请求')).toHaveCount(0)
  await expect(content.getByText('最近更新', { exact: false })).toBeVisible()
  await content.screenshot({ path: testInfo.outputPath('local.png') })
})

test('shows cluster nodes and refreshes heartbeat status', async ({ page }, testInfo) => {
  await page.route('**/__goose_page/admin/cluster**', route => route.fulfill({ json: {
    ...adminPage, url: '/admin/cluster?lang=en',
  } }))
  let recovered = false
  await page.route('**/api/admin/cluster/nodes', route => {
    const node = { version: '1.2.0', deploymentId: 'd123456789012', startedAt: new Date().toISOString() }
    return route.fulfill({ json: { code: 0, result: {
      mode: 'redis', instanceId: 'a', observedAt: new Date().toISOString(), incomplete: false,
      nodes: [
        { ...node, instanceId: 'a', name: 'web-01', state: 'ready', ageSeconds: 1 },
        { ...node, instanceId: 'b', name: 'web-02', state: recovered ? 'ready' : 'lost', ageSeconds: recovered ? 2 : 45 },
      ],
    } } })
  })
  await page.goto('/admin/cluster?lang=en')
  const remote = page.getByRole('row').filter({ hasText: 'web-02' })
  await expect(remote).toContainText('Unreachable')
  await page.locator('[data-slot="admin-page"]').screenshot({ path: testInfo.outputPath('cluster.png') })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  recovered = true
  await expect(remote).toContainText('Ready', { timeout: 15000 })
})

test('filters the new administrator login history in the existing flat layout', async ({ page }, testInfo) => {
  await page.clock.setFixedTime(new Date('2026-10-04T12:00:00Z'))
  await page.route('**/__goose_page/admin/auth-logs**', route => route.fulfill({ json: {
    ...adminPage, url: '/admin/auth-logs?lang=en',
  } }))
  let filter = ''
  let cursor = 0
  await page.route('**/api/admin/auth-logs**', route => {
    const query = new URL(route.request().url()).searchParams
    filter = query.get('result') || ''
    cursor = Number(query.get('cursor') || 0)
    expect(query.has('page')).toBe(false)
    return route.fulfill({ json: { code: 0, result: {
      list: [{ id: cursor ? 12 : 32, userId: 7, action: 'login_success', authMethod: 'password', result: 'success', oauthProvider: '', clientIp: '127.0.0.1', userAgent: cursor ? 'Older browser' : 'Quality browser', createdAt: '2026-10-03T09:00:00Z' }], nextCursor:cursor ? 0 : 32,hasMore:cursor === 0,pageSize:20,
    } } })
  })
  await page.goto('/admin/auth-logs?lang=en')
  await expect(page.getByRole('heading', { name: 'Login and security history' })).toBeVisible()
  await expect(page.getByText('Quality browser')).toBeVisible()
  await page.getByRole('button', {name:'Next', exact:true}).click()
  await expect.poll(() => cursor).toBe(32)
  await expect(page.getByText('Older browser', {exact:true})).toBeVisible()
  await expect(page.getByRole('button', {name:'Next', exact:true})).toBeDisabled()
  await page.getByRole('button', {name:'Previous', exact:true}).click()
  await expect.poll(() => cursor).toBe(0)
  await page.getByRole('button', {name:'Next', exact:true}).click()
  await expect.poll(() => cursor).toBe(32)
  await page.getByLabel('Result', { exact: true }).click()
  const triggerBounds = await page.getByLabel('Result', {exact:true}).boundingBox()
  const menu = page.getByRole('listbox')
  await expect.poll(async () => Math.abs((await menu.boundingBox())!.width - triggerBounds!.width)).toBeLessThanOrEqual(1)
  await expect.poll(async () => Math.abs((await menu.boundingBox())!.x - triggerBounds!.x)).toBeLessThanOrEqual(1)
  await page.screenshot({path: testInfo.outputPath('admin-log-select.png')})
  await page.getByRole('option', { name: 'Failure', exact: true }).click()
  await expect.poll(() => filter).toBe('failure')
  await expect.poll(() => cursor).toBe(0)
  await page.getByLabel('Date range', {exact:true}).click()
  const calendar = page.locator('[data-slot="date-range-picker-content"][data-state="open"]')
  await expect(calendar).toHaveCSS('opacity', '1')
  expect(await calendar.evaluate(element => element.getBoundingClientRect().right <= innerWidth + 1 && element.getBoundingClientRect().left >= 0)).toBe(true)
  await page.screenshot({path:testInfo.outputPath('admin-log-date-range.png')})
  await calendar.locator('[data-day="10/1/2026"]').first().click()
  await calendar.locator('[data-day="10/4/2026"]').first().click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: testInfo.outputPath('admin-login-logs.png'), fullPage: true })
  expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()).violations).toEqual([])
})

test('restores the browser local draft only after an explicit choice', async ({ page }, testInfo) => {
  page.on('dialog', dialog => dialog.accept())
  await page.goto('/publish?lang=en')
  await page.getByPlaceholder('Enter topic title').fill('Browser draft survives refresh')
  await page.getByRole('button', { name: 'Coding', exact: true }).click()
  await page.getByRole('textbox', { name: 'Write and format the body directly' }).fill('The complete unfinished draft')
  await expect(page.getByText('Local copy saved', { exact: true })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('dialog', { name: 'Local draft found' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Restore copy', exact: true })).toBeVisible()
  await expect(page.getByPlaceholder('Enter topic title')).toHaveValue('')
  await page.getByRole('button', { name: 'Restore copy', exact: true }).click()
  await expect(page.getByPlaceholder('Enter topic title')).toHaveValue('Browser draft survives refresh')
  await expect(page.getByRole('textbox', { name: 'Write and format the body directly' })).toHaveText('The complete unfinished draft')
  const header = page.getByRole('heading', { name: 'Publish topic', exact: true }).locator('xpath=ancestor::header')
  expect(await header.evaluate(element => getComputedStyle(element).borderBottomWidth)).toBe('0px')
  await expect(page.getByText('Local copy saved', { exact: true })).toBeVisible()
  const checklist = page.getByRole('heading', { name: 'Publish checklist', exact: true })
  expect(await checklist.evaluate(element => Boolean(element.closest('aside')?.querySelector('[data-slot="local-draft-status"]')))).toBe(true)
  const checklistBox = await checklist.boundingBox()
  const statusBox = await page.locator('[data-slot="local-draft-status"]').boundingBox()
  expect(statusBox!.y).toBeGreaterThan(checklistBox!.y + checklistBox!.height)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: testInfo.outputPath('local-draft-restored.png'), fullPage: true })
})

test('does not save empty metadata and cleans cleared or discarded local drafts', async ({ page }, testInfo) => {
  const storedDrafts = () => page.evaluate(async () => {
    const request = indexedDB.open('gooseforum-local-drafts', 1)
    const database = await new Promise<IDBDatabase>((resolve, reject) => {
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => reject(request.error)
    })
    const all = database.transaction('drafts', 'readonly').objectStore('drafts').getAll()
    const count = await new Promise<number>((resolve, reject) => {
      all.onsuccess = () => resolve(all.result.length)
      all.onerror = () => reject(all.error)
    })
    database.close()
    return count
  })
  await page.goto('/publish?lang=en')
  page.on('dialog', dialog => dialog.accept())
  await page.getByRole('button', { name: 'Coding', exact: true }).click()
  await page.waitForTimeout(1200)
  expect(await storedDrafts()).toBe(0)
  const title = page.getByPlaceholder('Enter topic title')
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  await title.fill('Unfinished topic')
  await editor.fill('A single local draft')
  await expect(page.getByText('Local copy saved', { exact: true })).toBeVisible()
  expect(await storedDrafts()).toBe(1)
  await title.clear()
  await editor.press('ControlOrMeta+A')
  await editor.press('Backspace')
  await expect(editor).toHaveText('')
  await expect.poll(storedDrafts).toBe(0)
  await editor.fill('Keep this until choosing discard')
  await expect(page.getByText('Local copy saved', { exact: true })).toBeVisible()
  await page.reload()
  const prompt = page.getByRole('dialog', { name: 'Local draft found' })
  await expect(prompt).toBeVisible()
  await page.screenshot({ path: testInfo.outputPath('single-draft-recovery.png'), fullPage: true })
  await prompt.getByRole('button', { name: 'Discard local draft', exact: true }).click()
  await expect.poll(storedDrafts).toBe(1)
  await prompt.getByRole('button', { name: 'Delete copy', exact: true }).click()
  await expect(prompt).not.toBeVisible()
  await expect.poll(storedDrafts).toBe(0)
  await page.reload()
  await expect(page.getByPlaceholder('Enter topic title')).toBeVisible()
  await expect(prompt).not.toBeVisible()
  expect(await storedDrafts()).toBe(0)
})

test('finds users by nickname from site search and inserts the username in a mention', async ({ page }) => {
  await page.route('**/__goose_page/search?*', route => route.fulfill({json: {
    ...homePage, component:'search.index', url:'/search?q=小王', props: {
      query:'小王', sort:'relevance', topics:[], matches:{}, total:0, totalPages:0, pagination:homePage.props.pagination,
    },
  }}))
  await page.route('**/__goose_page/members?*', route => {
    const q = new URL(route.request().url()).searchParams.get('q')
    return route.fulfill({json:{...homePage, component:'members.index', url:'/members?q='+encodeURIComponent(q ?? ''), props:{
      query:q, members:[], results:q === '小王' ? [{id:'9007199254740993',username:'wang',nickname:'小王'}] : [],
      pagination:{hasNext:false, nextUrl:''},
    }}})
  })
  await page.goto('/search?q=小王&lang=en')
  await page.getByRole('link',{name:'Search users'}).click()
  await expect(page.getByRole('link',{name:/小王.*@wang/})).toHaveAttribute('href','/u/9007199254740993')
  const search = page.getByRole('searchbox',{name:'Search by username or nickname'})
  await search.fill('missing')
  await search.press('Enter')
  await expect(page.getByText('No matching members')).toBeVisible()
  await page.route('**/api/mention-users**', route => {
    const q = new URL(route.request().url()).searchParams.get('query')
    return route.fulfill({json:{code:0,result:q === '小王' ? [{id:'12',username:'wang',nickname:'小王'}] : []}})
  })
  await page.goto('/publish?lang=en')
  await page.getByRole('radio',{name:'Markdown', exact:true}).click()
  const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await body.fill('@小王')
  await page.getByRole('option',{name:/小王.*@wang/}).click()
  await expect(body).toHaveValue('[mention user="12"]@wang[/mention]')
})

test('offers the reply target before the topic author without a search request', async ({ page }) => {
  const payload = structuredClone(topicPage)
  Object.assign(payload.layout.viewer, {id: 8, username: 'reader'})
  const first = payload.props.postStream.posts[0]
  payload.props.postStream.posts.push({...first, id: 62, postNo: 2, isOwnPost: false, author: {...first.author, id: 18, username: 'bob'}})
  Object.assign(payload.props.topic, {replyCount: 1, maxPostNo: 2})
  Object.assign(payload.props.postStream, {total: 2, afterPostNo: 2, maxPostNo: 2})
  await page.route('**/__goose_page/**', route => route.fulfill({json: payload}))
  const requests: string[] = []
  page.on('request', request => { if (request.url().includes('/api/mention-users')) requests.push(request.url()) })
  await page.goto('/p/test/60?lang=en')
  await page.locator('[data-post-no="2"]').getByRole('button', {name: 'Reply', exact: true}).click()
  const editor = page.locator('[contenteditable="true"]').last()
  await editor.fill('@')
  const options = page.getByRole('listbox').getByRole('option')
  await expect(options.first()).toHaveText('@bob')
  await expect(options.nth(1)).toHaveText('@alice')
  await editor.press('Enter')
  await expect(editor.locator('[data-mention-user="18"]')).toHaveText('@bob')
  expect(requests).toEqual([])
})

test('inserts a stable mention and preserves it across editor modes', async ({ page }, testInfo) => {
  await page.route('**/api/mention-users**', route => route.fulfill({ json: { code: 0, result: [{ id: '12', username: 'alice' }] } }))
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await body.fill('Hello @ali')
  await body.press('End')
  await expect(page.getByRole('option', { name: '@alice', exact: true })).toBeVisible()
  await body.press('Enter')
  await expect(body).toHaveValue('Hello [mention user="12"]@alice[/mention]')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  await expect(page.locator('[contenteditable="true"] [data-mention-user="12"]')).toHaveText('@alice')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await expect(body).toHaveValue('Hello [mention user="12"]@alice[/mention]')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: testInfo.outputPath('stable-mention-editor.png'), fullPage: true })
})

test('inserts and edits inline and display math in the visual editor', async ({ page }) => {
  await page.goto('/publish?lang=en')
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const menu = page.getByRole('button', { name: 'Math formula', exact: true })
  await editor.fill('Energy ')
  await menu.click()
  await page.getByRole('menuitem', { name: 'Inline formula' }).click()
  const inlineDialog = page.getByRole('dialog', { name: 'Inline formula' })
  await inlineDialog.getByLabel('LaTeX source').fill('E=mc^2')
  await expect(inlineDialog.locator('math msup')).toBeVisible()
  await inlineDialog.getByRole('button', { name: 'Apply formula' }).click()
  const inline = editor.getByRole('button', { name: 'Edit formula' })
  await expect(inline.locator('math')).toBeVisible()
  await expect(editor.locator('p').filter({ has: page.getByRole('button', { name: 'Edit formula' }) })).toContainText('Energy')

  await inline.click()
  await expect(inlineDialog.getByLabel('LaTeX source')).toHaveValue('E=mc^2')
  await inlineDialog.getByLabel('LaTeX source').fill('\\frac{')
  await expect(inlineDialog.getByRole('alert')).toContainText('Check the LaTeX syntax')
  await expect(inlineDialog.getByRole('button', { name: 'Apply formula' })).toBeDisabled()
  await inlineDialog.getByLabel('LaTeX source').fill('\\sqrt{x}')
  await inlineDialog.getByRole('button', { name: 'Apply formula' }).click()
  await expect(inline.locator('math msqrt')).toBeVisible()

  await menu.click()
  await page.getByRole('menuitem', { name: 'Display formula' }).click()
  const blockDialog = page.getByRole('dialog', { name: 'Display formula' })
  await blockDialog.getByLabel('LaTeX source').fill('\\frac{1}{2}')
  await blockDialog.getByRole('button', { name: 'Apply formula' }).click()
  const block = editor.locator('.math-editor-block')
  await expect(block.locator('math mfrac')).toBeVisible()
  if (await page.evaluate(() => matchMedia('(hover: hover)').matches)) await block.hover()
  await block.getByRole('button', { name: 'Edit formula' }).click()
  await expect(blockDialog.getByLabel('LaTeX source')).toHaveValue('\\frac{1}{2}')
  await blockDialog.getByLabel('LaTeX source').fill('\\frac{3}{4}')
  await blockDialog.getByRole('button', { name: 'Apply formula' }).click()
  await expect(block.locator('math mfrac')).toHaveText('34')

  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await expect(body).toHaveValue(/\$\\sqrt\{x\}\$/)
  await expect(body).toHaveValue(/\$\$\n\\frac\{3\}\{4\}\n\$\$/)
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  const preview = page.locator('[data-slot="markdown-composer-preview"]')
  await expect(preview.locator('[data-math="inline"] math msqrt')).toBeVisible()
  await expect(preview.locator('[data-math="block"] math mfrac')).toHaveText('34')

  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  if (await page.evaluate(() => matchMedia('(hover: hover)').matches)) await block.hover()
  await block.getByRole('button', { name: 'Delete formula' }).click()
  await expect(block).toHaveCount(0)
  await editor.press('ControlOrMeta+z')
  await expect(block.locator('math mfrac')).toHaveText('34')

  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = '<p>Energy <span data-math="inline" data-math-source="\\sqrt{x}">$\\sqrt{x}$</span></p>'
    + '<div data-math="block" data-math-source="\\frac{3}{4}">$$\n\\frac{3}{4}\n$$</div>'
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  await expect(page.locator('[data-slot="post-body"] [data-math="inline"] math msqrt')).toBeVisible()
  await expect(page.locator('[data-slot="post-body"] [data-math="block"] math mfrac')).toHaveText('34')
})

test('chooses a code language and highlights edited code in the visual editor', async ({ page }) => {
  await page.goto('/publish?lang=en')
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  await editor.click()
  await page.getByRole('button', { name: 'Code block', exact: true }).click()

  const block = editor.locator('[data-slot="editor-code-block"]')
  const language = block.getByRole('combobox', { name: 'Code language' })
  const code = block.locator('pre code')
  const toolbar = block.locator('.code-editor-toolbar')
  if (await page.evaluate(() => matchMedia('(hover: hover)').matches)) {
    await page.mouse.move(0, 0)
    await expect(toolbar).toHaveCSS('opacity', '0')
    await block.hover()
  }
  await expect(toolbar).toHaveCSS('opacity', '1')
  await expect(toolbar).toBeInViewport()
  await expect(language).toHaveValue('')
  await language.selectOption({ label: 'JavaScript' })
  await code.click()
  await page.keyboard.insertText('const answer = 42')
  await expect(code.locator('.hljs-keyword')).toHaveText('const')
  await page.keyboard.insertText(' + 1')
  await expect(code.locator('.hljs-number')).toHaveText(['42', '1'])

  await language.selectOption({ label: 'Plain text' })
  await expect(code.locator('.hljs-keyword')).toHaveCount(0)
  await expect(code).toHaveText('const answer = 42 + 1')
  await language.selectOption({ label: 'TypeScript' })
  await expect(code.locator('.hljs-keyword')).toHaveText('const')
  await page.keyboard.press('ControlOrMeta+z')
  await expect(language).toHaveValue('')
  await expect(code).toHaveText('const answer = 42 + 1')
  await page.keyboard.press('ControlOrMeta+Shift+z')
  await expect(language).toHaveValue('typescript')

  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const markdown = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await expect(markdown).toHaveValue('```typescript\nconst answer = 42 + 1\n```')
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  await expect(page.locator('[data-slot="markdown-composer-preview"] code.language-typescript .hljs-keyword')).toHaveText('const')

  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await markdown.fill('```js title="example"\nconst answer = 42\n```')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  await expect(language).toHaveValue('javascript')
  await language.selectOption({ label: 'Plain text' })
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await expect(markdown).toHaveValue('```plaintext title="example"\nconst answer = 42\n```')
})

test('aligns task checkboxes with the first line in the editor and preview', async ({ page }) => {
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here').fill([
    '## 任务列表', '',
    '- [x] 完成 Markdown 语法梳理',
    `- [ ] ${'补充 Mermaid 图表和公式示例，'.repeat(8)}校对全文`,
    '', '1. [ ] Ordered task',
  ].join('\n'))
  const visual = page.locator('.ProseMirror')
  const preview = page.locator('[data-slot="markdown-composer-preview"]')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  await expect(visual.locator('ol > li')).toHaveCSS('display', 'list-item')
  await page.evaluate(() => document.fonts.ready)

  function checkboxLayout(item: Element) {
    const checkbox = item.querySelector('input')!.getBoundingClientRect()
    const text = document.createTreeWalker(item, NodeFilter.SHOW_TEXT)
    let node = text.nextNode()
    while (node && !node.textContent?.trim()) node = text.nextNode()
    const start = node!.textContent!.search(/\S/)
    const range = document.createRange()
    range.setStart(node!, start)
    range.setEnd(node!, start + 1)
    const firstGlyph = range.getBoundingClientRect()
    const list = item.parentElement!.getBoundingClientRect()
    return {
      indent: checkbox.x - list.x,
      offset: checkbox.y + checkbox.height / 2 - firstGlyph.y - firstGlyph.height / 2,
    }
  }
  const editorItems = visual.locator('ul > .visual-task-item')
  const edited = [await editorItems.first().evaluate(checkboxLayout), await editorItems.last().evaluate(checkboxLayout)]
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  const previewItems = preview.locator('ul > .task-list-item')
  const rendered = [await previewItems.first().evaluate(checkboxLayout), await previewItems.last().evaluate(checkboxLayout)]
  for (let index = 0; index < edited.length; index++) {
    expect(Math.abs(edited[index].offset)).toBeLessThan(3)
    expect(Math.abs(edited[index].indent - rendered[index].indent)).toBeLessThan(1)
    expect(Math.abs(edited[index].offset - rendered[index].offset)).toBeLessThan(3)
  }
})

test('toggles task lists in the visual editor and preserves their Markdown and code examples', async ({ page }) => {
  await page.goto('/publish?lang=en')
  const markdown = page.getByRole('radio', { name: 'Markdown', exact: true })
  const editor = page.getByRole('radio', { name: 'Editor', exact: true })
  const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  const visualBody = page.getByRole('textbox', { name: 'Write and format the body directly' })
  await markdown.click()

  await body.fill('- [x] Done\n- [ ] Next')
  await editor.click()
  await expect(editor).toBeChecked()
  const done = page.getByRole('checkbox', { name: 'Done', exact: true })
  const next = page.getByRole('checkbox', { name: 'Next', exact: true })
  await expect(done).toBeChecked()
  await expect(next).not.toBeChecked()
  await next.press('Space')
  await done.uncheck()
  await expect(next).toBeChecked()
  await markdown.click()
  await expect(markdown).toBeChecked()
  await expect(body).toHaveValue('- [ ] Done\n- [x] Next')

  await editor.click()
  await expect(visualBody).toBeFocused()
  await visualBody.locator('.visual-task-item p').last().evaluate(element => window.getSelection()?.collapse(element, element.childNodes.length))
  await page.keyboard.press('Enter')
  await page.keyboard.insertText('Added')
  await expect(page.getByRole('checkbox', { name: 'Added', exact: true })).not.toBeChecked()
  await markdown.click()
  await expect(body).toHaveValue('- [ ] Done\n- [x] Next\n- [ ] Added')

  await body.fill('- Ordinary')
  await editor.click()
  await expect(visualBody).toBeFocused()
  await visualBody.locator('li p').evaluate(element => window.getSelection()?.collapse(element, 0))
  await page.keyboard.type('[ ] ')
  await expect(page.getByRole('checkbox', { name: 'Ordinary', exact: true })).not.toBeChecked()
  await markdown.click()
  await expect(body).toHaveValue('- [ ] Ordinary')

  await body.fill('[future]Example[/future]')
  await editor.click()
  await expect(markdown).toBeChecked()
  await expect(page.getByText('This body contains syntax the visual editor does not support. Continue editing in Markdown mode.')).toBeVisible()

  const example = '```markdown\n- [x] Done\n- [ ] Next\n```'
  await body.fill(example)
  await editor.click()
  await expect(editor).toBeChecked()
  await expect(page.locator('.ProseMirror pre code')).toHaveText('- [x] Done\n- [ ] Next')
  await markdown.click()
  await expect(body).toHaveValue(example)
})

test('keeps insertion positions around adjacent visual Markdown blocks', async ({ page }) => {
  await page.goto('/publish?lang=en')
  const markdown = page.getByRole('radio', { name: 'Markdown', exact: true })
  const visual = page.getByRole('radio', { name: 'Editor', exact: true })
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const diagram = '```mermaid\nflowchart TD\n  A --> B\n```'
  const formula = '$$\nx^2\n$$'

  await markdown.click()
  await source.fill(`${diagram}\n\n${formula}`)
  await visual.click()
  await expect(editor.locator(':scope > p')).toHaveCount(3)
  for (const [index, word] of ['Before', 'Between', 'After'].entries()) {
    const paragraph = editor.locator(':scope > p').nth(index)
    await paragraph.click()
    await page.keyboard.insertText(word)
    await expect(paragraph).toHaveText(word)
  }
  await expect(editor.locator('.gf-content-diagram-mermaid svg')).toBeVisible()
  const last = editor.locator(':scope > p').last()
  const svg = editor.locator('.gf-content-diagram-mermaid svg')
  const previousId = await svg.getAttribute('id')
  await page.evaluate(() => document.documentElement.style.setProperty('--primary', '#3355cc'))
  await expect(svg).not.toHaveAttribute('id', previousId!)
  await page.keyboard.insertText(' diagram')
  await expect(last).toHaveText('After diagram')
  await markdown.click()
  await expect(source).toHaveValue(`Before\n\n${diagram}\n\nBetween\n\n${formula}\n\nAfter diagram`)
})

test('Onebox opens a reply from its existing preview without a fetch', async ({ page }) => {
  const url = 'https://go.dev/doc/gc-guide'
  const payload = structuredClone(topicPage)
  const stream = payload.props.postStream
  stream.posts.push({ ...stream.posts[0], id: 62, postNo: 2, content: url,
    renderedContent: `<p data-onebox="1"><a data-onebox-source="${url}" class="onebox" href="/outbound"><span class="onebox-title">Saved reply</span></a></p>` })
  stream.afterPostNo = stream.total = stream.maxPostNo = payload.props.topic.maxPostNo = 2
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.route('**/api/forum/posts/window**', route => route.fulfill({ json: { code: 0, result: stream } }))
  let requests = 0
  await page.route('**/api/markdown-preview', route => {
    requests++
    return route.fulfill({ json: { code: 0, result: '' } })
  })
  await page.goto('/p/test/60?lang=en&localEditPost=62')
  await expect(page.locator('.ProseMirror .onebox-title')).toHaveText('Saved reply')
  await page.waitForTimeout(750)
  expect(requests).toBe(0)
})

test('Onebox reuses published cards on edit and only requests a new link once', async ({ page }) => {
  const old = 'https://go.dev/doc/gc-guide'
  const next = 'https://go.dev/doc/tutorial'
  const card = (url: string, title: string) => `<p data-onebox-source="${url}"><a class="onebox" data-onebox-inline="1" href="/outbound"><span class="onebox-title">${title}</span></a></p>`
  await page.route('**/__goose_page/publish*', route => route.fulfill({ json: {
    ...publishPage, props: { ...publishPage.props, topicId: 55, isEditing: true,
      topic: { ...publishPage.props.topic, postId: 13, title: 'Editing', content: old, oneboxHtml: card(old, 'Stored title') } },
  } }))
  const requests: unknown[] = []
  await page.route('**/api/markdown-preview', route => {
    requests.push(route.request().postDataJSON())
    return route.fulfill({ json: { code: 0, result: card(old, 'Stored title') + card(next, 'Fresh title') } })
  })
  await page.goto('/publish?id=55&lang=en')
  const visual = page.locator('.ProseMirror')
  await expect(visual.locator('.onebox-title')).toHaveText('Stored title')
  await visual.fill('See ' + old)
  await expect(visual.locator('.onebox-inline')).toHaveText('Stored title')
  await page.waitForTimeout(750)
  expect(requests).toHaveLength(0)
  const markdown = page.getByRole('radio', { name: 'Markdown', exact: true })
  const editor = page.getByRole('radio', { name: 'Editor', exact: true })
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await markdown.click()
  await source.fill(old + '\n\n' + next)
  await editor.click()
  await expect(visual.locator('.onebox-title')).toHaveText(['Stored title', 'Fresh title'])
  expect(requests).toEqual([expect.objectContaining({ editPostId: 13, cardsOnly: true })])
  await visual.fill('Plain text')
  await markdown.click()
  await source.fill(next + '\n\n' + old)
  await editor.click()
  await expect(visual.locator('.onebox-title')).toHaveText(['Fresh title', 'Stored title'])
  await page.waitForTimeout(750)
  expect(requests).toHaveLength(1)
})

test('Onebox debounces draft links and keeps the cover out of the source', async ({ page }, info) => {
  let requests = 0
  let fullRequests = 0
  const url = 'https://go.dev/doc/gc-guide'
  const image = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='
  const card = `<p data-onebox="1" data-onebox-source="${url}"><a class="onebox" href="/outbound?url=${encodeURIComponent(url)}"><img class="onebox-cover" alt="" src="${image}"><span class="onebox-content"><span class="onebox-host">go.dev</span><span class="onebox-title">Go guide</span><span class="onebox-description">Garbage collection in Go</span></span></a></p>`
  await page.route('**/api/markdown-preview', route => {
    const { cardsOnly } = route.request().postDataJSON()
    if (cardsOnly) requests++
    else fullRequests++
    return route.fulfill({ json: { code: 0, result: card } })
  })
  await page.goto('/publish?lang=en')
  const visual = page.locator('.ProseMirror')
  await visual.fill('https://go.dev/')
  await visual.fill(url)
  const draft = page.locator('[data-slot="onebox-preview"]')
  await expect(draft.locator('.onebox-title')).toHaveText('Go guide')
  await expect(draft.locator('img')).toBeVisible()
  expect(requests).toBe(1)
  await expect(visual.locator('a.onebox')).toBeVisible()
  await expect(visual.locator('.onebox-source')).toBeHidden()
  const dimensions = (el: Element) => [el, ...el.querySelectorAll('img, span')].map(node => [node.clientWidth, node.clientHeight])
  const editorSize = await visual.locator('a.onebox').evaluate(dimensions)
  await draft.screenshot({ path: `/tmp/onebox-draft-${info.project.name}.png` })
  await draft.getByRole('button', { name: 'Remove preview and keep link' }).click()
  await expect(visual.locator('a.onebox')).toHaveCount(0)
  await expect(visual.locator('a')).toHaveText(url)
  await page.keyboard.press('ControlOrMeta+z')
  await expect(visual.locator('a.onebox')).toBeVisible()
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  await expect(page.locator('[data-slot="markdown-composer-preview"] .onebox-cover')).toBeVisible()
  const full = page.locator('[data-slot="markdown-composer-preview"] a.onebox')
  expect(await full.evaluate(dimensions)).toEqual(editorSize)
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await expect(source).toHaveValue(url)
  await expect(draft).toHaveCount(0)
  await source.fill(url + '/different')
  await page.waitForTimeout(750)
  await expect(draft).toHaveCount(0)
  expect(requests).toBe(1)
  await source.fill(url)
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  await expect(full).toBeVisible()
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  await expect(draft).toBeVisible()
  await expect(visual).toBeFocused()
  await page.keyboard.press('ControlOrMeta+End')
  await page.keyboard.press('Enter')
  await page.keyboard.insertText('More text')
  await page.waitForTimeout(750)
  await expect(visual).toContainText('More text')
  await expect(draft).toBeVisible()
  expect(requests).toBe(1)
  expect(fullRequests).toBe(1)
  await visual.fill(url + '/new')
  await expect.poll(() => requests).toBe(2)
})

test('Onebox keeps consecutive cards in the document when editing and dismissing one', async ({ page }) => {
  const urls = ['https://go.dev/doc/gc-guide', 'https://go.dev/doc/tutorial']
  await page.route('**/api/markdown-preview', route => route.fulfill({ json: { code: 0, result:
    urls.map(url => `<p data-onebox="1" data-onebox-source="${url}"><a class="onebox" href="/outbound"><span class="onebox-title">${url}</span></a></p>`).join('') } }))
  await page.goto('/publish?lang=en')
  const visual = page.locator('.ProseMirror')
  const markdown = page.getByRole('radio', { name: 'Markdown', exact: true })
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await visual.fill(urls[0])
  await expect(visual.locator('.onebox')).toBeVisible()
  await page.keyboard.press('Enter')
  await page.keyboard.insertText('After')
  await markdown.click()
  await expect(source).toHaveValue(`${urls[0]}\n\nAfter`)
  await source.fill(`Before\n${urls.join('\n')}\nAfter`)
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const cards = visual.locator('.onebox')
  await expect(cards).toHaveCount(2)
  await visual.getByRole('button', { name: 'Remove preview and keep link' }).last().click()
  await expect(cards).toHaveCount(1)
  await markdown.click()
  await expect(source).toHaveValue(`Before\n${urls[0]}\n<${urls[1]}>\\\nAfter`)
})

for (const surface of ['publish', 'reply']) {
  test(`${surface} supports plain text paste without HTML conversion`, async ({ page }) => {
    await page.goto(surface === 'publish' ? '/publish?lang=en' : '/p/test/60?lang=en')
    if (surface === 'reply') await page.getByRole('button', { name: 'Reply to topic', exact: true }).click()
    const toggle = page.getByRole('button', { name: 'Paste as plain text' })
    const more = page.getByRole('button', { name: 'More tools' })
    const visual = page.locator('.ProseMirror')
    await visual.click()
    if (await more.isVisible()) await more.click()
    await toggle.click()
    const paste = (editor: Element) => {
      const clipboardData = new DataTransfer()
      clipboardData.setData('text/plain', 'a_b *literal*\nnext')
      clipboardData.setData('text/html', '<b>formatted</b>')
      return editor.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }))
    }
    await visual.evaluate(paste)
    await expect(visual).toContainText('a_b *literal*')
    await expect(visual).toContainText('next')
    await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
    const source = page.locator('textarea.markdown-composer-content')
    // Synthetic events cannot perform the native textarea insertion.
    expect(await source.evaluate(paste)).toBe(true)
    if (await more.isVisible()) await more.click()
    await toggle.click()
    await source.dispatchEvent('keydown', { key: 'V', shiftKey: true, ctrlKey: true })
    expect(await source.evaluate(paste)).toBe(true)
    expect(await source.evaluate(paste)).toBe(false)
    await expect(source).toHaveValue(/\*\*formatted\*\*/)
  })
}

test('Onebox displays titles in place and keeps authored links intact', async ({ page }) => {
  const url = 'https://go.dev/doc/gc-guide'
  const draft = `See ${url} here`
  await page.route('**/api/markdown-preview', route => route.fulfill({ json: { code: 0, result:
    `<p data-onebox="1" data-onebox-source="${url}"><a class="onebox-inline" href="/outbound">GC Guide</a></p>` } }))
  await page.goto('/publish?lang=en')
  const visual = page.locator('.ProseMirror')
  await visual.fill('See ')
  await visual.evaluate((editor, url) => {
    const clipboardData = new DataTransfer()
    clipboardData.setData('text/plain', url)
    clipboardData.setData('text/html', `<a href="${url}">${url}</a>`)
    editor.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }))
  }, url)
  await page.keyboard.insertText(' here')
  await expect(visual.locator('a.onebox-inline')).toHaveText('GC Guide')
  await expect(visual).toHaveText('See GC Guide here', { useInnerText: true })
  await page.keyboard.insertText('!')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await expect(source).toHaveValue(draft + '!')
  await source.fill(`<${url}> and ${url}`)
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  await expect(visual.locator('a.onebox-inline')).toHaveText('GC Guide')
  await expect(visual.locator('a').first()).toHaveText(url)
})

test('retries the published Markdown preview and keeps the source draft', async ({ page }) => {
  let attempts = 0
  await page.route('**/api/markdown-preview', async route => {
    expect(route.request().postDataJSON()).toEqual({ content: 'Draft heading', sourceVersion: 1 })
    if (++attempts === 1) {
      return route.fulfill({ status: 503, json: { code: 1, messageCode: 'common.operation.failed' } })
    }
    return route.fulfill({ json: { code: 0, result: '<h2 id="published-heading">Draft heading</h2>' } })
  })
  await page.goto('/publish?lang=en')
  const markdown = page.getByRole('radio', { name: 'Markdown', exact: true })
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await markdown.click()
  await source.fill('    Draft heading  ')
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  const preview = page.locator('[data-slot="markdown-composer-preview"]')
  await expect(preview.getByRole('alert')).toBeVisible()
  await preview.getByRole('button', { name: 'Retry' }).click()
  await expect(preview.locator('h2#published-heading')).toHaveText('Draft heading')
  await markdown.click()
  await expect(source).toHaveValue('    Draft heading  ')
})

test('previews and edits Mermaid diagrams in the visual editor', async ({ page }) => {
  await page.goto('/publish?lang=en')
  const insertDiagram = page.getByRole('button', { name: 'Insert or edit Mermaid diagram' })
  const dialog = page.getByRole('dialog', { name: 'Mermaid diagram' })
  const source = dialog.getByRole('textbox', { name: 'Mermaid source' })
  const sourceTab = dialog.getByRole('tab', { name: 'Mermaid source' })
  const previewTab = dialog.getByRole('tab', { name: 'Preview' })
  const preview = dialog.locator('[data-slot="mermaid-dialog-preview"]')
  const apply = dialog.getByRole('button', { name: 'Apply diagram' })
  const deleteDiagram = dialog.getByRole('button', { name: 'Delete diagram' })
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const chart = editor.locator('.mermaid-editor-block')
  const chartCard = chart.locator('.gf-content-diagram-mermaid')
  const chartToolbar = chart.locator('.mermaid-editor-toolbar')
  const editDiagram = chart.getByRole('button', { name: 'Edit diagram' })
  const deleteInline = chart.getByRole('button', { name: 'Delete diagram' })
  const modes = page.locator('[data-slot="markdown-composer-toolbar"] [data-slot="toggle-group"]')
  const editorMode = modes.getByRole('radio', { name: 'Editor', exact: true })
  const markdownMode = modes.getByRole('radio', { name: 'Markdown', exact: true })
  const previewMode = modes.getByRole('radio', { name: 'Preview', exact: true })

  await expect(modes.getByRole('radio')).toHaveCount(3)
  await expect(editorMode).toBeChecked()
  await expect(markdownMode).toHaveText('MD')

  await insertDiagram.click()
  await expect(dialog).toBeVisible()
  await expect(deleteDiagram).toHaveCount(0)
  if (await previewTab.isVisible()) await previewTab.click()
  await expect(preview.locator('svg')).toBeVisible()
  for (const [template, declaration, label] of [
    ['Sequence diagram', /^sequenceDiagram/, 'Request'],
    ['State diagram', /^stateDiagram-v2/, 'Working'],
    ['Gantt chart', /^gantt/, 'Delivery'],
  ] as const) {
    await dialog.getByRole('combobox', { name: 'Choose a template' }).click()
    await page.getByRole('option', { name: template, exact: true }).click()
    await expect(source).toHaveValue(declaration)
    if (await previewTab.isVisible()) await previewTab.click()
    await expect(preview.locator('svg')).toContainText(label)
  }
  if (await sourceTab.isVisible()) await sourceTab.click()
  await source.fill('not a diagram')
  if (await previewTab.isVisible()) await previewTab.click()
  await expect(preview.getByRole('alert')).toContainText('Check the Mermaid source.')
  await expect(apply).toBeDisabled()

  if (await sourceTab.isVisible()) await sourceTab.click()
  await source.fill('flowchart TD\n  A --> B[Done]')
  await apply.click()
  await expect(chart.locator('svg')).toContainText('Done')
  await expect(editor.locator('pre[data-params="mermaid"]')).toHaveCount(0)
  await expect(chartToolbar).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  await expect(chartToolbar).toHaveCSS('column-gap', '8px')
  const canHover = await page.evaluate(() => matchMedia('(hover: hover)').matches)
  if (canHover) {
    await page.mouse.move(0, 0)
    await expect(chartToolbar).toHaveCSS('opacity', '0')
    await chart.hover()
    await expect(chartToolbar).toHaveCSS('opacity', '1')
    await page.mouse.move(0, 0)
    await editDiagram.focus()
    await expect(chartToolbar).toHaveCSS('opacity', '1')
    await editDiagram.press('Enter')
  } else {
    await expect(chartToolbar).toHaveCSS('opacity', '1')
    await editDiagram.tap()
  }
  await expect(source).toHaveValue('flowchart TD\n  A --> B[Done]')
  await source.fill('flowchart TD\n  A --> B[Updated]')
  await apply.click()
  await expect(chart).toHaveCount(1)
  await expect(chart.locator('svg')).toContainText('Updated')
  await expect(editDiagram).toBeFocused()
  const cardStyle = await chartCard.evaluate(mermaidCardStyle)
  expect(cardStyle).toMatchObject({ border: expect.stringMatching(/^1px solid /), centered: true })

  const activeColor = await modes.evaluate(element => {
    const probe = document.createElement('span')
    probe.style.color = 'var(--color-primary)'
    element.append(probe)
    const color = getComputedStyle(probe).color
    probe.remove()
    return color
  })
  await expect(editorMode).toHaveCSS('background-color', activeColor)
  await markdownMode.click()
  await expect(markdownMode).toBeChecked()
  await expect(markdownMode).toHaveCSS('background-color', activeColor)
  const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await expect(body).toHaveValue('```mermaid\nflowchart TD\n  A --> B[Updated]\n```')
  await previewMode.click()
  await expect(previewMode).toBeChecked()
  await expect(previewMode).toHaveCSS('background-color', activeColor)
  const postPreview = page.locator('[data-slot="markdown-composer-preview"] [data-gf-enhanced="mermaid"]')
  await expect(postPreview).toContainText('Updated')
  expect(await postPreview.evaluate(mermaidCardStyle)).toEqual(cardStyle)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  await editorMode.click()
  await chart.hover()
  await editDiagram.click()
  await deleteDiagram.click()
  await expect(chart).toHaveCount(0)
  await editor.press('ControlOrMeta+z')
  await expect(chartCard.locator('svg')).toContainText('Updated')

  if (canHover) {
    await deleteInline.focus()
    await expect(chartToolbar).toHaveCSS('opacity', '1')
    await deleteInline.press('Enter')
  } else await deleteInline.tap()
  await expect(chart).toHaveCount(0)
  await expect(editor).toBeFocused()
  await editor.press('ControlOrMeta+z')
  await expect(chartCard.locator('svg')).toContainText('Updated')

  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = '<pre><code class="language-mermaid">flowchart TD\n  A --&gt; B[Updated]</code></pre>'
  await page.route('**/__goose_page/p/**', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  const published = page.locator('[data-slot="post-body"] .mermaid-topic-block')
  await expect(published.locator('svg')).toContainText('Updated')
  expect(await published.evaluate(mermaidCardStyle)).toMatchObject({
    border: cardStyle.border,
    borderRadius: cardStyle.borderRadius,
    background: cardStyle.background,
    centered: true,
  })
})

test('edits a Mermaid fence in Markdown without changing its surrounding content', async ({ page }) => {
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  const insertDiagram = page.getByRole('button', { name: 'Insert or edit Mermaid diagram' })
  const dialog = page.getByRole('dialog', { name: 'Mermaid diagram' })
  const source = dialog.getByRole('textbox', { name: 'Mermaid source' })
  await body.fill('Before\n\n> ~~~mermaid\n> flowchart TD\n>   A --> B\n> ~~~\n\nAfter')
  await body.evaluate((field: HTMLTextAreaElement) => {
    const position = field.value.indexOf('A --> B')
    field.setSelectionRange(position, position)
  })
  await insertDiagram.click()
  await expect(source).toHaveValue('flowchart TD\n  A --> B')
  await source.fill('flowchart TD\n  A --> B[Done]')
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(body).toHaveValue('Before\n\n> ~~~mermaid\n> flowchart TD\n>   A --> B\n> ~~~\n\nAfter')

  await insertDiagram.click()
  await source.fill('flowchart TD\n  A --> B[Updated]')
  await dialog.getByRole('button', { name: 'Apply diagram' }).click()
  const edited = 'Before\n\n> ~~~mermaid\n> flowchart TD\n>   A --> B[Updated]\n> ~~~\n\nAfter'
  await expect(body).toHaveValue(edited)

  await body.evaluate((field: HTMLTextAreaElement) => field.setSelectionRange(field.value.length, field.value.length))
  await insertDiagram.click()
  await dialog.getByRole('button', { name: 'Apply diagram' }).click()
  await expect(body).toHaveValue(`${edited}\n\n\`\`\`mermaid\nflowchart TD\n  A --> B\n\`\`\``)

  await body.evaluate((field: HTMLTextAreaElement) => {
    const position = field.value.indexOf('A --> B[Updated]')
    field.setSelectionRange(position, position)
  })
  await insertDiagram.click()
  await dialog.getByRole('button', { name: 'Delete diagram' }).click()
  await expect(body).toHaveValue('Before\n\nAfter\n\n```mermaid\nflowchart TD\n  A --> B\n```')

  await body.fill('```mermaid\nnot a diagram\n```\n\n```js\nconst value = 1\n```')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const chart = page.locator('.mermaid-editor-block')
  await expect(chart.getByRole('status')).toContainText('Check the Mermaid source.')
  await chart.hover()
  await chart.getByRole('button', { name: 'Edit diagram' }).click()
  await expect(source).toHaveValue('not a diagram')
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()

  const codeBlock = page.locator('.ProseMirror [data-slot="editor-code-block"]')
  await expect(codeBlock.getByRole('combobox', { name: 'Code language' })).toHaveValue('javascript')
  const code = codeBlock.locator('pre code')
  await expect(code).toHaveText('const value = 1')
  await code.click()
  await code.evaluate(element => window.getSelection()?.collapse(element, element.childNodes.length))
  await page.keyboard.insertText(';')
  await expect(code).toHaveText('const value = 1;')
})

for (const selection of ['click', 'keyboard'] as const) {
  test(`keeps the caret on the same line after ${selection} mention selection`, async ({ page }, testInfo) => {
    await page.route('**/api/mention-users**', route => route.fulfill({ json: { code: 0, result: [{ id: '12', username: 'alice' }] } }))
    await page.goto('/publish?lang=en')
    const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
    await editor.fill('Hello @ali')
    await editor.press('End')
    const option = page.getByRole('option', { name: '@alice', exact: true })
    await expect(option).toBeVisible()
    await expect.poll(async () => {
      const caret = await editor.evaluate(() => {
        const range = window.getSelection()!.getRangeAt(0).cloneRange()
        range.collapse(false)
        const rect = range.getBoundingClientRect()
        return {top: rect.top, bottom: rect.bottom}
      })
      const menu = (await page.getByRole('listbox').boundingBox())!
      return Math.min(Math.abs(menu.y - caret.bottom), Math.abs(menu.y + menu.height - caret.top))
    }).toBeLessThan(16)
    if (selection === 'click') await option.click()
    else await editor.press('Enter')
    const mention = editor.locator('[data-mention-user="12"]')
    await expect(mention).toHaveText('@alice')
    await expect(editor).toBeFocused()
    const separator = editor.locator('img.ProseMirror-separator')
    await expect(separator).toHaveCSS('display', 'inline')
    await expect(separator).toHaveCSS('margin-top', '0px')
    const mentionBox = await mention.boundingBox()
    const caretLine = await editor.evaluate(element => {
      const range = window.getSelection()?.getRangeAt(0)
      if (!range || !range.collapsed || !element.contains(range.startContainer)) return null
      const paragraph = element.querySelector('p')!
      const rect = paragraph.getBoundingClientRect()
      return { y: rect.y, height: rect.height, lineHeight: Number.parseFloat(getComputedStyle(paragraph).lineHeight) }
    })
    expect(caretLine).not.toBeNull()
    expect(mentionBox).not.toBeNull()
    expect(caretLine!.height).toBeLessThanOrEqual(caretLine!.lineHeight + 1)
    expect(mentionBox!.y).toBeLessThan(caretLine!.y + caretLine!.lineHeight)
    await page.screenshot({ path: testInfo.outputPath('mention-caret-before-typing.png'), fullPage: true })
    await editor.pressSequentially(' continues')
    await expect(editor).toHaveText('Hello @alice continues')
    await editor.press('Enter')
    await editor.pressSequentially('Next line')
    await expect(editor.locator('p')).toHaveCount(2)
    await expect(editor.locator('p').last()).toHaveText('Next line')
    await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
    await expect(page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here'))
      .toHaveValue('Hello [mention user="12"]@alice[/mention] continues\n\nNext line')
  })
}

for (const mode of ['login', 'register']) {
  test(`opens the language popover on the ${mode} form`, async ({ page }) => {
    await page.route('**/__goose_page/login**', route => route.fulfill({ json: {
      ...homePage, component: 'auth.login',
      props: { initialMode: mode, redirectUrl: '/', oauthProviders: [] }, url: '/login',
    } }))
    await page.goto('/login')
    await page.getByRole('button', { name: 'Switch language' }).click()
    const dialog = page.getByRole('dialog', { name: 'Switch language' })
    await expect(dialog.getByRole('button')).toHaveText(languageMenuLabels)
    await expect(dialog.getByRole('button', { name: 'English' })).toHaveAttribute('aria-pressed', 'true')
    await dialog.getByRole('button', { name: '日本語' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.locator('html')).toHaveAttribute('lang', 'ja')
  })
}

test('completes the second-factor challenge with recoverable feedback', async ({ page }, testInfo) => {
  await page.route('**/__goose_page/login**', route => route.fulfill({ json: {
    ...homePage,
    component: 'auth.login',
    props: { initialMode: 'login', redirectUrl: '/', oauthProviders: [] },
    url: '/login?mfa=1&lang=en',
  } }))
  let attempts = 0
  await page.route('**/api/mfa/login', async route => {
    attempts++
    const input = route.request().postDataJSON() as { code: string }
    expect(input.code).toBe(attempts === 1 ? '000000' : '123456')
    await route.fulfill({ json: attempts === 1
      ? { code: 1, messageCode: 'mfa.invalid' }
      : { code: 0, result: { redirect: '/' } },
    })
  })
  await page.goto('/login?mfa=1&lang=en')
  await expect(page.getByRole('heading', { name: 'Two-factor authentication' })).toBeVisible()
  const code = page.getByLabel('Authenticator or recovery code')
  await code.fill('000000')
  await page.getByRole('button', { name: 'Verify', exact: true }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(code).toBeEnabled()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await testInfo.attach('second-factor-login', { body: await page.screenshot({ path: testInfo.outputPath('mfa-login.png') }), contentType: 'image/png' })
  expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()).violations).toEqual([])
  await code.fill('123456')
  await page.getByRole('button', { name: 'Verify', exact: true }).click()
  await expect(page).toHaveURL(/\/$/)
  expect(attempts).toBe(2)
})

test('shows MFA availability in its dedicated settings tab', async ({ page }, testInfo) => {
  await page.route('**/__goose_page/settings**', route => route.fulfill({ json: {
    ...homePage,
    component: 'settings.index',
    props: {
      user: {
        id: 7, username: 'alice', nickname: 'Alice', email: 'alice@example.test',
        locale: 'en', avatarUrl: '', profileCoverUrl: '', bio: '', signature: '',
        websiteName: '', website: '', prestige: 0, createdAt: '2026-01-01T00:00:00Z',
        externalInformation: {}, wornBadgeCode: '', badges: [], wearableBadges: [],
      },
      stats: {
        topicCount: 0, replyCount: 0, followerCount: 0, followingCount: 0,
        likeReceivedCount: 0, likeGivenCount: 0, collectionCount: 0, createdAt: '2026-01-01T00:00:00Z',
      },
      privacy: { showTopics: true, showActivity: true, showFollowing: true },
      tabs: [{ key: 'account', label: 'Account', url: '/settings?tab=account' }, { key: 'mfa', label: 'Two-factor authentication', url: '/settings?tab=mfa' }],
    },
    layout: { ...homePage.layout, viewer: { ...homePage.layout.viewer, id: 7, username: 'alice', isAuthenticated: true } },
    url: '/settings?tab=mfa&lang=en',
  } }))
  await page.route('**/api/mfa', route => route.fulfill({ json: {
    code: 0, result: { enabled: false, available: false, remainingCodes: 0 },
  } }))
  await page.goto('/settings?tab=mfa&lang=en')
  await expect(page.getByRole('heading', { name: 'Two-factor authentication' })).toBeVisible()
  await expect(page.getByText('Two-factor authentication is unavailable. Contact the administrator.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Set up authenticator' })).toHaveCount(0)
  await expect(page.getByRole('tab', { name: 'Two-factor authentication' })).toHaveAttribute('aria-selected', 'true')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await testInfo.attach('flat-mfa-settings', { body: await page.screenshot({ path: testInfo.outputPath('mfa-settings.png'), fullPage: true }), contentType: 'image/png' })
  expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()).violations).toEqual([])
  await page.route('**/api/mfa', route => route.fulfill({ json: {
    code: 0, result: { enabled: false, available: true, remainingCodes: 0 },
  } }))
  await page.route('**/api/mfa/begin', route => route.fulfill({ json: {
    code: 0, result: { secret: 'JBSWY3DPEHPK3PXP', uri: 'otpauth://totp/GooseForum:alice?secret=JBSWY3DPEHPK3PXP&issuer=GooseForum' },
  } }))
  await page.reload()
  await page.getByLabel('Account password', { exact: true }).fill('password123')
  await page.getByRole('button', { name: 'Set up authenticator' }).click()
  const qr = page.getByRole('img', { name: 'Authenticator setup QR code' })
  await expect(qr).toBeVisible()
  await expect(page.getByLabel('Account password', { exact: true })).toHaveCount(0)
  expect(await qr.locator('path').count()).toBeGreaterThan(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await testInfo.attach('mfa-qr-setup', { body: await page.screenshot({ path: testInfo.outputPath('mfa-qr-setup.png'), fullPage: true }), contentType: 'image/png' })
  await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'gf-dark'))
  await expect(qr).toHaveCSS('background-color', 'rgb(255, 255, 255)')
  await testInfo.attach('mfa-qr-dark', { body: await page.screenshot({ path: testInfo.outputPath('mfa-qr-dark.png'), fullPage: true }), contentType: 'image/png' })
})

test('announcement restores browser preferences without playing an entry animation', async ({ page }) => {
  let publishedAt = '2026-10-03T09:00:00Z'
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...homePage,
    props: { ...homePage.props, announcement: {
      enabled: true, html: '<p>Persistent notice</p>', publishedAt,
    } },
  } }))
  await page.goto('/?lang=en')
  const content = page.locator('.goose-announcement-content')
  await expect(content).toHaveCSS('animation-name', 'none')
  await page.getByRole('button', { name: 'Collapse announcement' }).click()
  await expect(page.getByText('Persistent notice')).not.toBeVisible()
  await page.reload()
  await expect(page.getByRole('button', { name: 'Expand announcement' })).toBeVisible()
  await expect(page.getByText('Persistent notice')).not.toBeVisible()
  await page.getByRole('button', { name: 'Expand announcement' }).click()
  await expect(page.getByText('Persistent notice')).toBeVisible()
  await expect(content).toHaveCSS('animation-name', 'none')
  await page.reload()
  await expect(page.getByText('Persistent notice')).toBeVisible()
  await expect(content).toHaveCSS('animation-name', 'none')
  await page.getByRole('button', { name: 'Collapse announcement' }).click()
  await expect(page.getByText('Persistent notice')).not.toBeVisible()
  publishedAt = '2026-10-03T10:00:00Z'
  await page.reload()
  await expect(page.getByText('Persistent notice')).toBeVisible()
  await expect(content).toHaveCSS('animation-name', 'none')
})

test('restoring the reply window never reveals an exiting bubble when its animation is released', async ({ page }) => {
  await page.addInitScript(() => {
    const testWindow = window as Window & { exitOpacities?: number[] }
    testWindow.exitOpacities = []
    const animate = Element.prototype.animate
    Element.prototype.animate = function (...args) {
      const animation = animate.apply(this, args)
      if (this instanceof HTMLElement && this.classList.contains('goose-composer-surface')) {
        const node = this
        const cancel = animation.cancel.bind(animation)
        animation.cancel = () => {
          const finishedExit = node.isConnected && node.dataset.state === 'closed' && animation.playState === 'finished'
          cancel()
          if (finishedExit) testWindow.exitOpacities!.push(Number(getComputedStyle(node).opacity))
        }
      }
      return animation
    }
  })
  await page.goto('/p/test/60?lang=en')
  await page.getByRole('button', { name: 'Reply to topic', exact: true }).click()
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  for (let i = 0; i < 3; i++) {
    await panel.locator('header').getByRole('button', { name: 'Minimize' }).click()
    const bubble = page.locator('.goose-composer-surface[data-state="open"]')
    await bubble.getByRole('button', { name: 'Restore window', exact: true }).click()
    await expect(panel).toBeVisible()
    await expect(page.locator('.goose-composer-surface[data-state="closed"]')).toHaveCount(0)
  }
  const samples = await page.evaluate(() => (window as Window & { exitOpacities: number[] }).exitOpacities)
  expect(samples.length).toBeGreaterThanOrEqual(3)
  expect(samples.every(opacity => opacity === 0)).toBe(true)
})

test('uses shared Markdown presentation in announcement editing and preview', async ({ page }) => {
  const diagram = 'flowchart TD\n  A --> B[Original]'
  const content = [
    '| Key | Value |', '| --- | ---: |', '| A | 10 |', '',
    '$$','x^2', '$$', '', '```mermaid', diagram, '```', '',
    '[custom]', 'Leave this as text.', '[/custom]',
  ].join('\n')
  await page.route('**/api/admin/announcement', route => route.fulfill({
    json: { code: 0, result: { enabled: true, content } },
  }))
  await page.goto('/admin/settings/announcement?lang=en')
  const editor = page.getByRole('textbox', { name: 'Edit the announcement directly' })
  const chart = editor.locator('.gf-content-diagram-mermaid')
  await expect(chart.locator('svg')).toContainText('Original')
  await expect(editor.locator('math')).toBeVisible()
  await expect(editor.locator('.gf-table-scroll td').last()).toHaveCSS('text-align', 'right')
  await expect(editor.getByText('[custom]', { exact: false })).toBeVisible()

  const edit = editor.locator('.mermaid-editor-toolbar').getByRole('button', { name: 'Markdown' })
  if (await page.evaluate(() => matchMedia('(hover: hover)').matches)) await edit.focus()
  await edit.click()
  const dialog = page.getByRole('dialog', { name: 'Markdown' })
  await dialog.getByRole('textbox', { name: 'Markdown' }).fill(diagram.replace('Original', 'Updated'))
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(chart.locator('svg')).toContainText('Updated')
  const appearance = await chart.evaluate(mermaidCardStyle)

  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  const preview = page.locator('[data-slot="announcement-markdown-preview"]')
  await expect(preview.locator('svg')).toContainText('Updated')
  expect(await preview.locator('.gf-content-diagram-mermaid').evaluate(mermaidCardStyle)).toEqual(appearance)
  await expect(preview.locator('math')).toBeVisible()
  await expect(preview.locator('.gf-table-scroll td').last()).toHaveCSS('text-align', 'right')

  await page.getByRole('radio', { name: 'Visual', exact: true }).click()
  await editor.press('ControlOrMeta+z')
  await expect(chart.locator('svg')).toContainText('Original')

  await page.route(url => url.pathname === '/__goose_page/', route => route.fulfill({ json: {
    ...homePage, props: { ...homePage.props, announcement: {
      enabled: true, html: '', publishedAt: 1, items: [{
        id: 'diagram', title: 'Diagrams', html: [
          '<table><thead><tr><th>Key</th><th align="right">Value</th></tr></thead><tbody><tr><td>A</td><td align="right">10</td></tr></tbody></table>',
          '<div data-math="block" data-math-source="x^2">$$x^2$$</div>',
          '<pre><code class="language-mermaid">flowchart TD\n  A --&gt; B[Updated]</code></pre>',
        ].join(''),
      }],
    } },
  } }))
  await page.goto('/?lang=en')
  const published = page.locator('[data-content-variant="announcement"]')
  await expect(published.locator('.gf-content-diagram-mermaid svg')).toContainText('Updated')
  await expect(published.locator('math')).toBeVisible()
  await expect(published.locator('.gf-table-scroll td').last()).toHaveCSS('text-align', 'right')
})

test('keeps Markdown styles in the active layout when opening admin from the home announcement', async ({ page, isMobile }) => {
  const adminPath = '/admin/settings/announcement'
  await page.route(url => url.pathname === '/__goose_page/', route => route.fulfill({ json: {
    ...homePage,
    props: { ...homePage.props, announcement: {
      enabled: true, publishedAt: 1, html: '<p>Published notice</p>',
    } },
    layout: { ...homePage.layout, viewer: adminPage.layout.viewer, sidebar: {
      ...homePage.layout.sidebar,
      groups: [{ key: 'staff', title: 'Staff', items: [{ key: 'announcement-admin', label: 'Manage announcements', url: adminPath }] }],
    } },
  } }))
  await page.goto('/?lang=en')
  await expect(page.getByText('Published notice')).toBeVisible()
  const initialDocument = await page.evaluateHandle(() => document)
  if (isMobile) await page.getByRole('button', { name: 'Open menu', exact: true }).click()
  const sidebar = isMobile ? page.getByRole('dialog') : page.locator('#goose-desktop-sidebar')
  await sidebar.getByRole('link', { name: 'Manage announcements' }).click()

  await expect(page).toHaveURL(new RegExp(`${adminPath}$`))
  const editor = page.getByRole('textbox', { name: 'Edit the announcement directly' })
  await expect(editor).toBeVisible()
  expect(await page.evaluate(original => document === original, initialDocument)).toBe(true)
  await expect(editor).toHaveCSS('line-height', '24px')
  const markdownSheets = () => page.evaluate(() => Array.from(document.styleSheets)
    .filter(sheet => Array.from(sheet.cssRules).some(rule => rule.cssText.includes('.typeset-announcement {')))
    .map(sheet => (sheet.ownerNode as HTMLElement).id))
  expect(await markdownSheets()).toEqual(['goose-layout-style'])

  await page.goBack()
  await expect(page.getByText('Published notice')).toBeVisible()
  expect(await markdownSheets()).toEqual(['goose-layout-style'])
})

test('keeps new announcements visible in a long list and shows plain labels', async ({ page }) => {
  const items = Array.from({ length: 20 }, (_, index) => ({
    id: String(index + 1), title: '', content: `- [x] Notice ${index + 1}`, enabled: true,
  }))
  await page.route('**/api/admin/announcement', route => route.fulfill({ json: {
    code: 0, result: { enabled: true, content: '', items },
  } }))
  await page.goto('/admin/settings/announcement?lang=en')
  const list = page.getByRole('region', { name: 'Announcements', exact: true })
  const selected = list.getByRole('button', { pressed: true })
  await expect(selected).toHaveText('Notice 1')
  await list.getByRole('button', { name: 'Add', exact: true }).click()
  const longTitle = 'A long announcement title '.repeat(8).trim()
  await page.getByRole('textbox', { name: 'Announcement title' }).fill(longTitle)
  await expect(selected).toHaveText(longTitle)
  await expect(selected).toBeInViewport({ ratio: 1 })
  await expect(selected).toHaveCSS('white-space', 'nowrap')
  await expect(selected).toHaveCSS('text-overflow', 'ellipsis')
})

test('manages ordered announcements with visual editing and preserves drafts across modes', async ({ page }, testInfo) => {
  await page.route('**/api/admin/announcement', route => route.fulfill({ json: { code: 0, result: {
    enabled: true, content: '', items: [
      { id: 'a', title: 'First notice', content: 'First body', enabled: true },
      { id: 'b', title: 'Second notice', content: 'Second body', enabled: true },
    ],
  } } }))
  await page.goto('/admin/settings/announcement?lang=en')
  const visual = page.getByRole('textbox', { name: 'Edit the announcement directly' })
  await expect(visual).toHaveText('First body')
  await visual.fill('Updated first body')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await expect(page.getByRole('textbox', { name: 'Announcement content' })).toHaveValue('Updated first body')
  await page.getByRole('radio', { name: 'Visual', exact: true }).click()
  await expect(visual).toHaveText('Updated first body')
  const list = page.getByRole('region', { name: 'Announcements', exact: true })
  await list.getByRole('button', { name: 'Actions 1' }).click()
  await expect(page.getByRole('menuitem', { name: 'Move up' })).toBeDisabled()
  await page.getByRole('menuitem', { name: 'Move down' }).click()
  await expect(list.getByRole('button', { name: /1\. Second notice/ })).toBeVisible()
  await expect(list.getByRole('button', { name: '2. First notice' })).toHaveAttribute('aria-pressed', 'true')
  await expect(visual).toHaveText('Updated first body')
  await list.getByRole('button', { name: 'Add', exact: true }).click()
  await page.getByRole('textbox', { name: 'Announcement title' }).fill('Third notice')
  await visual.fill('Third body')
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  await expect(page.locator('[data-slot="announcement-markdown-preview"]')).toHaveText('Third body')
  const save = page.waitForRequest(request => request.url().includes('/api/admin/save-announcement'))
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  const items = (await save).postDataJSON().settings.items
  expect(items.map((item: { title: string }) => item.title)).toEqual(['Second notice', 'First notice', 'Third notice'])
  expect(items[1].content).toBe('Updated first body')
  expect(items[2].content).toBe('Third body')
  expect(new Set(items.map((item: { id: string }) => item.id)).size).toBe(3)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await testInfo.attach('admin-multiple-announcements', {
    body: await page.screenshot({ path: testInfo.outputPath('admin-multiple-announcements.png'), fullPage: true }), contentType: 'image/png',
  })
})

test('shows one announcement at a time in order and reopens the panel after a total update', async ({ page }, testInfo) => {
  let publishedAt = Date.parse('2026-10-03T10:00:00Z')
  const requests: string[] = []
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...homePage, props: { ...homePage.props, announcement: {
      enabled: true, html: '', publishedAt, items: [
        { id: 'b', title: 'Second notice', html: '<p>Second body</p>' },
        { id: 'a', title: 'First notice', html: '<p>First body</p>' + '<p>Long announcement paragraph.</p>'.repeat(8) },
      ],
    } },
  } }))
  page.on('request', request => { if (/\/(__goose_page|api)\//.test(request.url())) requests.push(request.url()) })
  await page.goto('/?lang=en')
  const announcement = page.getByRole('complementary', { name: 'Announcement', exact: true })
  await expect(announcement.getByText('Second body')).toBeVisible()
  await expect(announcement.getByText('First body')).toHaveCount(0)
  const count = requests.length
  const before = await announcement.boundingBox()
  const arrow = announcement.getByRole('button', { name: /^(Collapse|Expand) announcement$/ }).locator('svg')
  const arrowBefore = await arrow.boundingBox()
  const selectors = await announcement.getByLabel('Choose announcement').boundingBox()
  expect(selectors!.x + selectors!.width).toBeLessThanOrEqual(arrowBefore!.x)
  await announcement.getByRole('button', { name: 'Announcement 2: First notice' }).click()
  await expect(announcement.getByText('First body')).toBeVisible()
  await expect(announcement.getByText('Second body')).toHaveCount(0)
  expect((await announcement.boundingBox())!.height).toBeGreaterThan(before!.height)
  const body = announcement.locator('[data-content-variant="announcement"]')
  expect(await body.evaluate(element => {
    const container = element.parentElement!
    return container.scrollHeight <= container.clientHeight
  })).toBe(true)
  expect(requests).toHaveLength(count)
  await arrow.click()
  expect((await arrow.boundingBox())!.x).toBe(arrowBefore!.x)
  await page.reload()
  await expect(announcement.getByRole('button', { name: 'Expand announcement' })).toBeVisible()
  publishedAt += 1
  await page.reload()
  await expect(announcement.getByText('Second body')).toBeVisible()
  await expect(page.locator('.goose-announcement-content')).toHaveCSS('animation-name', 'none')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await testInfo.attach('home-multiple-announcements', {
    body: await page.screenshot({ path: testInfo.outputPath('home-multiple-announcements.png'), fullPage: false }), contentType: 'image/png',
  })
})

test('admin uses the forum header for navigation, preferences and search', async ({ page, isMobile }, testInfo) => {
  await page.route('**/__goose_page/admin*', route => route.fulfill({ json: {
    ...adminPage, layout: { ...adminPage.layout, header: [
      ...systemHeaderLinks, { key: 'custom', label: 'Community', url: '/community' },
    ] },
  } }))
  await page.route('**/__goose_page/search?*', route => route.fulfill({ json: {
    ...homePage, component: 'search.index', url: '/search?q=GooseForum',
    props: { query: 'GooseForum', sort: 'relevance', topics: [], matches: {}, total: 0, totalPages: 0, pagination: homePage.props.pagination },
  } }))
  await page.goto('/admin?lang=en')
  const header = page.getByRole('banner')
  await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toHaveCount(1)
  await expect(header.getByRole('link', { name: 'Open site' })).toHaveAttribute('href', '/')
  const toggle = header.getByRole('button', { name: isMobile ? 'Open menu' : /Collapse sidebar|Expand sidebar/ })
  await expect(toggle.locator('svg')).toHaveClass(/lucide-menu/)
  await expect(page.getByRole('navigation', { name: 'Header navigation' }).getByText('Community')).toBeVisible({ visible: !isMobile })
  await page.screenshot({ path: testInfo.outputPath('shared-admin-header.png') })
  await toggle.click()
  if (isMobile) {
    const drawer = page.getByRole('dialog')
    await expect(drawer.getByRole('link', { name: 'Users', exact: true })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(drawer).toBeHidden()
  } else {
    await expect(page.locator('.goose-shell-grid[data-sidebar-collapsed="true"]')).toBeAttached()
    await toggle.click()
    await expect(page.locator('.goose-shell-grid[data-sidebar-collapsed="false"]')).toBeAttached()
  }
  await header.getByRole('button', { name: 'Choose theme' }).press('Enter')
  await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'gf-dark')
  await header.getByRole('button', { name: 'Switch language' }).press('Enter')
  await expect(page.getByRole('menuitemradio')).toHaveText(languageMenuLabels)
  await page.getByRole('menuitemradio', { name: 'Italiano' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'it')
  await header.getByRole('button', { name: 'Cambia lingua' }).press('Enter')
  await page.getByRole('menuitemradio', { name: 'English' }).click()
  await header.getByRole('button', { name: 'admin', exact: true }).press('Enter')
  await expect(page.getByRole('menuitem', { name: 'My profile' })).toHaveAttribute('href', '/u/1')
  await page.keyboard.press('Escape')
  await header.getByRole('button', { name: 'Open search' }).click()
  const search = page.getByRole('searchbox', { name: 'Search topics…' })
  await expect(search).toBeFocused()
  await search.fill('GooseForum')
  await search.press('Enter')
  await expect(page).toHaveURL(/\/search\?q=GooseForum$/)
  await expect(page.getByRole('heading', { name: 'Search', exact: true })).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toBeVisible()
})

for (const [locale, menu, label, heading] of [
  ['it', 'Apri menu', 'Inviti', 'Codici di invito'],
  ['fr', 'Ouvrir le menu', 'Invitations', 'Codes d’invitation'],
] as const) {
  test(`keeps the ${locale} invitation menu entry on one line`, async ({ page, isMobile }) => {
    const path = '/admin/registration-invitations'
    await page.addInitScript(language => {
      Object.defineProperty(navigator, 'languages', { get: () => [language] })
    }, locale)
    await page.route('**/__goose_page/admin**', route => route.fulfill({ json: {
      ...adminPage, url: new URL(route.request().url()).pathname,
    } }))
    await page.route('**/api/admin/registration-invitations**', route => route.fulfill({
      json: { code: 0, result: { list: [], total: 0 } },
    }))
    await page.goto('/admin')
    if (isMobile) await page.getByRole('button', { name: menu, exact: true }).click()
    const navigation = isMobile ? page.getByRole('dialog') : page.locator('#goose-desktop-sidebar')
    const link = navigation.locator(`a[href="${path}"]`)
    const title = link.locator('span')
    await expect(title).toBeVisible()
    const bounds = await title.evaluate(element => {
      const range = document.createRange()
      range.selectNodeContents(element)
      return {
        lines: range.getClientRects().length,
        fits: range.getBoundingClientRect().right <= element.closest('a')!.getBoundingClientRect().right,
      }
    })
    expect(bounds).toEqual({ lines: 1, fits: true })
    await expect(link).toHaveAccessibleName(label)
    await link.click()
    await expect(page.getByRole('heading', { name: heading, exact: true })).toBeVisible()
  })
}

test('header search opens a popover and submits a keyword', async ({ page, isMobile }) => {
  const queries: string[] = []
  await page.route('**/__goose_page/?*', route => route.fulfill({ json: {
    ...homePage,
    layout: {
      ...homePage.layout,
      header: Array.from({ length: 8 }, (_, index) => ({
        key: `custom-${index}`, label: `Custom menu ${index}`, url: `/custom/${index}`,
      })),
    },
  } }))
  await page.route('**/__goose_page/search?*', route => {
    const search = new URL(route.request().url()).search
    const query = new URLSearchParams(search).get('q') ?? ''
    queries.push(query)
    return route.fulfill({ json: {
      ...homePage,
      component: 'search.index',
      props: {
        query,
        sort: 'relevance',
        topics: [],
        matches: {},
        total: 0,
        totalPages: 0,
        pagination: { page: 1, nextPage: 0, hasNext: false, nextUrl: '' },
      },
      url: `/search${search}`,
    } })
  })

  await page.goto('/?lang=en')
  const header = page.locator('header').first()
  const trigger = header.getByRole('button', { name: 'Open search' })
  const popover = page.getByRole('dialog', { name: 'Search', exact: true })
  const form = popover.getByRole('search')
  const input = form.getByRole('searchbox', { name: 'Search topics…' })
  await expect(trigger).toBeVisible()
  const triggerBox = await trigger.boundingBox()

  await trigger.click()
  await expect(input).toBeFocused()
  await expect(trigger).toHaveAttribute('aria-expanded', 'true')
  await expect(popover).toHaveAttribute('data-side', 'bottom')
  expect(await trigger.boundingBox()).toEqual(triggerBox)
  expect((await input.boundingBox())!.width).toBeGreaterThan(triggerBox!.width * 3)
  await expect(form).toHaveCSS('border-right-width', '1px')
  if (!isMobile) {
    const submit = form.getByRole('button', { name: 'Search', exact: true })
    const borderColor = await form.evaluate(element => getComputedStyle(element).borderRightColor)
    await submit.hover()
    await expect(form).toHaveCSS('border-right-color', borderColor)
    const [field, button] = await Promise.all([form.boundingBox(), submit.boundingBox()])
    expect(field!.x + field!.width - button!.x - button!.width).toBeGreaterThan(1)
  }
  expect(new URL(page.url()).pathname).toBe('/')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await input.fill('   ')
  await input.press('Enter')
  expect(queries).toEqual([])
  await input.press('Escape')
  await expect(trigger).toBeFocused()
  await expect(form).toHaveCount(0)

  await trigger.click()
  await page.getByText('No topics yet', { exact: true }).click()
  await expect(form).toHaveCount(0)
  await trigger.click()
  await input.fill('  Goose & 中文  ')
  await input.press('Enter')
  await expect(page.getByRole('heading', { name: 'Search', exact: true })).toBeVisible()
  expect(new URL(page.url()).searchParams.get('q')).toBe('Goose & 中文')
  expect(queries).toEqual(['Goose & 中文'])
  await expect(form).toHaveCount(0)

  await trigger.click()
  await input.fill('another query')
  await form.getByRole('button', { name: 'Search', exact: true }).click()
  await expect(page).toHaveURL(url => url.searchParams.get('q') === 'another query')
  expect(queries).toEqual(['Goose & 中文', 'another query'])
})

test('shows category icons beneath a topic title and in the compact header', async ({ page, isMobile }) => {
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = '<p>A long readable topic.</p>'.repeat(80)
  await page.route('**/__goose_page/p/test/60?*', route => route.fulfill({ json: {
    ...payload,
    layout: { ...payload.layout, icons: {} },
    props: { ...payload.props, topic: { ...payload.props.topic, categories: [
      { id: 1, name: 'Coding', url: '/c/coding/1', color: '#8241d6', icon: 'lucide:code' },
      { id: 2, name: 'General', url: '/c/general/2', color: '#22c55e' },
    ] } },
  } }))
  await page.goto('/p/test/60?lang=en')

  const coding = page.getByRole('link', { name: 'Coding', exact: true })
  await expect(coding.locator('.lucide-code')).toBeVisible()
  await expect(coding).toHaveAttribute('href', '/c/coding/1')
  await expect(page.getByRole('link', { name: 'General', exact: true }).locator('span[style]'))
    .toHaveCSS('background-color', 'rgb(34, 197, 94)')
  if (!isMobile) {
    const rest = await coding.evaluate(element => getComputedStyle(element).backgroundColor)
    await coding.hover()
    await expect(coding).not.toHaveCSS('background-color', rest)
  }

  await page.evaluate(() => window.scrollTo(0, 800))
  const compactTitle = page.locator('header').first().getByRole('button', { name: /Topic detail.*Coding.*General/ })
  await expect(compactTitle.locator('.lucide-code')).toBeVisible()
  await expect(compactTitle.getByRole('link')).toHaveCount(0)
})

test('header search stays accessible from a compact topic header', async ({ page, isMobile }) => {
  if (isMobile) await page.setViewportSize({ width: 320, height: 760 })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = '<p>A long readable topic.</p>'.repeat(80)
  await page.route('**/__goose_page/p/test/60?*', route => route.fulfill({ json: payload }))
  await page.goto('/p/test/60?lang=en')
  await expect(page.getByRole('heading', { name: 'Topic detail', exact: true })).toBeVisible()
  await page.evaluate(() => window.scrollTo(0, 800))

  const header = page.locator('header').first()
  const compactTitle = header.getByRole('button', { name: 'Topic detail', exact: true })
  const trigger = header.getByRole('button', { name: 'Open search' })
  const popover = page.getByRole('dialog', { name: 'Search', exact: true })
  await expect(compactTitle).toBeVisible()
  await trigger.click()
  await expect(popover.getByRole('searchbox')).toBeFocused()
  const duration = await popover.evaluate(element => Number.parseFloat(getComputedStyle(element).animationDuration))
  expect(duration).toBeLessThanOrEqual(0.0001)
  await expect(compactTitle).toBeVisible()
  const bounds = (await popover.boundingBox())!
  expect(bounds.x).toBeGreaterThanOrEqual(0)
  expect(bounds.x + bounds.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await popover.getByRole('button', { name: 'Close search' }).click()
  await expect(trigger).toBeFocused()
  await expect(compactTitle).toBeVisible()
})

test('sidebar XML links open full documents', async ({ page }) => {
  const documents = [
    { name: 'RSS', path: '/rss.xml', body: '<rss version="2.0"><channel/></rss>' },
    { name: 'Site Map', path: '/sitemap.xml', body: '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"/>' },
  ]
  await page.route('**/__goose_page/**', route => route.fulfill({
    json: {
      ...homePage,
      layout: {
        ...homePage.layout,
        footer: { ...homePage.layout.footer, links: documents.map(({ name, path }) => ({ name, url: path })) },
      },
    },
  }))

  for (const { name, path, body } of documents) {
    await page.route(url => url.pathname === path, route => route.fulfill({ contentType: 'application/xml', body }))
    await page.goto('/?lang=en')
    const desktop = page.viewportSize()!.width >= 1024
    if (!desktop) await page.getByRole('button', { name: 'Open menu' }).click()
    const sidebar = desktop ? page.getByRole('complementary', { name: 'Sidebar' }) : page.getByRole('dialog')
    const [response] = await Promise.all([
      page.waitForResponse(response => new URL(response.url()).pathname === path),
      sidebar.getByRole('link', { name, exact: true }).click(),
    ])
    expect(response.request().isNavigationRequest()).toBe(true)
    expect(response.headers()['content-type']).toContain('application/xml')
    await expect(page).toHaveURL(url => url.pathname === path)
  }
})

test('site appearance expands in place and saves a searchable navigation icon', async ({ page }) => {
  const docs = { id: 'docs', enabled: true, type: 'link', label: 'Documentation', url: '/docs', i18nLabel: 'legacy.docs', icon: '' }
  let settings = { header: [], mainMenu: [], resources: [docs], sidebarGroups: [] }
  await page.route('**/api/admin/site-chrome*', route => route.fulfill({
    json: { code: 0, result: settings },
  }))
  await page.route('**/api/admin/save-site-chrome*', route => {
    settings = route.request().postDataJSON().settings
    return route.fulfill({ json: { code: 0 } })
  })
  await page.route(url => /^\/__goose_page\/?$/.test(url.pathname), route => route.fulfill({
    json: {
      ...homePage,
      layout: {
        ...homePage.layout,
        sidebar: {
          ...homePage.layout.sidebar,
          resources: settings.resources.map(item => ({ key: item.id, label: item.label, url: item.url, icon: item.icon })),
        },
      },
    },
  }))

  await page.goto('/admin/settings/site-chrome?lang=en')
  const preview = page.locator('aside').filter({ has: page.getByRole('button', { name: /^(More|Show less)$/ }) })
  const documentation = preview.getByText('Documentation', { exact: true })
  await expect(documentation).toBeHidden()
  await preview.getByRole('button', { name: 'More', exact: true }).click()
  const less = preview.getByRole('button', { name: 'Show less', exact: true })
  await expect(less).toHaveAttribute('aria-expanded', 'true')
  const row = documentation.locator('..')
  await expect(row.locator('.lucide-link')).toBeVisible()
  await row.getByRole('button', { name: 'Edit', exact: true }).click()

  const editor = page.getByRole('dialog', { name: 'Edit', exact: true })
  const iconTrigger = editor.getByRole('button', { name: 'Icon', exact: true })
  const iconPicker = page.getByRole('dialog', { name: 'Icon', exact: true })
  await expect(editor.getByText('i18n key', { exact: true })).toBeHidden()
  await iconTrigger.click()
  const search = iconPicker.getByRole('searchbox', { name: 'Search icons…' })
  await expect(search).toBeFocused()
  await search.press('Escape')
  await expect(iconPicker).toBeHidden()
  await expect(iconTrigger).toBeFocused()
  await iconTrigger.click()
  await search.fill('book open')
  await iconPicker.getByRole('button', { name: 'book-open', exact: true }).click()
  await expect(iconPicker).toBeHidden()
  await editor.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(row.locator('.lucide-book-open')).toBeVisible()
  await less.click()
  await expect(documentation).toBeHidden()

  const saved = page.waitForResponse('**/api/admin/save-site-chrome*')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await saved
  expect(settings.resources[0].icon).toBe('book-open')
  expect(settings.resources[0].i18nLabel).toBe('')
  await page.reload()
  await preview.getByRole('button', { name: 'More', exact: true }).click()
  await expect(row.locator('.lucide-book-open')).toBeVisible()

  await page.goto('/?lang=en')
  const desktop = page.viewportSize()!.width >= 1024
  if (!desktop) {
    await page.getByRole('button', { name: 'Open menu', exact: true }).click()
  }
  const publicSidebar = desktop ? page.getByRole('complementary', { name: 'Sidebar' }) : page.getByRole('dialog')
  const publicMore = publicSidebar.getByRole('button', { name: 'More', exact: true })
  await expect(publicMore).toBeVisible()
  const publicIcon = publicSidebar.locator('a[href="/docs"] .lucide-book-open')
  await expect(publicIcon).toHaveCount(0)
  await publicMore.click()
  await expect(publicIcon).toBeVisible()
  await publicSidebar.getByRole('button', { name: 'Show less', exact: true }).click()
  await expect(publicIcon).toHaveCount(1)
})

test('category deletion confirms the selected category before sending a request', async ({ page, isMobile }) => {
  const category = { id: 7, category: 'Coding', slug: 'coding' }
  const deleted: number[] = []
  await page.route('**/api/admin/category-list*', route => route.fulfill({ json: { code: 0, result: deleted.length ? [] : [category] } }))
  await page.route('**/api/admin/global-moderator-list*', route => route.fulfill({ json: { code: 0, result: [] } }))
  await page.route('**/api/admin/access-control/overview*', route => route.fulfill({ json: { code: 0, result: { groups: [], categories: [] } } }))
  await page.route('**/api/admin/category-delete', route => {
    deleted.push(route.request().postDataJSON().id)
    return route.fulfill({ json: { code: 0, result: true } })
  })
  await page.goto('/admin/categories?lang=en')
  const trigger = page.getByRole('button', { name: isMobile ? 'Delete' : 'Delete · Coding', exact: true })
  const dialog = page.getByRole('dialog', { name: 'Delete this category?' })
  await trigger.click()
  await expect(dialog).toHaveAccessibleDescription('Coding')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  expect(deleted).toEqual([])
  await trigger.click()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(trigger).toBeHidden()
  expect(deleted).toEqual([7])
})

test('category editor reuses the searchable icon picker and preserves legacy icons until changed', async ({ page, isMobile }) => {
  let category = { id: 1, category: 'Coding', categoryType: 0, autoCloseDays: 0, desc: '', slug: 'coding', sort: 0, icon: '💻', color: '#41d641' }
  const categoryUrl = '/c/coding/1'
  const publicCategory = () => ({
    id: category.id, name: category.category, description: category.desc, icon: category.icon,
    color: category.color, url: categoryUrl,
  })
  const categoryLayout = (activeKey: string) => ({
    ...homePage.layout,
    sidebar: {
      ...homePage.layout.sidebar,
      activeKey,
      categories: [
        { id: category.id, label: category.category, color: category.color, url: categoryUrl, icon: category.icon },
        { id: 2, label: 'General', color: '#8241d6', url: '/c/general/2' },
      ],
    },
  })
  await page.route('**/api/admin/category-list*', route => route.fulfill({ json: { code: 0, result: [category] } }))
  await page.route('**/api/admin/global-moderator-list*', route => route.fulfill({ json: { code: 0, result: [] } }))
  await page.route('**/api/admin/access-control/overview*', route => route.fulfill({ json: { code: 0, result: { groups: [], categories: [] } } }))
  await page.route('**/api/admin/category-save*', route => {
    category = route.request().postDataJSON()
    return route.fulfill({ json: { code: 0, result: true } })
  })
  await page.route('**/__goose_page/categories*', route => route.fulfill({
    json: {
      ...homePage,
      component: 'categories.index',
      layout: categoryLayout('categories'),
      url: '/categories',
      props: { total: 1, categories: [{ ...publicCategory(), topicCount: 0 }] },
    },
  }))
  await page.route('**/__goose_page/c/coding/1*', route => route.fulfill({
    json: {
      ...homePage,
      component: 'category.index',
      layout: categoryLayout('category_1'),
      url: categoryUrl,
      props: { category: publicCategory(), sort: 'latest', tabs: [], topics: [], pagination: homePage.props.pagination },
    },
  }))

  await page.goto('/admin/categories?lang=en')
  const editor = page.getByRole('dialog', { name: 'Edit', exact: true })
  async function editCategory() {
    if (isMobile) {
      await page.getByRole('button', { name: 'Edit', exact: true }).click()
    } else {
      await page.getByRole('button', { name: 'Edit · Coding', exact: true }).click()
    }
  }
  await editCategory()
  await expect(editor).toHaveAttribute('data-slot', 'dialog-content')
  const icon = editor.getByRole('button', { name: 'Icon', exact: true })
  await expect(icon).toContainText('💻')
  const days = editor.getByRole('spinbutton', { name: 'Auto-close (days)' })
  await expect(days).toHaveCount(0)
  await editor.getByLabel('Category type').click()
  await page.getByRole('option', {name:'Questions and answers'}).click()
  await expect(days).toHaveValue('0')
  await days.fill('3')
  const viewport = page.viewportSize()!
  await page.setViewportSize({ width: viewport.width, height: 480 })
  await expect(editor.getByRole('button', { name: 'Save', exact: true })).toBeInViewport({ ratio: 1 })
  const formScroll = await editor.locator('form').evaluate(form => ({
    vertical: form.scrollHeight > form.clientHeight,
    horizontal: form.scrollWidth > form.clientWidth,
  }))
  expect(formScroll.horizontal).toBe(false)
  if (isMobile) expect(formScroll.vertical).toBe(true)
  await page.setViewportSize(viewport)
  await editor.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(editor).toBeHidden()
  expect(category.icon).toBe('💻')
  expect(category.categoryType).toBe(1)
  expect(category.autoCloseDays).toBe(3)

  await editCategory()
  await expect(days).toHaveValue('3')
  await icon.click()
  const picker = page.getByRole('dialog', { name: 'Icon', exact: true })
  await picker.getByRole('button', { name: 'Default icon', exact: true }).click()
  await expect(icon).toContainText('Default icon')
  await expect(icon).not.toContainText('lucide:')
  await icon.click()
  await picker.getByRole('searchbox', { name: 'Search icons…' }).fill('book open')
  await expect(picker.getByRole('button', { name: 'Default icon', exact: true })).toHaveCount(0)
  await picker.getByRole('button', { name: 'book-open', exact: true }).click()
  await expect(icon.locator('.lucide-book-open')).toBeVisible()
  await editor.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(editor).toBeHidden()
  expect(category.icon).toBe('lucide:book-open')
  const row = page.locator(isMobile ? 'article' : 'tr').filter({ hasText: 'Coding', visible: true })
  await expect(row.locator('.lucide-book-open')).toBeVisible()

  await page.goto('/categories?lang=en')
  const directory = page.locator('[data-slot="goose-page-content"]')
  await expect(directory.getByRole('link', { name: /Coding/ }).locator('.lucide-book-open')).toBeVisible()
  if (isMobile) await page.getByRole('button', { name: 'Open menu', exact: true }).click()
  const sidebar = isMobile ? page.getByRole('dialog') : page.getByRole('complementary', { name: 'Sidebar' })
  const categoryLink = sidebar.getByRole('link', { name: 'Coding', exact: true })
  await expect(categoryLink.locator('.lucide-book-open')).toBeVisible()
  const alignment = await sidebar.evaluate((element, url) => {
    const iconRow = element.querySelector(`a[href="${url}"]`)!
    const dotRow = element.querySelector('a[href="/c/general/2"]')!
    const icon = iconRow.querySelector('svg')!.getBoundingClientRect()
    const dot = dotRow.querySelector('span[style*="background-color"]')!.getBoundingClientRect()
    return {
      iconCenter: icon.x + icon.width / 2,
      dotCenter: dot.x + dot.width / 2,
      iconLabel: iconRow.lastElementChild!.getBoundingClientRect().x,
      dotLabel: dotRow.lastElementChild!.getBoundingClientRect().x,
    }
  }, categoryUrl)
  expect(alignment.dotCenter).toBeCloseTo(alignment.iconCenter)
  expect(alignment.dotLabel).toBeCloseTo(alignment.iconLabel)
  await categoryLink.click()
  const heading = page.getByRole('heading', { name: 'Coding', level: 1 })
  await expect(heading.locator('..').locator('.lucide-book-open')).toBeVisible()
})

test('first sidebar render includes custom menu and category icons', async ({ page, isMobile }) => {
  const payload = {
    ...homePage,
    layout: {
      ...homePage.layout,
      icons: {
        'book-open': { name: 'book-open', size: 24, node: [['path', { d: 'M12 5v16', key: 'a' }]] },
        code: { name: 'code', size: 24, node: [['path', { d: 'm8 6-6 6 6 6', key: 'b' }]] },
      },
      sidebar: {
        ...homePage.layout.sidebar,
        groups: [{ key: 'guides', title: 'Guides', items: [{ key: 'docs', label: 'Docs', url: '/docs', icon: 'book-open' }] }],
        categories: [{ id: 2, label: 'Coding', url: '/c/coding/2', color: '#8241d6', icon: 'lucide:code' }],
      },
    },
  }
  await page.route(url => url.pathname === '/', async route => {
    const response = await route.fetch()
    const html = (await response.text()).replace('</head>', `<script id="goose-payload" type="application/json">${JSON.stringify(payload)}</script></head>`)
    await route.fulfill({ response, body: html })
  })
  const iconRequests: string[] = []
  page.on('request', request => {
    if (/navigation-icon-dynamic|lucide\.json/.test(request.url())) iconRequests.push(request.url())
  })
  await page.addInitScript(() => {
    const observer = new MutationObserver(() => {
      const sidebar = document.querySelector('#goose-desktop-sidebar')
      if (!sidebar) return
      const docs = sidebar.querySelector('a[href="/docs"]')
      const coding = sidebar.querySelector('a[href="/c/coding/2"]')
      document.documentElement.dataset.firstSidebarComplete = String(
        docs?.textContent === 'Docs' && !!docs.querySelector('.lucide-book-open')
        && coding?.textContent === 'Coding' && !!coding.querySelector('.lucide-code'),
      )
      observer.disconnect()
    })
    observer.observe(document, { childList: true, subtree: true })
  })
  await page.goto('/?lang=en')
  await expect(page.locator('html')).toHaveAttribute('data-first-sidebar-complete', 'true')
  if (isMobile) await page.getByRole('button', { name: 'Open menu', exact: true }).click()
  const sidebar = isMobile ? page.getByRole('dialog') : page.locator('#goose-desktop-sidebar')
  await expect(sidebar.getByRole('link', { name: 'Docs' }).locator('.lucide-book-open')).toBeVisible()
  await expect(sidebar.getByRole('link', { name: 'Coding' }).locator('.lucide-code')).toBeVisible()
  expect(iconRequests).toEqual([])
})

test('site avatars and custom navigation icons show fallbacks only when unavailable', async ({ page, isMobile }) => {
  let avatarUrl = '/delayed-avatar.webp'
  let releaseAvatar!: () => void
  let releaseIcon!: () => void
  const avatarReady = new Promise<void>(resolve => { releaseAvatar = resolve })
  const iconReady = new Promise<void>(resolve => { releaseIcon = resolve })
  const iconAsset = (url: URL) => url.pathname.endsWith('/navigation-icon-dynamic.tsx')
  await page.route('**/delayed-avatar.webp', async route => {
    await avatarReady
    return route.fulfill({
      path: fileURLToPath(new URL('../static/pic/1.webp', import.meta.url)),
      contentType: 'image/webp',
    })
  })
  await page.route('**/missing-avatar.webp', route => route.fulfill({ status: 404 }))
  await page.route(iconAsset, async route => {
    await iconReady
    return route.continue()
  })
  await page.route(url => /^\/__goose_page\/?$/.test(url.pathname), route => route.fulfill({
    json: {
      ...homePage,
      layout: {
        ...homePage.layout,
        viewer: { ...homePage.layout.viewer, id: 7, username: 'alice', isAuthenticated: true, avatarUrl },
        sidebar: {
          ...homePage.layout.sidebar,
          resources: [
            { key: 'docs', label: 'Documentation', url: '/docs', icon: 'book-open' },
            { key: 'about', label: 'About', url: '/about', icon: 'missing-lucide-icon' },
          ],
        },
      },
    },
  }))

  try {
    await page.goto('/?lang=en', { waitUntil: 'domcontentloaded' })
    const userMenu = page.getByRole('button', { name: 'alice', exact: true })
    const initial = userMenu.locator('[data-slot="avatar-fallback"]')
    const photo = userMenu.locator('[data-slot="avatar-image"]')
    await expect(userMenu.locator('[data-slot="avatar"]')).toBeVisible()
    await expect(initial).toBeHidden()
    releaseAvatar()
    await expect(photo).toBeVisible()
    await expect(initial).toBeHidden()

    if (isMobile) await page.getByRole('button', { name: 'Open menu', exact: true }).click()
    const sidebar = isMobile ? page.getByRole('dialog') : page.getByRole('complementary', { name: 'Sidebar' })
    const iconRequested = page.waitForRequest(request => iconAsset(new URL(request.url())))
    await sidebar.getByRole('button', { name: 'More', exact: true }).click()
    const docs = sidebar.getByRole('link', { name: 'Documentation', exact: true })
    await iconRequested
    await expect(docs).toBeHidden()
    await expect(sidebar.getByRole('link', { name: 'Topics', exact: true })).toBeVisible()
    releaseIcon()
    await expect(docs.locator('.lucide-book-open')).toBeVisible()
    await expect(sidebar.getByRole('link', { name: 'About', exact: true }).locator('.lucide-link')).toBeVisible()

    avatarUrl = '/missing-avatar.webp'
    await page.reload()
    await expect(initial).toHaveText('A')
    await expect(photo).toBeHidden()
  } finally {
    releaseAvatar()
    releaseIcon()
  }
})

test('desktop sidebar remembers its width preference and leaves mobile navigation available', async ({ page }) => {
  const requests: string[] = []
  await page.route('**/__goose_page/**', route => route.fulfill({
    json: { ...homePage, layout: { ...homePage.layout, header: systemHeaderLinks } },
  }))
  page.on('request', request => { if (/\/(__goose_page|api)\//.test(request.url())) requests.push(request.url()) })
  await page.goto('/?lang=en')
  const content = page.locator('[data-slot="goose-page-content"]')
  const sidebar = page.locator('#goose-desktop-sidebar')
  if ((page.viewportSize()?.width || 0) < 1024) {
    await page.evaluate(() => localStorage.setItem('goose:shell-sidebar-collapsed', 'true'))
    await page.reload()
    await expect(page.getByRole('button', { name: 'Expand sidebar' })).toBeHidden()
    await page.getByRole('button', { name: 'Open menu', exact: true }).click()
    await expect(page.getByRole('dialog').getByRole('link', { name: 'Topics', exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Close menu', exact: true }).click()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    return
  }
  const width = (await content.boundingBox())!.width
  const count = requests.length
  const more = sidebar.getByRole('button', { name: /^(More|Show less)$/ })
  const transition = await more.evaluate(element => getComputedStyle(element).transitionProperty)
  expect(transition).toContain('background-color')
  expect(transition).not.toMatch(/\b(all|visibility)\b/)
  const background = await more.evaluate(element => getComputedStyle(element).backgroundColor)
  await more.click()
  await expect(more).toHaveAttribute('aria-expanded', 'true')
  await expect.poll(() => more.evaluate(element => getComputedStyle(element).backgroundColor)).not.toBe(background)
  await more.click()
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  await page.getByRole('button', { name: 'Collapse sidebar' }).click()
  await expect(sidebar.getByText('More', { exact: true })).toHaveCSS('visibility', 'hidden')
  await expect(sidebar).toHaveAttribute('inert', '')
  await expect(sidebar).toHaveAttribute('aria-hidden', 'true')
  await expect.poll(async () => (await content.boundingBox())!.width).toBeGreaterThan(width + 200)
  expect(requests).toHaveLength(count)
  await page.reload()
  await expect(page.getByRole('button', { name: 'Expand sidebar' })).toHaveAttribute('aria-expanded', 'false')
  await expect(page.locator('.goose-shell-grid')).toHaveCSS('transition-duration', '0s')
  await page.getByRole('button', { name: 'Expand sidebar' }).click()
  await expect(sidebar).not.toHaveAttribute('inert', '')
  await expect.poll(async () => (await content.boundingBox())!.width).toBe(width)
  await page.getByRole('button', { name: 'Collapse sidebar' }).click()
  await page.getByRole('button', { name: 'Expand sidebar' }).click()
  await expect.poll(async () => (await content.boundingBox())!.width).toBe(width)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('header and sidebar system link visibility can be set independently', async ({ page }) => {
  const customResource = { key: 'custom', label: 'Custom resource', url: '/custom' }
  const settings = [
    { header: systemHeaderLinks, hiddenSystemLinks: undefined },
    { header: systemHeaderLinks.slice(1), hiddenSystemLinks: ['links', 'members'] },
    { header: [], hiddenSystemLinks: ['links', 'sponsors'] },
  ]
  let current = settings[0]
  await page.route('**/__goose_page/**', route => route.fulfill({
    json: {
      ...homePage,
      layout: {
        ...homePage.layout,
        header: current.header,
        sidebar: { ...homePage.layout.sidebar, hiddenSystemLinks: current.hiddenSystemLinks, resources: [customResource] },
      },
    },
  }))

  const desktop = page.viewportSize()!.width >= 1024
  const headerNav = page.getByRole('navigation', { name: 'Header navigation' })
  for (const setting of settings) {
    current = setting
    await page.goto('/?lang=en')
    if (!desktop) await page.getByRole('button', { name: 'Open menu' }).click()
    const sidebar = desktop ? page.getByRole('complementary', { name: 'Sidebar' }) : page.getByRole('dialog')
    await expect(sidebar.getByRole('link', { name: 'Topics', exact: true })).toBeVisible()
    await expect(sidebar.getByRole('link', { name: 'All categories', exact: true })).toBeVisible()
    await expect(sidebar.getByRole('link', { name: 'Members', exact: true })).toHaveCount(setting.hiddenSystemLinks?.includes('members') ? 0 : 1)
    const more = sidebar.getByRole('button', { name: 'More', exact: true })
    const showLess = sidebar.getByRole('button', { name: 'Show less', exact: true })
    const topics = sidebar.getByRole('link', { name: 'Topics', exact: true })
    const resource = sidebar.getByRole('link', { name: 'Custom resource' })
    await expect(resource).toBeHidden()
    await more.click()
    await expect(showLess).toHaveAttribute('aria-expanded', 'true')
    await expect(resource).toBeVisible()
    const list = sidebar.locator('.goose-sidebar-nav-list')
    await expect(resource.locator('..')).toHaveCSS('transition-property', /block-size/)
    await list.evaluate(element => Promise.all(element.getAnimations({ subtree: true }).map(animation => animation.finished)))
    const buttonBox = (await showLess.boundingBox())!
    const resourceBox = (await resource.boundingBox())!
    const topicsBox = (await topics.boundingBox())!
    expect(resourceBox.y).toBeGreaterThan(topicsBox.y)
    expect(resourceBox.y + resourceBox.height).toBeLessThanOrEqual(buttonBox.y)
    expect(resourceBox.x).toBe(topicsBox.x)
    expect(resourceBox.width).toBe(topicsBox.width)
    for (const item of systemHeaderLinks) {
      await expect(sidebar.getByRole('link', { name: item.label, exact: true })).toHaveCount(setting.hiddenSystemLinks?.includes(item.key) ? 0 : 1)
      if (desktop) await expect(headerNav.getByRole('link', { name: item.label, exact: true })).toHaveCount(setting.header.includes(item) ? 1 : 0)
    }
    if (desktop && setting.header.length === 0) await expect(headerNav).toHaveCount(0)
    await showLess.click()
    await expect(resource).toBeHidden()
  }
})

test('sidebar links stay in order and the current link survives collapsing', async ({ page }) => {
  const resource = { key: 'custom', label: 'Custom resource', url: '/custom' }
  await page.route('**/__goose_page/**', route => {
    const isResourcePage = new URL(route.request().url()).pathname.endsWith(resource.url)
    return route.fulfill({
      json: {
        ...homePage,
        url: isResourcePage ? resource.url : homePage.url,
        layout: {
          ...homePage.layout,
          sidebar: {
            ...homePage.layout.sidebar,
            activeKey: isResourcePage ? resource.key : 'topics',
            resources: [resource],
          },
        },
      },
    })
  })

  await page.goto('/?lang=en')
  const desktop = page.viewportSize()!.width >= 1024
  const sidebar = desktop ? page.getByRole('complementary', { name: 'Sidebar' }) : page.getByRole('dialog')
  const openMenu = page.getByRole('button', { name: 'Open menu', exact: true })
  if (!desktop) await openMenu.click()
  await sidebar.getByRole('button', { name: 'More', exact: true }).press('Enter')
  const list = sidebar.locator('.goose-sidebar-nav-list')
  const links = list.getByRole('link')
  await expect(list.getByRole('link', { name: 'Links', exact: true })).toBeFocused()
  const selected = list.getByRole('link', { name: resource.label })
  await expect(selected).toBeVisible()
  const expandedOrder = await links.allTextContents()
  expect(expandedOrder.slice(-3)).toEqual(['Links', 'Sponsors', resource.label])
  await selected.click()
  await expect(page).toHaveURL(/\/custom$/)
  if (!desktop) {
    await expect(sidebar).toBeHidden()
    await openMenu.click()
  }
  await expect(selected).toHaveAttribute('aria-current', 'page')
  await expect(links).toHaveText(expandedOrder)

  await sidebar.getByRole('button', { name: 'Show less', exact: true }).click()
  await expect(links).toHaveText(['Topics', 'All categories', 'Members', resource.label])
  await expect(selected).toBeVisible()
  await sidebar.getByRole('button', { name: 'More', exact: true }).click()
  await expect(links).toHaveText(expandedOrder)
})

test('slow site navigation preserves the page and clears progress after success or failure', async ({ page }) => {
  let releaseTopic!: () => void
  let fail = false
  await page.route('**/__goose_page/p/test/60', async route => {
    await new Promise<void>(resolve => { releaseTopic = resolve })
    await route.fulfill(fail ? { status: 500 } : { json: topicPage })
  })
  await page.goto('/?lang=en&responsive=topics')
  const topicLink = page.getByRole('link', { name: responsiveTopic.title, exact: true })
  const progress = page.getByRole('progressbar', { name: 'Loading…' })
  await expect(progress).toHaveCount(0)
  await topicLink.click()
  await expect(progress).toBeVisible()
  await expect(topicLink).toBeVisible()
  await expect(progress).toHaveCSS('position', 'fixed')
  await expect(progress).toHaveCSS('height', '2px')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(progress.locator('div')).toHaveCSS('animation-name', 'none')
  releaseTopic()
  await expect(page.getByRole('heading', { name: 'Topic detail', exact: true })).toBeVisible()
  await expect(progress).toHaveCount(0)

  await page.goBack()
  await expect(topicLink).toBeVisible()
  await expect(progress).toHaveCount(0)
  fail = true
  await page.goForward()
  await expect(progress).toBeVisible()
  releaseTopic()
  await expect(page.getByText('无法加载 GooseForum 页面')).toBeVisible()
  await expect(progress).toHaveCount(0)
})

test('a pending notification request updates the sidebar dot and reconnects', async ({ page }) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...homePage, layout: { ...homePage.layout, viewer: adminPage.layout.viewer },
  } }))
  let notifications = false
  let release: (() => void) | undefined
  await page.route('**/api/forum/events*', async route => {
    const known = new URL(route.request().url()).searchParams.get('notifications')
    if (known === String(notifications)) await new Promise<void>(resolve => { release = resolve })
    if (known === null) return fulfillSiteSnapshot(route, { deploymentId: 'e2e', unread: { notifications, messages: false } })
    await fulfillSiteEvents(route, [{ channel: 'me', type: 'notifications.changed', data: { notifications } }])
  })
  await page.goto('/?lang=en')
  const link = page.locator('a[href="/notifications"]').filter({ hasText: 'Notifications' }).first()
  await expect(link).toBeAttached()
  const dot = link.locator('.bg-destructive')
  for (const value of [true, false]) {
    await expect.poll(() => Boolean(release)).toBe(true)
    notifications = value
    release!()
    release = undefined
    await expect(dot).toHaveCount(value ? 1 : 0)
  }
})

test('visible tabs share event updates and take over when the polling tab closes', async ({ page, context }) => {
  // Keep both pages visible to exercise the same path as two side-by-side windows.
  await context.addInitScript(() => {
    Object.defineProperty(document, 'visibilityState', { get: () => 'visible' })
  })
  const follower = await context.newPage()
  for (const tab of [page, follower]) {
    await tab.route('**/__goose_page/**', route => route.fulfill({ json: {
      ...homePage, layout: { ...homePage.layout, viewer: adminPage.layout.viewer },
    } }))
  }
  await follower.route('**/api/forum/status*', route => fulfillSiteSnapshot(route, {
    deploymentId: 'e2e', unread: { notifications: false },
  }))

  let leaderPolls = 0
  let followerPolls = 0
  let sendUpdate: (() => void) | undefined
  let finishLeaderPoll: (() => void) | undefined
  await page.route('**/api/forum/events*', async route => {
    leaderPolls++
    if (leaderPolls === 1) return fulfillSiteSnapshot(route, {
      deploymentId: 'e2e', unread: { notifications: false },
    })
    if (leaderPolls === 2) {
      await new Promise<void>(resolve => { sendUpdate = resolve })
      return fulfillSiteEvents(route, [{ channel: 'me', type: 'notifications.changed', data: { notifications: true } }])
    }
    await new Promise<void>(resolve => { finishLeaderPoll = resolve })
    await route.abort().catch(() => {})
  })
  await follower.route('**/api/forum/events*', route => {
    followerPolls++
    return fulfillSiteSnapshot(route, { deploymentId: 'e2e', unread: { notifications: false } })
  })

  try {
    await page.goto('/?lang=en')
    await expect.poll(() => Boolean(sendUpdate)).toBe(true)
    await follower.goto('/?lang=en')
    const dot = follower.locator('a[href="/notifications"]').filter({ hasText: 'Notifications' }).first().locator('.bg-destructive')
    await expect(follower.locator('a[href="/notifications"]').first()).toBeAttached()
    await expect.poll(() => follower.evaluate(async () =>
      (await navigator.locks.query()).pending?.some(lock => lock.name.startsWith('goose:site-events:')),
    )).toBe(true)
    expect(followerPolls).toBe(0)
    sendUpdate!()
    await expect(dot).toHaveCount(1)
    await expect.poll(() => Boolean(finishLeaderPoll)).toBe(true)
    await page.close()
    await expect.poll(() => followerPolls).toBeGreaterThan(0)
    await expect(dot).toHaveCount(0)
  } finally {
    sendUpdate?.()
    finishLeaderPoll?.()
  }
})

test('unified site status prompts guests after deployment and offers resource recovery', async ({ page }, testInfo) => {
  let deployment = 'old'
  await page.route(/\/api\/forum\/(?:status|events)(?:\?.*)?$/, route => fulfillSiteSnapshot(route, { deploymentId: deployment }))
  await page.goto('/?lang=en')
  await expect(page.locator('main').first()).toBeVisible()
  // The first request establishes the Vite-only baseline (production uses HTML meta).
  await page.waitForFunction(() => document.querySelector('#goose-site-status'))
  deployment = 'new'
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  const notice = page.locator('#goose-site-status').getByRole('status')
  await expect(notice).toContainText('site has been updated')
  const bounds = await notice.boundingBox()
  expect(bounds!.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  await page.screenshot({ path: testInfo.outputPath('site-update.png') })
  const lightBackground = await notice.evaluate(element => getComputedStyle(element).backgroundColor)
  await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'gf-dark'))
  await expect.poll(() => notice.evaluate(element => getComputedStyle(element).backgroundColor)).not.toBe(lightBackground)
  await page.screenshot({ path: testInfo.outputPath('site-update-dark.png') })
  await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'gf-light'))
  await notice.getByRole('button', { name: 'Later' }).click()
  await expect(notice).toHaveCount(0)
  await page.evaluate(() => window.dispatchEvent(new Event('vite:preloadError')))
  await expect(notice).toContainText('resources failed to load')
})

test('site update refresh respects an unfinished reply', async ({ page }) => {
  await page.route(/\/api\/forum\/(?:status|events)(?:\?.*)?$/, route => fulfillSiteSnapshot(route, { deploymentId: 'old' }))
  await page.goto('/p/test/60?lang=en')
  await page.getByRole('button', { name: 'Reply to topic', exact: true }).click()
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await panel.locator('textarea').fill('Keep my unfinished reply')
  await page.evaluate(() => window.dispatchEvent(new Event('vite:preloadError')))
  const dialog = page.waitForEvent('dialog').then(async warning => {
    expect(warning.type()).toBe('beforeunload')
    await warning.dismiss()
  })
  await page.locator('#goose-site-status').getByRole('button', { name: 'Refresh page' }).click()
  await dialog
  await expect(panel.locator('textarea')).toHaveValue('Keep my unfinished reply')
})

test('keeps one document and restores history across forum and admin with external head tags', async ({ page, isMobile }) => {
  const customStyle = '<style>:root { --radius: 99px }</style>'
  let adminStylesheet = ''
  await page.route(url => url.pathname === '/' || url.pathname === '/admin', async route => {
    const response = await route.fetch()
    const link = adminStylesheet ? ` rel="stylesheet" href="${adminStylesheet}" crossorigin` : ''
    const head = `${customStyle}<link id="goose-layout-style"${link}></head>`
    await route.fulfill({ response, body: (await response.text()).replace('</head>', head) })
  })
  const radius = () => page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--radius').trim())
  await page.route(url => url.pathname === '/__goose_page/', route => route.fulfill({
    json: { ...homePage, layout: { ...homePage.layout, viewer: adminPage.layout.viewer,
      site: { ...homePage.layout.site, externalLinks: customStyle } } },
  }))
  await page.goto('/?lang=en')
  const banner = page.getByRole('banner')
  await expect(banner).toBeVisible()
  const layoutRadius = await radius()
  expect(layoutRadius).not.toBe('99px')
  expect(layoutRadius).not.toBe('')
  const originalHeader = await banner.elementHandle()
  const bodyColumn = page.locator('[data-slot="goose-page-content"]')
  async function columnEdges() {
    return bodyColumn.evaluate(el => {
      const { left, right } = el.getBoundingClientRect()
      return [left, right]
    })
  }
  const expanded = await columnEdges()
  if (!isMobile) {
    await banner.getByRole('button', { name: 'Collapse sidebar' }).click()
    await expect.poll(async () => (await columnEdges())[0]).toBe(24)
  }
  const expected = await columnEdges()
  async function checkFrame() {
    expect(await banner.evaluate((el, original) => el === original, originalHeader)).toBe(true)
    expect(await radius()).toBe(layoutRadius)
    expect(await columnEdges()).toEqual(expected)
  }
  await page.getByRole('button', { name: 'admin', exact: true }).press('Enter')
  const entryDocument = await page.evaluateHandle(() => document)
  await page.locator('[role="menuitem"][href="/admin"]').press('Enter')
  await expect(page.locator('.admin-shell')).toBeVisible()
  await expect(page).toHaveURL(/\/admin$/)
  await expect(page.locator('html')).toHaveAttribute('data-goose-admin', '')
  await checkFrame()
  if (!isMobile) {
    await banner.getByRole('button', { name: 'Expand sidebar' }).click()
    await expect.poll(columnEdges).toEqual(expanded)
    await banner.getByRole('button', { name: 'Collapse sidebar' }).click()
    await expect.poll(columnEdges).toEqual(expected)
  } else {
    await banner.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('dialog').getByRole('link', { name: 'Users', exact: true })).toBeVisible()
    await page.keyboard.press('Escape')
  }
  await page.getByRole('banner').getByRole('link', { name: 'Open site' }).click()
  await expect(page).toHaveURL(/\/$/)
  await expect(page.locator('html')).toHaveAttribute('data-goose-resource', '')
  await checkFrame()
  await page.goBack()
  await expect(page.locator('.admin-shell')).toBeVisible()
  await checkFrame()
  await page.goBack()
  await expect(page.locator('html')).toHaveAttribute('data-goose-resource', '')
  await expect(bodyColumn).toBeVisible()
  await checkFrame()
  await page.goForward()
  await expect(page.locator('.admin-shell')).toBeVisible()
  await checkFrame()
  expect(await page.evaluate(original => document === original, entryDocument)).toBe(true)
  const sheets = await page.locator('link[rel="stylesheet"]').evaluateAll(links => links.map(link => link.getAttribute('href')))
  expect(sheets.filter(href => href?.includes('/styles/admin.css'))).toHaveLength(1)
  expect(sheets.some(href => href?.includes('/styles/site.css'))).toBe(false)
  adminStylesheet = await page.locator('#goose-layout-style').evaluate(el => (el as HTMLLinkElement).href)
  await page.reload()
  await expect(page.locator('.admin-shell')).toBeVisible()
  expect(await radius()).toBe(layoutRadius)
})

test('back from admin restores the scrolled topic and its compact header', async ({ page, isMobile }) => {
  const payload = structuredClone(topicPage)
  payload.props.postStream.posts[0].renderedContent = '<p>A long readable topic.</p>'.repeat(90)
  await page.route('**/__goose_page/p/test/60*', route => route.fulfill({ json: {
    ...payload, layout: { ...payload.layout, viewer: adminPage.layout.viewer, sidebar: {
      ...payload.layout.sidebar, groups: [{ key: 'staff', title: 'Staff', items: [{ key: 'admin', label: 'Administration', url: '/admin' }] }],
    } },
  } }))
  await page.goto('/p/test/60?lang=en')
  const header = page.getByRole('banner')
  const title = header.getByRole('button', { name: 'Topic detail', exact: true })
  await expect(page.getByRole('heading', { name: 'Topic detail', exact: true })).toBeVisible()
  await page.evaluate(() => scrollTo(0, 800))
  await expect(title).toBeVisible()
  const original = await header.elementHandle()
  if (isMobile) await header.getByRole('button', { name: 'Open menu' }).click()
  const sidebar = isMobile ? page.getByRole('dialog') : page.locator('#goose-desktop-sidebar')
  await sidebar.getByRole('link', { name: 'Administration' }).click()
  await expect(page.locator('.admin-shell')).toBeVisible()
  await expect(title).toHaveCount(0)
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await page.goBack()
  await expect(title).toBeVisible()
  expect(await page.evaluate(() => scrollY)).toBe(800)
  expect(await header.evaluate((node, previous) => node === previous, original)).toBe(true)
})

test('can cancel leaving a dirty forum reply for admin', async ({ page }) => {
  await page.route('**/__goose_page/p/test/60*', route => route.fulfill({
    json: { ...topicPage, layout: { ...topicPage.layout, viewer: adminPage.layout.viewer } },
  }))
  await page.goto('/p/test/60?lang=en')
  await page.getByRole('button', { name: 'Reply to topic', exact: true }).click()
  const panel = page.locator('.goose-composer-surface[data-state="open"] section')
  await panel.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await panel.locator('textarea').fill('Unsent reply')
  await page.getByRole('button', { name: 'admin', exact: true }).press('Enter')
  await page.locator('[role="menuitem"][href="/admin"]').press('Enter')
  await page.getByRole('dialog').getByRole('button', { name: 'Continue editing' }).click()
  await expect(page).toHaveURL(/\/p\/test\/60\?lang=en$/)
  await expect(panel.locator('textarea')).toHaveValue('Unsent reply')
})

test('uses the embedded forum error page for a denied admin deep link', async ({ page }) => {
  let extraPageRequests = 0
  page.on('request', request => {
    if (request.headers()['x-goose-page']) extraPageRequests++
  })
  await page.route('**/admin/users?lang=en', async route => {
    const response = await route.fetch()
    const payload = {
      ...homePage, component: 'error.index', url: '/admin/users?lang=en',
      props: { code: '404', title: 'Not found', messageCode: 'page.notFound' },
    }
    const body = (await response.text()).replace('<div id="goose-app">', `<script type="application/json" id="goose-payload">${JSON.stringify(payload)}</script><div id="goose-app">`)
    await route.fulfill({ response, status: 404, body })
  })
  await page.goto('/admin/users?lang=en')
  await expect(page.getByText(/^404 · /)).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('data-goose-resource', '')
  expect(extraPageRequests).toBe(0)
})

test('admin uses the shared update notice with a save reminder', async ({ page }) => {
  await page.route(/\/api\/forum\/(?:status|events)(?:\?.*)?$/, route => fulfillSiteSnapshot(route, { deploymentId: 'old' }))
  await page.goto('/admin?lang=en')
  await expect(page.locator('#goose-app .admin-shell')).not.toBeEmpty()
  await page.evaluate(() => window.dispatchEvent(new Event('vite:preloadError')))
  await page.locator('#goose-site-status').getByRole('button', { name: 'Refresh page' }).click()
  const confirm = page.getByRole('dialog')
  await expect(confirm).toContainText('unsaved changes')
  await expect(page.locator('[data-slot="site-notice"]')).toBeHidden()
  await confirm.getByRole('button', { name: 'Later' }).click()
  await expect(page.locator('#goose-site-status').getByRole('status')).toBeVisible()
})


test('filtered lists refresh without a public topic hint', async ({ page }) => {
  await page.route(/\/api\/forum\/(?:status|events)(?:\?.*)?$/, route =>
    fulfillSiteSnapshot(route, { deploymentId: 'e2e', publicMaxTopicId: 12 }))
  await page.route('**/__goose_page/**', route => {
    const url = new URL(route.request().url())
    return route.fulfill({ json: {
      ...homePage, url: '/' + url.search,
      props: { ...homePage.props, sort: url.searchParams.get('sort') || 'latest', publicMaxTopicId: 10 },
    } })
  })
  for (const filter of ['qa=unsolved', 'sort=hot', 'sort=popular']) {
    await page.goto('/?lang=en&page=2&' + filter)
    await page.getByRole('button', { name: 'Refresh topics' }).click()
    await expect(page).toHaveURL(url => url.search.includes(filter) && !url.searchParams.has('page'))
    await expect(page.getByRole('button', { name: 'Refresh topics' })).toBeEnabled()
  }
})

test('public new topics hint only appears on the main list and refreshes on demand', async ({ page }, testInfo) => {
  let failRefresh = false
  let maximum = 10
  let homeRequests = 0
  let release: (() => void) | undefined
  await page.route('**/__goose_page/**', route => {
    if (route.request().url().includes('/p/test/60')) return route.fulfill({ json: topicPage })
    homeRequests++
    if (failRefresh) return route.fulfill({ status: 503 })
    return route.fulfill({ json: { ...homePage, props: {
      ...homePage.props,
      tabs: [...homePage.props.tabs, { key: 'hot', url: '/?sort=hot' }, { key: 'popular', url: '/?sort=popular' }],
      publicMaxTopicId: maximum,
    } } })
  })
  await page.route(/\/api\/forum\/(?:status|events)(?:\?.*)?$/, async route => {
    const known = new URL(route.request().url()).searchParams.get('publicMaxTopicId')
    if (known !== null) {
      if (Number(known) === maximum) await new Promise<void>(resolve => { release = resolve })
      return fulfillSiteEvents(route, [{
        channel: 'site', type: 'topics.publicMaxChanged', data: { publicMaxTopicId: maximum },
      }])
    }
    return fulfillSiteSnapshot(route, { deploymentId: 'old', publicMaxTopicId: maximum })
  })
  await page.goto('/?lang=en')
  const toolbar = page.locator('[data-slot="topic-list-toolbar"]')
  const refresh = toolbar.getByRole('button', { name: 'Refresh topics' })
  const status = toolbar.getByRole('status')
  const hint = toolbar.getByRole('button', { name: 'New topics available. Click to refresh' })
  await expect(refresh).toBeVisible()
  const position = await refresh.boundingBox()
  await expect(page.locator('main').first()).toBeVisible()
  await expect.poll(() => Boolean(release)).toBe(true)
  await expect(hint).toHaveCount(0)
  maximum = 12
  release!()
  await expect(hint).toBeVisible()
  await expect(hint.locator('span')).toBeVisible()
  const beforeRefresh = homeRequests
  const bounds = await hint.boundingBox()
  expect(bounds).toEqual(position)
  expect(bounds!.x).toBeGreaterThanOrEqual(0)
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  await page.screenshot({ path: testInfo.outputPath('new-topics.png') })
  failRefresh = true
  await hint.click()
  await expect.poll(() => homeRequests).toBeGreaterThan(beforeRefresh)
  await expect(hint).toBeEnabled()
  await expect(status).toHaveText('New topics available. Click to refresh')
  failRefresh = false
  await hint.click()
  await expect(refresh).toBeVisible()
  await expect(status).toBeEmpty()
  await expect(hint).toHaveCount(0)
  expect(homeRequests).toBeGreaterThan(beforeRefresh)
  maximum = 11
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect(hint).toHaveCount(0)
  await page.goto('/p/test/60?lang=en')
  maximum = 20
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect(hint).toHaveCount(0)
})

for (const mode of ['grid', 'carousel']) {
  test(`image gallery ${mode} uploads and survives visual editing`, async ({ page }, testInfo) => {
    await page.route('**/file/img-upload/init', route => route.fulfill({ json: { code: 0, result: { mode: 'proxy' } } }))
    let uploads = 0
    await page.route('**/file/img-upload', route => {
      uploads++
      return route.fulfill({ json: { code: 0, result: { url: `/static/pic/icons/icon-192.png?image=${uploads}` } } })
    })
    await page.goto('/publish?lang=en')
    const layout = page.getByRole('combobox', { name: 'Image layout (multiple uploads)' })
    await expect(layout).toHaveText('Single')
    await layout.click()
    await page.getByRole('option', { name: mode === 'grid' ? 'Grid' : 'Carousel', exact: true }).click()
    await page.locator('input[type="file"][accept="image/*"]').first().setInputFiles([
      fileURLToPath(new URL('../static/pic/icons/icon-192.png', import.meta.url)),
      fileURLToPath(new URL('../static/pic/icons/favicon-32.png', import.meta.url)),
    ])
    const gallery = page.locator(`[contenteditable="true"] [data-gallery="${mode}"]`)
    await expect(gallery.locator('img[src]')).toHaveCount(2)
    await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
    const body = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
    await expect(body).toHaveValue(new RegExp(`\\[gallery mode="${mode}"\\]`))
    await page.getByRole('radio', { name: 'Editor', exact: true }).click()
    await expect(gallery.locator('img[src]')).toHaveCount(2)
    await page.getByRole('radio', { name: 'Preview', exact: true }).click()
    await expect(page.locator(`[data-slot="markdown-composer-preview"] [data-gallery="${mode}"] img`)).toHaveCount(2)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`gallery-${mode}-editor.png`), fullPage: true })
  })
}

test('image gallery carousel navigates and opens the image viewer', async ({ page }, testInfo) => {
  const images = ['First', 'Second', 'Third'].map(alt => `<p><img src="/static/pic/icons/icon-192.png?${alt}" alt="${alt}"></p>`).join('')
  const post = { ...topicPage.props.postStream.posts[0], renderedContent: `<div class="image-gallery image-gallery--carousel" data-gallery="carousel" tabindex="0">${images}</div>` }
  await page.route('**/__goose_page/**', route => route.fulfill({ json: { ...topicPage, props: { ...topicPage.props, postStream: { ...topicPage.props.postStream, posts: [post] } } } }))
  await page.goto('/p/test/60?lang=en')
  const gallery = page.locator('[data-gallery="carousel"]').first()
  await expect(gallery.locator('img')).toHaveCount(3)
  const expectFullSlide = async (index: number) => {
    const geometry = await gallery.evaluate((element, active) => {
      const container = element.getBoundingClientRect()
      const slide = element.children[active].getBoundingClientRect()
      return { width: Math.abs(slide.width - element.clientWidth), left: Math.abs(slide.left - container.left) }
    }, index)
    expect(geometry.width).toBeLessThan(1)
    expect(geometry.left).toBeLessThan(1)
  }
  await expectFullSlide(0)
  await page.getByRole('button', { name: 'Next image', exact: true }).click()
  await expect(page.getByText('2 / 3', { exact: true })).toBeVisible()
  await expectFullSlide(1)
  await page.getByRole('button', { name: 'Next image', exact: true }).click()
  await expect(page.getByText('3 / 3', { exact: true })).toBeVisible()
  await expectFullSlide(2)
  await page.getByRole('button', { name: 'Previous image', exact: true }).click()
  await page.getByRole('button', { name: 'Previous image', exact: true }).click()
  await expect(page.getByText('1 / 3', { exact: true })).toBeVisible()
  await gallery.getByRole('img', { name: 'First', exact: true }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: testInfo.outputPath('gallery-carousel-post.png'), fullPage: true })
})

test('image gallery editing groups existing images and changes layout without source edits', async ({ page }, testInfo) => {
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await source.fill('Keep this text\n\n![First](/static/pic/icons/icon-192.png)\n\n![Second](/static/pic/icons/icon-192.png)\n\nKeep this too')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  await editor.getByRole('img', { name: 'First', exact: true }).click()
  const groupImages = page.getByRole('button', { name: 'Group nearby images', exact: true })
  await expect(groupImages).toHaveText('Group')
  await expect(groupImages).toHaveAttribute('data-variant', 'outline')
  await groupImages.click()
  const group = editor.locator('.gallery-editor-block')
  await expect(group.locator('img[src]')).toHaveCount(2)
  await expect(group).not.toContainText('Keep this')
  await group.hover()
  await group.getByRole('button', { name: 'Image carousel', exact: true }).click()
  await expect(group.locator('[data-gallery="carousel"]')).toHaveCount(1)
  await expect(group.getByRole('button', { name: 'Image carousel', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await page.screenshot({ path: testInfo.outputPath('gallery-edit-controls.png'), fullPage: true })
  await group.getByRole('button', { name: 'Ungroup images', exact: true }).click()
  await expect(group).toHaveCount(0)
  await editor.press('ControlOrMeta+z')
  await expect(group).toHaveCount(1)
  await editor.press('ControlOrMeta+Shift+z')
  await expect(group).toHaveCount(0)
  await expect(editor.locator('img[src]')).toHaveCount(2)
  await expect(editor).toContainText('Keep this text')
  await expect(editor).toContainText('Keep this too')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('image gallery uses final layout at rest and supports reordering', async ({ page, isMobile }, testInfo) => {
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await source.fill('[gallery mode="grid"]\n![First](/static/pic/icons/icon-192.png?1)\n![Second](/static/pic/icons/icon-192.png?2)\n![Third](/static/pic/icons/icon-192.png?3)\n[/gallery]')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const group = editor.locator('.gallery-editor-block')
  await page.getByPlaceholder('Enter topic title').click()
  await page.mouse.move(0, 0)
  await expect(group.locator('.gallery-editor-toolbar')).toBeHidden()
  await expect(group.locator('[data-gallery]')).toHaveCSS('display', 'grid')
  await expect(group).toHaveCSS('padding', '0px')
  await page.screenshot({ path: testInfo.outputPath('gallery-at-rest.png'), fullPage: true })
  if (!isMobile) {
    await group.getByRole('img', { name: 'First', exact: true }).hover()
    const destination = await group.getByRole('img', { name: 'Second', exact: true }).boundingBox()
    await page.mouse.down()
    await page.mouse.move(destination!.x + destination!.width / 2, destination!.y + destination!.height / 2, { steps: 10 })
    await page.mouse.move(destination!.x + destination!.width / 2 + 2, destination!.y + destination!.height / 2)
    await page.mouse.up()
    await expect(group.locator('img[src]').nth(1)).toHaveAttribute('alt', 'First')
    await editor.press('ControlOrMeta+z')
    await expect(group.locator('img[src]').first()).toHaveAttribute('alt', 'First')
  }
  await group.getByRole('img', { name: 'First', exact: true }).click()
  await group.getByRole('button', { name: 'Move image later', exact: true }).click()
  await expect(group.locator('img[src]').nth(1)).toHaveAttribute('alt', 'First')
  await group.getByRole('button', { name: 'Image carousel', exact: true }).click()
  await expect(group.locator('[data-gallery]')).toHaveCSS('display', 'flex')
  await group.getByRole('button', { name: 'Next image', exact: true }).click()
  await expect(group.getByText('2 / 3', { exact: true })).toBeVisible()
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await expect(source).toHaveValue(/Second[\s\S]*First[\s\S]*Third/)
  await expect(source).toHaveValue(/mode="carousel"/)
})

test('image gallery moves a selected image out and shares the post preview controls', async ({ page, isMobile }, testInfo) => {
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await source.fill('[gallery mode="grid"]\n![First](/static/pic/icons/icon-192.png?1)\n![Second](/static/pic/icons/icon-192.png?2)\n![Third](/static/pic/icons/icon-192.png?3)\n[/gallery]')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const group = editor.locator('.gallery-editor-block')
  await group.getByRole('img', { name: 'Second', exact: true }).click()
  await expect(group.locator('.gallery-image-selected img[src]')).toHaveAttribute('alt', 'Second')
  await expect(group).toHaveCSS('outline-style', 'dashed')
  await page.screenshot({ path: testInfo.outputPath('gallery-selected-boundary.png'), fullPage: true })
  await group.getByRole('button', { name: 'Move out of group', exact: true }).click()
  await expect(group.locator('img[src]')).toHaveCount(2)
  await expect(editor.getByRole('img', { name: 'Second', exact: true })).toHaveCount(1)
  expect(await editor.getByRole('img', { name: 'Second', exact: true }).evaluate(image => !!image.closest('[data-gallery]'))).toBe(false)
  await editor.press('ControlOrMeta+z')
  await expect(group.locator('img[src]')).toHaveCount(3)
  if (!isMobile) {
    await editor.locator(':scope > p').last().scrollIntoViewIfNeeded()
    await group.getByRole('img', { name: 'Third', exact: true }).hover()
    const destination = await editor.locator(':scope > p').last().boundingBox()
    await page.mouse.down()
    await page.mouse.move(destination!.x + 10, destination!.y + destination!.height / 2, { steps: 10 })
    await page.mouse.up()
    await expect(group.locator('img[src]')).toHaveCount(2)
    expect(await editor.getByRole('img', { name: 'Third', exact: true }).evaluate(image => !!image.closest('[data-gallery]'))).toBe(false)
    await editor.press('ControlOrMeta+z')
    await expect(group.locator('img[src]')).toHaveCount(3)
  }
  await group.getByRole('img', { name: 'First', exact: true }).click()
  await group.getByRole('button', { name: 'Image carousel', exact: true }).click()
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  const preview = page.locator('[data-slot="markdown-composer-preview"]')
  await expect(preview.locator('[data-content-variant="post"]')).toHaveCount(1)
  await preview.getByRole('button', { name: 'Next image', exact: true }).click()
  await expect(preview.getByText('2 / 3', { exact: true })).toBeVisible()
  await preview.getByRole('img', { name: 'Second', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Image preview' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect.poll(() => preview.locator('[data-gallery="carousel"]').evaluate(element => {
    const container = element.getBoundingClientRect()
    const active = element.children[1].getBoundingClientRect()
    return Math.abs(active.left - container.left)
  })).toBeLessThan(1)
  await page.screenshot({ path: testInfo.outputPath('gallery-shared-preview.png'), fullPage: true })
})

test('dragging an existing editor image with a browser file payload does not upload it', async ({ page }) => {
  await page.route('**/__goose_page/publish**', route => route.fulfill({
    json: { ...publishPage, layout: { ...publishPage.layout, site: { ...publishPage.layout.site, imageUploadMode: 'proxy' } } },
  }))
  let uploads = 0
  let initializations = 0
  await page.route('**/file/img-upload/init', route => {
    initializations++
    return route.fulfill({ json: { code: 0, result: { mode: 'proxy' } } })
  })
  await page.route('**/file/img-upload', route => {
    uploads++
    return route.fulfill({ json: { code: 0, result: { url: '/static/pic/icons/icon-192.png?external', imageUploadMode: 'proxy' } } })
  })
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here').fill('![Existing](/static/pic/icons/icon-192.png)')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const payload = await page.evaluateHandle(() => {
    const data = new DataTransfer()
    data.items.add(new File(['image'], 'download', { type: 'image/png' }))
    return data
  })
  await editor.getByRole('img', { name: 'Existing', exact: true }).dispatchEvent('dragstart', { dataTransfer: payload })
  await editor.dispatchEvent('dragover', { dataTransfer: payload })
  await expect(page.getByText('Drop images to upload', { exact: true })).toHaveCount(0)
  await editor.dispatchEvent('drop', { dataTransfer: payload })
  await editor.dispatchEvent('dragend', { dataTransfer: payload })
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await expect(page.getByText(/download:/)).toHaveCount(0)
  expect(uploads).toBe(0)
  const external = await page.evaluateHandle(async () => {
    const response = await fetch('/static/pic/icons/icon-192.png')
    const data = new DataTransfer()
    data.items.add(new File([await response.arrayBuffer()], 'external.png', { type: 'image/png' }))
    return data
  })
  await page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here').dispatchEvent('drop', { dataTransfer: external })
  await expect(page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')).toHaveValue(/external/)
  expect(uploads).toBe(1)
  expect(initializations).toBe(0)
})

test('image gallery splits inline drop images and hides the carousel scrollbar', async ({ page }) => {
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  await source.fill('[gallery mode="carousel"]\n![First](/static/pic/icons/icon-192.png?1)\n![Second](/static/pic/icons/icon-192.png?2)\n[/gallery]')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const gallery = editor.locator('[data-gallery="carousel"]')
  await gallery.getByRole('img', { name: 'First', exact: true }).scrollIntoViewIfNeeded()
  const target = await gallery.getByRole('img', { name: 'First', exact: true }).boundingBox()
  const data = await page.evaluateHandle(() => {
    const transfer = new DataTransfer()
    transfer.setData('text/html', '<img src="/static/pic/icons/icon-192.png?added" alt="Added">')
    return transfer
  })
  await gallery.dispatchEvent('drop', { dataTransfer: data, clientX: target!.x + target!.width - 2, clientY: target!.y + target!.height / 2 })
  await expect(gallery.locator('img[src]')).toHaveCount(3)
  expect(await gallery.locator(':scope > p').evaluateAll(items => items.every(item => item.querySelectorAll('img[src]').length === 1))).toBe(true)
  await editor.press('ControlOrMeta+z')
  await expect(gallery.locator('img[src]')).toHaveCount(2)
  await editor.press('ControlOrMeta+Shift+z')
  await expect(gallery.locator('img[src]')).toHaveCount(3)
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const lines = (await source.inputValue()).split('\n').filter(line => line.includes('!['))
  expect(lines).toHaveLength(3)
  expect(lines.every(line => line.match(/!\[/g)?.length === 1)).toBe(true)
  await page.getByRole('radio', { name: 'Preview', exact: true }).click()
  const preview = page.locator('[data-slot="markdown-composer-preview"]')
  await expect(preview.locator('[data-gallery="carousel"]')).toHaveCSS('scrollbar-width', 'none')
  await preview.getByRole('button', { name: 'Next image', exact: true }).click()
  await expect(preview.getByText('2 / 3', { exact: true })).toBeVisible()
})

test('image gallery drag cancels safely and scrolls the carousel while held at its edge', async ({ page, isMobile }, testInfo) => {
  test.skip(isMobile, 'Mouse drag behavior; touch reordering uses the existing move controls')
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here').fill('[gallery mode="grid"]\n![First](/static/pic/icons/icon-192.png?1)\n![Second](/static/pic/icons/icon-192.png?2)\n![Third](/static/pic/icons/icon-192.png?3)\n[/gallery]')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const group = editor.locator('.gallery-editor-block')
  const gallery = group.locator('[data-gallery]')
  const order = () => gallery.locator('img[src]').evaluateAll(images => images.map(image => image.getAttribute('alt')))
  await group.getByRole('img', { name: 'First', exact: true }).click({ clickCount: 3 })
  await expect(group).not.toHaveClass(/ProseMirror-selectednode/)
  await group.getByRole('img', { name: 'First', exact: true }).hover()
  const second = await group.getByRole('img', { name: 'Second', exact: true }).boundingBox()
  await page.mouse.down()
  await page.mouse.move(second!.x + second!.width / 2, second!.y + second!.height / 2, { steps: 10 })
  await expect(page.locator('.gallery-drag-preview')).toBeVisible()
  await expect(gallery.locator(':scope > p').first()).toHaveCSS('opacity', '0.25')
  const previewBounds = await page.locator('.gallery-drag-preview').boundingBox()
  expect(Math.abs(previewBounds!.x - second!.x)).toBeLessThan(5)
  await page.screenshot({ path: testInfo.outputPath('gallery-drag-preview.png') })
  await page.keyboard.press('Escape')
  await expect(page.locator('.gallery-drag-preview')).toHaveCount(0)
  await page.mouse.up()
  expect(await order()).toEqual(['First', 'Second', 'Third'])
  await expect(group).not.toHaveClass(/is-dragging/)
  await group.getByRole('img', { name: 'First', exact: true }).hover()
  await page.mouse.down()
  await page.mouse.move(second!.x + second!.width / 2, second!.y + second!.height / 2, { steps: 10 })
  await expect(page.locator('.gallery-drag-preview')).toBeVisible()
  await page.evaluate(() => window.dispatchEvent(new Event('blur')))
  await expect(page.locator('.gallery-drag-preview')).toHaveCount(0)
  await page.mouse.up()
  expect(await order()).toEqual(['First', 'Second', 'Third'])
  await group.getByRole('img', { name: 'First', exact: true }).click()
  await group.getByRole('button', { name: 'Image carousel', exact: true }).click()
  await group.getByRole('img', { name: 'First', exact: true }).hover()
  const next = await group.getByRole('button', { name: 'Next image', exact: true }).boundingBox()
  await page.mouse.down()
  await page.mouse.move(next!.x + next!.width / 2, next!.y + next!.height / 2, { steps: 10 })
  await page.mouse.up()
  expect(await order()).toEqual(['First', 'Second', 'Third'])
  await group.getByRole('img', { name: 'First', exact: true }).hover()
  const bounds = await gallery.boundingBox()
  await page.mouse.down()
  await page.mouse.move(bounds!.x + bounds!.width - 10, bounds!.y + bounds!.height / 2, { steps: 10 })
  await expect.poll(() => gallery.evaluate(element => element.scrollWidth - element.clientWidth - element.scrollLeft)).toBeLessThan(1)
  await page.mouse.move(bounds!.x + bounds!.width / 2, bounds!.y + bounds!.height / 2)
  await page.mouse.up()
  expect(await order()).toEqual(['Second', 'Third', 'First'])
  await expect(page.locator('.gallery-drag-preview')).toHaveCount(0)
  await expect(group).not.toHaveClass(/is-dragging/)
  await expect(gallery).toHaveCSS('scroll-snap-type', 'x mandatory')
  await editor.press('ControlOrMeta+z')
  expect(await order()).toEqual(['First', 'Second', 'Third'])
})

test('image gallery dnd isolates groups and cleans up when a two-image group dissolves', async ({ page, isMobile }) => {
  test.skip(isMobile, 'Mouse drag lifecycle; mobile uses move controls')
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => { if (message.type() === 'error' && !message.text().includes('401 (Unauthorized)')) errors.push(message.text()) })
  await page.goto('/publish?lang=en')
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  const source = page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')
  const markdown = '[gallery mode="grid"]\n![First](/static/pic/icons/icon-192.png?1)\n![Second](/static/pic/icons/icon-192.png?2)\n[/gallery]\n\nBetween groups\n\n[gallery mode="grid"]\n![Third](/static/pic/icons/icon-192.png?3)\n![Fourth](/static/pic/icons/icon-192.png?4)\n[/gallery]'
  await source.fill(markdown)
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  const groups = editor.locator('[data-gallery]')
  await editor.getByRole('img', { name: 'Third', exact: true }).scrollIntoViewIfNeeded()
  await editor.getByRole('img', { name: 'First', exact: true }).hover()
  let destination = await editor.getByRole('img', { name: 'Third', exact: true }).boundingBox()
  await page.mouse.down()
  await page.mouse.move(destination!.x + destination!.width / 2, destination!.y + destination!.height / 2, { steps: 10 })
  await page.mouse.up()
  await expect(groups).toHaveCount(2)
  await expect(groups.first().getByRole('img', { name: 'First', exact: true })).toHaveCount(1)
  await editor.getByRole('img', { name: 'First', exact: true }).hover()
  destination = await editor.getByText('Between groups', { exact: true }).boundingBox()
  await page.mouse.down()
  await page.mouse.move(destination!.x + 10, destination!.y + destination!.height / 2, { steps: 10 })
  await page.mouse.up()
  await expect(groups).toHaveCount(1)
  await expect(page.locator('.gallery-drag-preview')).toHaveCount(0)
  await editor.press('ControlOrMeta+z')
  await expect(groups).toHaveCount(2)
  await editor.getByRole('img', { name: 'First', exact: true }).hover()
  destination = await editor.getByRole('img', { name: 'Second', exact: true }).boundingBox()
  await page.mouse.down()
  await page.mouse.move(destination!.x + destination!.width / 2, destination!.y + destination!.height / 2, { steps: 10 })
  await expect(page.locator('.gallery-drag-preview')).toBeVisible()
  // Deleting the document unmounts the active NodeView mid-gesture.
  await editor.press('ControlOrMeta+a')
  await editor.press('Backspace')
  await expect(page.locator('.gallery-drag-preview')).toHaveCount(0)
  await page.mouse.up()
  await editor.press('ControlOrMeta+z')
  await expect(groups).toHaveCount(2)
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await expect(source).toHaveValue(/First[\s\S]*Second[\s\S]*Third[\s\S]*Fourth/)
  expect(errors).toEqual([])
})

test('empty visual editor has one insertion paragraph before and after clearing', async ({ page }, testInfo) => {
  await page.goto('/publish?lang=en')
  const editor = page.getByRole('textbox', { name: 'Write and format the body directly' })
  await expect(editor.locator(':scope > p')).toHaveCount(1)
  await expect(editor.locator('[data-gallery]')).toHaveCount(0)
  await editor.fill('Some text')
  await editor.press('ControlOrMeta+a')
  await editor.press('Backspace')
  await expect(editor.locator(':scope > p')).toHaveCount(1)
  await expect(editor.locator('[data-gallery]')).toHaveCount(0)
  await page.getByRole('radio', { name: 'Markdown', exact: true }).click()
  await expect(page.getByPlaceholder('Enter body text, Markdown supported; paste or drag images here')).toHaveValue('')
  await page.getByRole('radio', { name: 'Editor', exact: true }).click()
  await expect(editor.locator(':scope > p')).toHaveCount(1)
  await expect(editor.locator('[data-gallery]')).toHaveCount(0)
  await editor.click()
  await page.screenshot({ path: testInfo.outputPath('empty-editor.png') })
})

for (const canModerate of [false, true]) test(`hides another author's edit history (moderator=${canModerate})`, async ({ page }) => {
  let requests = 0
  await page.route('**/api/forum/posts/revisions**', route => { requests++; return route.fulfill({ json: { code: 0, result: {} } }) })
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...topicPage,
    layout: { ...topicPage.layout, viewer: { ...topicPage.layout.viewer, id: 99, canAccessAdmin: canModerate, isModerator: canModerate } },
    props: {
      ...topicPage.props,
      permissions: { ...topicPage.props.permissions, isOwnTopic: false, canModerateTopic: canModerate },
      postStream: { ...topicPage.props.postStream, posts: topicPage.props.postStream.posts.map(post => ({ ...post, isOwnPost: false, canModerate })) },
    },
  } }))
  await page.goto('/p/test/60?lang=en')
  await expect(page.getByRole('heading', { name: 'Topic detail' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'View edit history' })).toHaveCount(0)
  expect(requests).toBe(0)
})

test('uses a fresh ALTCHA proof for password recovery', async ({ page }) => {
  await page.route('**/__goose_page/login**', route => route.fulfill({ json: {
    ...homePage, component: 'auth.login', url: '/login', props: {
      initialMode: 'login', oauthProviders: [], registrationCaptcha: 'altcha',
    },
  } }))
  // A low-cost Go-issued challenge. The browser runs the real ALTCHA worker.
  await page.route('**/api/altcha-challenge?action=forgot', route => route.fulfill({ json: {
    parameters: {
      algorithm: 'PBKDF2/SHA-256', cost: 1000, keyLength: 32, data: { action: 'forgot' },
      nonce: '05ddbe4d7a8aa25ab533d5e86af41eec', salt: 'c1c5bbe1ccafc394d24a7fc4f72bd17d',
      keyPrefix: 'cb489a9d995ed6741dfc726dafc6b3b2', keySignature: 'f40d4c24672619181aeefa20fdcb31b7d6e2b931feb9e339d9de8ce963472591',
    },
    signature: '829e8a34fd24a020b4b9edd95993b742a85a7c47c129f0b283b6a847111bfcbb',
  } }))
  const requests: Array<{ email: string; captchaToken: string }> = []
  await page.route('**/api/forgot-password', route => {
    requests.push(route.request().postDataJSON())
    return route.fulfill({ json: { code: 1, messageCode: 'auth.captcha.invalid' } })
  })
  await page.goto('/login?lang=en')
  await page.getByRole('button', { name: /forgot password/i }).click()
  await expect(page.getByLabel('Captcha', { exact: true })).toHaveCount(0)
  await page.getByLabel('Registered email').fill('pending@example.com')
  const widget = page.locator('altcha-widget')
  await expect(widget.getByRole('checkbox')).toBeChecked()
  await page.getByRole('button', { name: 'Send reset email' }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  expect(requests).toHaveLength(1)
  expect(requests[0].email).toBe('pending@example.com')
  expect(JSON.parse(Buffer.from(requests[0].captchaToken, 'base64').toString())).toMatchObject({
    challenge: { parameters: { data: { action: 'forgot' } } }, solution: { counter: 2 },
  })
  await expect(widget.getByRole('checkbox')).not.toBeChecked()
})

for (const provider of ['hcaptcha', 'recaptcha_v2', 'recaptcha_v3']) {
  for (const action of ['login', 'register', 'forgot']) test(`submits the ${provider} ${action} proof`, async ({ page }) => {
    await page.route('**/__goose_page/login**', route => route.fulfill({ json: {
      ...homePage, component: 'auth.login', url: '/login', props: {
        initialMode: action, redirectUrl: '/', oauthProviders: [],
        registrationCaptcha: provider, captchaSiteKey: 'public-key',
      },
    } }))
    // Exercise the real widget adapters without contacting a provider or requiring a live key.
    await page.route(/^https:\/\/(?:[^/]+\.hcaptcha\.com|www\.google\.com)\/.*api\.js/, route => {
      const callback = new URL(route.request().url()).searchParams.get('onload')
      return route.fulfill({ contentType: 'text/javascript', body: `
        window.${provider === 'hcaptcha' ? 'hcaptcha' : 'grecaptcha'} = {
          ready: cb => cb(), execute: async (key, opts) => key + ':' + opts.action,
          render: (el, options) => {
            const button = document.createElement('button');
            button.type = 'button'; button.textContent = 'Complete test challenge';
            button.onclick = () => options.callback('widget-token');
            el.appendChild(button); return 1;
          },
          getResponse: () => 'widget-token', getRespKey: () => 'test-key', reset() {}, remove() {}
        };
        document.currentScript.addEventListener('load', () => window[${JSON.stringify(callback)}]?.(), { once: true });
      ` })
    })
    if (action === 'login') {
      const { publicKey } = generateKeyPairSync('rsa', { modulusLength: 2048 })
      await page.route('**/api/login-public-key', route => route.fulfill({ json: { code: 0, result: {
        publicKey: publicKey.export({ type: 'spki', format: 'pem' }), serverTs: Date.now(),
      } } }))
    }
    let submitted: unknown
    await page.route(`**/api/${action === 'forgot' ? 'forgot-password' : action}`, route => {
      submitted = route.request().postDataJSON()
      return route.fulfill({ json: { code: 1, messageCode: 'auth.email.exists' } })
    })
    await page.goto(`/login?mode=${action}&lang=en`)
    if (action === 'forgot') {
      await page.getByLabel('Registered email').fill('pending@example.com')
    } else {
      await page.getByLabel(action === 'login' ? 'Username or email' : 'Username', { exact: true }).fill('pending-user')
      await page.getByLabel('Password', { exact: true }).fill('password123')
    }
    if (action === 'register') {
      await page.getByLabel('Email', { exact: true }).fill('pending@example.com')
      await page.getByLabel('Confirm password').fill('password123')
      await page.getByLabel('I have read and agree to the terms and privacy policy').check()
    }
    if (provider === 'recaptcha_v3') {
      await expect.poll(() => page.evaluate(() => 'grecaptcha' in window)).toBe(true)
    } else {
      await page.getByRole('button', { name: 'Complete test challenge' }).click()
    }
    await page.getByRole('button', { name: { register: 'Create account', login: 'Log in', forgot: 'Send reset email' }[action] }).click()
    await expect.poll(() => submitted).toMatchObject({ captchaToken: provider === 'recaptcha_v3' ? `public-key:${action}` : 'widget-token' })
  })
}

test('topic code blocks copy only their own source', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  const source = '  const value = "<ok>";\n\n'
  const post = { ...topicPage.props.postStream.posts[0], renderedContent: '<p><code>inline</code></p><pre><code>plain</code></pre><pre><code class="language-js">  const value = "&lt;ok&gt;";\n\n</code></pre>' }
  await page.route('**/__goose_page/**', route => route.fulfill({ json: { ...topicPage, props: { ...topicPage.props, postStream: { ...topicPage.props.postStream, posts: [post] } } } }))
  await page.goto('/p/test/60?lang=en')
  const buttons = page.getByRole('button', { name: 'Copy code', exact: true })
  await expect(buttons).toHaveCount(2)
  const singleLine = page.locator('pre').filter({ hasText: 'plain' })
  const verticalOffset = await singleLine.evaluate(pre => {
    const button = pre.querySelector('button')!.getBoundingClientRect()
    const block = pre.getBoundingClientRect()
    return Math.abs(button.top + button.height / 2 - block.top - block.height / 2)
  })
  expect(verticalOffset).toBeLessThan(1)
  const button = buttons.last()
  const block = page.locator('pre').filter({ has: page.locator('code.language-js') })
  await expect(block.locator('.gf-code-copy-overlay')).toHaveCSS('height', '0px')
  if (await page.evaluate(() => matchMedia('(hover: hover)').matches)) {
    await expect(button).toHaveCSS('opacity', '0')
    await button.focus()
    await expect(button).toHaveCSS('opacity', '1')
    await button.blur()
    await block.hover()
  }
  await expect(button).toHaveCSS('opacity', '1')
  await button.click()
  await expect(page.getByRole('button', { name: 'Copied', exact: true })).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(source)
})

test('a direct floor link opens at the requested reply with earlier replies ready to read', async ({ page, isMobile }) => {
  if (!isMobile) await page.setViewportSize({ width: 1440, height: 900 })
  const url = '/p/post/60/99'
  const posts = Array.from({ length: 20 }, (_, index) => ({
    ...topicPage.props.postStream.posts[0], id: 1081 + index, postNo: 81 + index,
    renderedContent: `<p>Floor ${81 + index}</p>`,
  }))
  const payload = { ...topicPage, url, props: { ...topicPage.props,
    topic: { ...topicPage.props.topic, maxPostNo: 100, replyCount: 99 },
    postStream: { ...topicPage.props.postStream, posts, anchorPostId: 1099, beforePostNo: 81, afterPostNo: 100, maxPostNo: 100, total: 100, hasBefore: true, hasAfter: false },
  } }
  await page.route('**/__goose_page/**', route => route.fulfill({ json: new URL(route.request().url()).pathname.endsWith(url) ? payload : homePage }))
  await page.goto(url + '?lang=en' + (isMobile ? '' : '#post-1099'))
  await expect(page.locator('[data-post-no="99"]')).toBeInViewport()
  if (isMobile) await expect(page.getByRole('button', { name: 'Reply position', exact: true })).toContainText('99 / 100')
  else await expect(page.getByRole('slider', { name: 'Reply position' })).toHaveAttribute('aria-valuenow', '99')
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: 'instant' }))
  await expect(page.locator('[data-post-no="81"]')).toBeInViewport()
  await page.getByRole('link', { name: 'GooseForum', exact: true }).first().click()
  await expect(page).toHaveURL(/\/(?:\?.*)?$/)
  await page.goBack()
  await expect(page.locator('[data-post-no="81"]')).toBeInViewport()
})

test('author can close and reopen a discussion from the topic page', async ({ page }) => {
  let closed = false
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...topicPage, props: {
      ...topicPage.props,
      topic: { ...topicPage.props.topic, discussionClosed: closed, discussionClosedByAuthor: closed },
      permissions: { ...topicPage.props.permissions, isOwnTopic: true, canPost: !closed, canCloseDiscussion: !closed, canReopenDiscussion: closed },
    },
  } }))
  await page.route('**/api/forum/moderation/topic-discussion', route => {
    expect(route.request().postDataJSON()).toEqual({ topicId: 60, action: closed ? 'reopen' : 'close' })
    closed = !closed
    return route.fulfill({ json: { code: 0, result: true } })
  })
  await page.goto('/p/test/60?lang=en')
  const close = page.getByRole('button', { name: 'Close discussion', exact: true })
  await close.focus()
  await expect(page.getByRole('tooltip')).toHaveText('Close discussion')
  await close.click()
  await expect(page.getByRole('dialog')).not.toContainText('Only moderators can reopen it.')
  await page.getByRole('dialog').getByRole('button', { name: 'Close discussion', exact: true }).click()
  await expect(page.getByText('The author closed this discussion.')).toBeVisible()
  await expect(page.getByText('All replies shown')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Reply to topic', exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Reopen discussion' }).click()
  await expect(page.getByText('Discussion reopened.', { exact: true })).toBeVisible()
  await expect(page.getByText('The author closed this discussion.')).toHaveCount(0)
  await expect(page.getByText('All replies shown')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Reply to topic', exact: true }).first()).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true)
})

test('moderator takes over an author closure from the end of the discussion', async ({ page }) => {
  let state: 'author' | 'manager' | 'open' = 'author'
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...topicPage, props: { ...topicPage.props,
      topic: { ...topicPage.props.topic, discussionClosed: state !== 'open', discussionClosedByAuthor: state === 'author' },
      permissions: { ...topicPage.props.permissions, isOwnTopic: false, canPost: state === 'open', managerClose: state === 'open',
        canCloseDiscussion: state === 'open', canReopenDiscussion: state !== 'open', canTakeOverDiscussion: state === 'author' },
    },
  } }))
  await page.route('**/api/forum/moderation/topic-discussion', route => {
    const { action } = route.request().postDataJSON()
    expect(action).toBe(state === 'author' ? 'takeOver' : 'reopen')
    state = action === 'takeOver' ? 'manager' : 'open'
    return route.fulfill({ json: { code: 0, result: true } })
  })
  await page.goto('/p/test/60?lang=en')
  await page.getByRole('button', { name: 'Take over', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('The author will no longer be able to reopen this discussion.')
  await dialog.getByRole('button', { name: 'Take over' }).click()
  await expect(page.getByText('Discussion closed', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Take over' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Reopen discussion' }).click()
  await page.getByRole('button', { name: 'Close discussion', exact: true }).click()
  await expect(dialog).toContainText('Only moderators can reopen it.')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
})

test('readers see a static lock on a closed discussion', async ({ page }) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...topicPage, props: { ...topicPage.props,
      topic: { ...topicPage.props.topic, discussionClosed: true },
      permissions: { isOwnTopic: false, canPost: false, canModerateTopic: false },
    },
  } }))
  await page.goto('/p/test/60?lang=en')
  await expect(page.getByRole('img', { name: 'Discussion closed', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: /Reopen discussion|Close discussion|Take over/ })).toHaveCount(0)
})

test('independently accepts and revokes multiple answers on a closed question', async ({ page, isMobile }) => {
  const first = topicPage.props.postStream.posts[0]
  const replies = [2, 3].map(postNo => ({ ...first, id: 60 + postNo, postNo, isOwnPost: postNo === 2, renderedContent: '<p>Reply</p>' }))
  const accepted = new Set<number>()
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...topicPage, props: {
      ...topicPage.props,
      topic: { ...topicPage.props.topic, isQuestion: true, discussionClosed: true, maxPostNo: 3 },
      permissions: { ...topicPage.props.permissions, canPost: false, canManageAnswers: true },
      postStream: { ...topicPage.props.postStream, posts: [first, ...replies], total: 3, maxPostNo: 3, afterPostNo: 3 },
      answers: Array.from(accepted, postId => ({ postId, postNo: postId - 60, excerpt: 'Answer excerpt' })),
    },
  } }))
  await page.route('**/api/forum/topics/question', route => {
    const { action, postId } = route.request().postDataJSON()
    if (action === 'accept') accepted.add(postId)
    else accepted.delete(postId)
    return route.fulfill({ json: { code: 0, result: true } })
  })
  await page.goto('/p/test/60?lang=en')
  const summary = page.locator('[data-post-no="1"] section').filter({ has: page.getByRole('heading', { name: /Accepted answer/ }) })
  const answer = summary.getByRole('link')
  const row = page.locator('[data-post-no="2"]')
  const accept = row.locator('header').getByRole('button', { name: 'Accept answer' })
  await expect(row.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
  await expect(row.locator('[data-slot="post-body"] button')).toHaveCount(0)
  if (isMobile) {
    const box = await accept.boundingBox()
    expect(box?.width).toBeGreaterThanOrEqual(44)
    expect(box?.height).toBeGreaterThanOrEqual(44)
  } else {
    await accept.focus()
    await expect(page.getByRole('tooltip', { name: 'Accept answer' })).toBeVisible()
  }
  await accept.click()
  await expect(answer).toHaveAttribute('href', '/p/post/60/2#post-62')
  const previous = page.locator('[data-post-no="2"] header')
  await expect(previous.getByText('Accepted', { exact: true }).filter({ visible: true })).toBeVisible()
  const third = page.locator('[data-post-no="3"] header')
  await third.getByRole('button', { name: 'Accept answer' }).click()
  await expect(summary.getByRole('heading')).toHaveAccessibleName('Accepted answers 2')
  await expect(answer).toHaveCount(2)
  await expect(answer.nth(1)).toHaveAttribute('href', '/p/post/60/3#post-63')
  await previous.getByRole('button', { name: 'Unaccept answer' }).click()
  await expect(answer).toHaveCount(1)
  await expect(answer).toHaveAttribute('href', '/p/post/60/3#post-63')
  await third.getByRole('button', { name: 'Unaccept answer' }).click()
  await expect(answer).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Reply to topic', exact: true })).toHaveCount(0)
})

test('floor links reuse mounted replies and fetch only an absent answer window', async ({ page }) => {
  const first = topicPage.props.postStream.posts[0]
  const reply = (postNo: number) => ({ ...first, postNo, id: 60 + postNo, renderedContent: '<p>Reply</p>' })
  const answers = [3, 39, 40].map(postNo => ({ postNo, postId: 60 + postNo, excerpt: `Answer ${postNo}` }))
  const stream = { ...topicPage.props.postStream, posts: [first, { ...reply(2), renderedContent: '<p>A long reply</p>'.repeat(80) }, reply(3)], afterPostNo: 3, total: 40, maxPostNo: 40 }
  let pageReads = 0
  const windowReads: number[] = []
  await page.route('**/__goose_page/**', route => {
    if (!new URL(route.request().url()).pathname.includes('/p/')) return route.fulfill({ json: homePage })
    pageReads++
    return route.fulfill({ json: { ...topicPage, props: { ...topicPage.props, postStream: stream, answers } } })
  })
  let release!: () => void
  const pending = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/forum/posts/window**', async route => {
    windowReads.push(Number(new URL(route.request().url()).searchParams.get('anchorPostNo')))
    await pending
    return route.fulfill({ json: { code: 0, result: { ...stream, posts: [reply(38), reply(40)], beforePostNo: 38, afterPostNo: 40, hasBefore: true } } })
  })
  await page.goto('/')
  await page.goto('/p/test/60?lang=en')
  const floor = page.locator('[data-post-no="2"] header a:visible').filter({ hasText: /^#2$/ })
  await floor.scrollIntoViewIfNeeded()
  const scroll = await page.evaluate(() => scrollY)
  await floor.click()
  await expect(page).toHaveURL(/\/2#post-62$/)
  expect(await page.evaluate(() => scrollY)).toBe(scroll)
  await expect(page.locator('#post-63')).not.toBeInViewport()
  await page.getByRole('link', { name: '#3 Answer 3', exact: true }).click()
  await expect(page).toHaveURL(/\/3#post-63$/)
  await expect(page.locator('#post-63')).toBeInViewport()
  expect(windowReads).toEqual([])
  const missing = page.getByRole('link', { name: '#39 Answer 39', exact: true })
  await missing.dblclick()
  await expect.poll(() => windowReads).toEqual([39])
  release()
  await expect(page.getByText('The original reply is unavailable', { exact: true })).toBeVisible()
  await expect(page).toHaveURL(/\/3#post-63$/)
  await page.getByRole('link', { name: '#40 Answer 40', exact: true }).click()
  await expect(page).toHaveURL(/\/40#post-100$/)
  await expect(page.locator('#post-100')).toBeInViewport()
  expect(windowReads).toEqual([39, 40])
  expect(pageReads).toBe(1)
  await page.goBack()
  await expect(page).toHaveURL(/\/$/)
})

test('expands accepted answer excerpts and keeps their original floor links', async ({ page }) => {
  const answers = [2, 4, 6, 8, 10].map(postNo => ({ postNo, postId: 60 + postNo, excerpt: 'Answer '.repeat(60) }))
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    ...topicPage, props: { ...topicPage.props, topic: { ...topicPage.props.topic, isQuestion: true }, answers },
  } }))
  await page.goto('/p/test/60?lang=en')
  const summary = page.locator('[data-post-no="1"] section').filter({ has: page.getByRole('heading', { name: 'Accepted answers 5' }) })
  await expect(summary.getByRole('link')).toHaveCount(3)
  await summary.getByRole('button', { name: 'Show 2 more' }).click()
  await expect(summary.getByRole('link')).toHaveCount(5)
  await expect(summary.getByRole('link').last()).toHaveAttribute('href', '/p/post/60/10#post-70')
  await summary.getByRole('button', { name: 'Show less' }).click()
  await expect(summary.getByRole('link')).toHaveCount(3)
  await expect(summary.getByRole('button')).toHaveAttribute('aria-expanded', 'false')
})

test('inherits question mode from the main category at publication and filters the topic list', async ({ page }) => {
  await page.route('**/__goose_page/publish*', route => route.fulfill({ json: {
    ...publishPage, props: { ...publishPage.props, categories: publishPage.props.categories.map(c => ({ ...c, isQuestion: true })) },
  } }))
  await page.goto('/publish?lang=en')
  await expect(page.getByLabel('Topic type')).toHaveCount(0)
  await page.getByPlaceholder('Enter topic title').fill('A question')
  await page.getByRole('button', { name: 'Coding' }).click()
  await expect(page.getByText('You can accept a reply after publishing.', { exact: false })).toBeVisible()
  await page.getByRole('textbox', { name: 'Write and format the body directly' }).fill('What is the answer?')
  const write = page.waitForRequest(request => request.method() === 'POST' && request.postDataJSON()?.title === 'A question')
  await page.getByRole('button', { name: 'Publish topic' }).click()
  const input = (await write).postDataJSON()
  expect(input.categoryId).toEqual([4])
  expect(input).not.toHaveProperty('topicType')
  await page.route(url => url.pathname === '/__goose_page/', route => {
    const url = new URL(route.request().url())
    return route.fulfill({ json: { ...homePage, url: '/' + url.search } })
  })
  await page.goto('/?lang=en')
  await page.getByLabel('Topic type').selectOption('unsolved')
  await expect(page).toHaveURL(/qa=unsolved/)
})

test('reading registration agreements keeps the form and consent unchanged', async ({ page }) => {
  await page.route('**/__goose_page/login**', route => route.fulfill({ json: {
    ...homePage, component: 'auth.login', url: '/login?mode=register&lang=en',
    props: { initialMode: 'register', redirectUrl: '/', oauthProviders: [], registrationCaptcha: 'none',
      agreementTitles: { en: { terms: 'Terms of service', privacy: 'Privacy policy' } } },
  } }))
  for (const [path, title] of [['terms', 'Terms of service'], ['privacy', 'Privacy policy']]) {
    await page.context().route(`**/${path}?lang=en`, route => route.fulfill({
      contentType: 'text/html',
      body: `<h1>${title}</h1><p data-content-variant="post">Community rules</p>`,
    }))
  }
  await page.goto('/login?mode=register&lang=en')
  await page.getByLabel('Username', { exact: true }).fill('reader')
  const opened = page.waitForEvent('popup')
  await page.getByRole('link', { name: 'Terms of service' }).click()
  const terms = await opened
  await expect(terms.getByRole('heading', { name: 'Terms of service' })).toBeVisible()
  await expect(terms.locator('[data-content-variant="post"]')).toHaveText('Community rules')
  await terms.close()
  await expect(page.getByLabel('Username', { exact: true })).toHaveValue('reader')
  await expect(page.locator('#register-terms')).not.toBeChecked()
  await page.locator('label[for="register-terms"]').click({ position: { x: 2, y: 5 } })
  await expect(page.locator('#register-terms')).toBeChecked()
  const privacyOpened = page.waitForEvent('popup')
  await page.getByRole('link', { name: 'Privacy policy' }).click()
  const privacy = await privacyOpened
  await expect(privacy.getByRole('heading', { name: 'Privacy policy' })).toBeVisible()
  await expect(privacy.locator('[data-content-variant="post"]')).toHaveText('Community rules')
  await privacy.close()
  await expect(page.locator('#register-terms')).toBeChecked()
})

test('edits registration agreements on their own settings page', async ({ page }) => {
  const agreements = {
    en: { terms: { title: 'Terms', body: 'Terms text' }, privacy: { title: 'Privacy', body: 'Privacy text' } },
    ja: { terms: { title: '利用規約', body: '本文' }, privacy: { title: 'プライバシー', body: '本文' } },
  }
  await page.route('**/api/admin/registration-agreements', route => route.fulfill({ json: {
    code: 0, result: { defaultLocale: 'en', agreements },
  } }))
  await page.route('**/api/admin/save-registration-agreement', route => route.fulfill({ json: { code: 0 } }))
  await page.goto('/admin/settings/registration-agreements?lang=en')
  await expect(page.getByRole('heading', { name: 'Registration agreements' })).toBeVisible()
  await page.getByLabel('Agreement language').selectOption('ja')
  await page.getByRole('button', { name: 'プライバシー' }).click()
  await page.getByLabel('Document title').fill('個人情報の取扱い')
  const saved = page.waitForRequest('**/api/admin/save-registration-agreement')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  expect((await saved).postDataJSON()).toEqual({
    locale: 'ja', kind: 'privacy', document: { title: '個人情報の取扱い', body: '本文' },
  })
})

test('keeps agreement text selection across visual, source and preview modes', async ({ page }) => {
  const body = '第一段\n\n**服务条款**和[隐私政策](https://example.org/privacy)'
  await page.route('**/api/admin/registration-agreements', route => route.fulfill({ json: {
    code: 0, result: { defaultLocale: 'zh', agreements: { zh: {
      terms: { title: '服务条款', body }, privacy: { title: '隐私政策', body: '' },
    } } },
  } }))
  await page.route('**/api/admin/agreement-preview', route => route.fulfill({ json: { code: 0, result: '<p>服务条款</p>' } }))
  await page.goto('/admin/settings/registration-agreements?lang=en')
  const mode = (name: string) => page.getByRole('radio', { name, exact: true })
  await mode('Markdown').click()
  const source = page.locator('textarea')
  const start = body.indexOf('服务') + 1
  await source.evaluate((field, start) => {
    field.focus()
    field.setSelectionRange(start, start + 2, 'backward')
  }, start)
  await mode('Visual').click()
  await expect.poll(() => page.evaluate(() => window.getSelection()?.toString())).toBe('务条')
  await mode('Preview').click()
  await mode('Markdown').click()
  await expect.poll(() => source.evaluate(field => [field.selectionStart, field.selectionEnd, field.selectionDirection])).toEqual([start, start + 2, 'backward'])
  // The destination is invisible in visual mode. Its nearest visible
  // boundary is immediately after the link label.
  await source.evaluate(field => {
    const position = field.value.indexOf("example.org") + 3
    field.focus()
    field.setSelectionRange(position, position)
  })
  await mode('Visual').click()
  await expect.poll(() => page.evaluate(() => {
    const selection = window.getSelection()
    if (!selection?.isCollapsed || !selection.anchorNode) return ''
    const range = selection.getRangeAt(0).cloneRange()
    const paragraph = selection.anchorNode.parentElement?.closest('p')
    if (!paragraph) return ''
    range.setStart(paragraph, 0)
    return range.toString()
  })).toBe('服务条款和隐私政策')

})

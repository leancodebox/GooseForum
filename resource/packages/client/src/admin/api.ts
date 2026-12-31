import type { GooseHttpClient } from '../http/client.js'
import type { ImageUploadInitResult } from '../api/types.js'
import { uploadImage, type ImageUploadPolicy } from '../api/image-upload.js'
import type { GooseAdminApi } from './types.js'

const post = <T>(http: GooseHttpClient, path: string, json: unknown = {}) =>
  http.request<T>(path, { method: 'POST', json })

export function createAdminApi(http: GooseHttpClient, uploads: ImageUploadPolicy = {}): GooseAdminApi {
  const storagePath = '/api/admin/storage'
  const connections = storagePath + '/connections'
  return {
    themes: {
      list: () => http.request('/api/admin/appearance'),
      resync: () => post(http, '/api/admin/appearance/resync'),
      inspect(file, digest) {
        const body = new FormData()
        body.append('file', file)
        body.append('kind', digest ? 'plugin' : 'theme')
        if (digest) body.append('digest', digest)
        return http.request('/api/admin/appearance/inspect', { method: 'POST', body })
      },
      check: (action, digest, generation) => post(http, '/api/admin/appearance/check', { action, digest, generation }),
      install(file, generation, expectedDigest) {
        const body = new FormData()
        body.append('generation', String(generation))
        body.append('expectedDigest', expectedDigest)
        body.append('file', file)
        return http.request('/api/admin/appearance/install', { method: 'POST', body })
      },
      profile: digest => http.request('/api/admin/appearance/profile?digest=' + encodeURIComponent(digest)),
      saveProfile: input => post(http, '/api/admin/appearance/profile', input),
      plugins: digest => http.request('/api/admin/appearance/plugins?digest=' + encodeURIComponent(digest)),
      installPlugin(digest, generation, file, expectedDigest) {
        const body = new FormData()
        body.append('file', file)
        body.append('digest', digest)
        body.append('generation', String(generation))
        body.append('expectedDigest', expectedDigest)
        return http.request('/api/admin/appearance/plugins/install', { method: 'POST', body })
      },
      savePlugin: edit => post(http, '/api/admin/appearance/plugins', edit),
      change: (action, digest, generation) => post(http, '/api/admin/appearance/' + action, { digest, generation }),
    },
    storage: {
      overview: () => http.request(storagePath + '/settings'),
      save: (id, json) => http.request(id ? connections + '/' + encodeURIComponent(id) : connections, { method: id ? 'PATCH' : 'POST', json }),
      select: (json) => http.request(storagePath + '/settings', { method: 'PUT', json }),
      archive: (id, revision) => post(http, connections + '/' + encodeURIComponent(id) + '/archive', { revision }),
      restore: (id, revision) => post(http, connections + '/' + encodeURIComponent(id) + '/restore', { revision }),
      async test(id, browser = false) {
        const path = connections + '/' + encodeURIComponent(id) + '/test'
        if (!browser) return post<boolean>(http, path)
        const probe = await post<true | Required<Pick<ImageUploadInitResult, 'name' | 'upload'>>>(http, path + '?browser=true')
        if (probe === true) return false
        const { name, upload } = probe
        let uploaded = false
        try {
          const response = await http.fetch(upload.url, {
            method: 'PUT', headers: upload.headers, body: name,
            credentials: 'omit', signal: AbortSignal.timeout(20000),
          })
          uploaded = response.ok
        } catch {
          // A blocked CORS response can still mean the object was written.
        }
        await post(http, path + '/finish', { name, uploaded })
        return uploaded
      },
    },
	trust: {
		settings: () => http.request('/api/admin/get-trust-settings'),
		saveSettings: (settings) => post(http, '/api/admin/save-trust-settings', { settings }),
		user: (userId) => http.request('/api/admin/user-trust-level', { query: { userId } }),
		setUser: (input) => post(http, '/api/admin/set-user-trust-level', input),
		history: (userId, after) => http.request('/api/admin/user-trust-level-history', { query: { userId, after } }),
	},
    dashboard: {
      nodes: () => http.request('/api/admin/cluster/nodes'),
      statistics: () => http.request('/api/forum/get-site-statistics'),
      traffic: (startDate, endDate) => post(http, '/api/admin/traffic-overview', { startDate, endDate }),
      version: () => http.request('/api/admin/server-version'),
      releases: async () => {
        const response = await http.fetch('https://api.github.com/repos/leancodebox/GooseForum/releases', { headers: { Accept: 'application/vnd.github+json' } })
        if (!response.ok) throw new Error(`GitHub releases request failed with HTTP ${response.status}`)
        return response.json()
      },
    },
    settings: {
      site: () => http.request('/api/admin/site-settings'),
      saveSite: (settings) => post(http, '/api/admin/save-site-settings', { settings }),
      chrome: () => http.request('/api/admin/site-chrome'),
      saveChrome: (settings) => post(http, '/api/admin/save-site-chrome', { settings }),
      mail: () => http.request('/api/admin/mail-settings'),
      saveMail: (settings) => post(http, '/api/admin/save-mail-settings', { settings }),
      testMail: (settings, testEmail) => post(http, '/api/admin/test-mail-connection', { settings, testEmail }),
      ipLocation: () => http.request('/api/admin/ip-location'),
      saveIPLocation: body => http.request('/api/admin/ip-location', { method: 'POST', body }),
      previewIPLocation: body => http.request('/api/admin/ip-location/preview', { method: 'POST', body }),
      testIPLocation: ip => post(http, '/api/admin/ip-location/test', { ip }),
      security: () => http.request('/api/admin/security-settings'),
      saveSecurity: (settings) => post(http, '/api/admin/save-security-settings', { settings }),
      posting: () => http.request('/api/admin/posting-settings'),
      oneboxStatus: () => http.request('/api/admin/onebox-status'),
      agent: () => http.request('/api/admin/agent-settings'),
      saveAgent: (settings) => post(http, '/api/admin/save-agent-settings', { settings }),
      savePosting: (settings) => post(http, '/api/admin/save-posting-settings', { settings }),
      announcement: () => http.request('/api/admin/announcement'),
      templates: locale => post(http, '/api/admin/templates/list', {locale}),
      previewTemplate: (id, source, locale) => post(http, '/api/admin/templates/preview', {id, source, locale}),
      saveTemplate: (id, source, revision, reset) => post(http, '/api/admin/templates/save', {id, source, revision, reset}),
      testTemplate: (id, source, locale) => post(http, '/api/admin/templates/test', {id, source, locale}),
      agreements: () => http.request('/api/admin/registration-agreements'),
      saveAgreement: (locale, kind, document) => post(http, '/api/admin/save-registration-agreement', { locale, kind, document }),
      previewAgreement: (content, signal) => http.request('/api/admin/agreement-preview', { method: 'POST', json: { content }, signal }),
      previewAnnouncement: (content, signal) => http.request('/api/admin/announcement-preview', { method: 'POST', json: { content }, signal }),
      saveAnnouncement: (settings) => post(http, '/api/admin/save-announcement', { settings }),
      httpNotify: () => http.request('/api/admin/http-notify-settings'),
      topicSummary: () => http.request('/api/admin/topic-summary/settings'),
      saveTopicSummary: settings => post(http, '/api/admin/topic-summary/settings', { settings }),
      previewTopicSummary: (settings,content) => post(http, '/api/admin/topic-summary/preview', { settings,content }),
      ai: () => http.request('/api/admin/ai/settings'),
      saveAI: settings => post(http, '/api/admin/ai/settings', { settings }),
      aiModels: probe => post(http, '/api/admin/ai/models', probe),
      testAI: probe => post(http, '/api/admin/ai/test', probe),
      seo: () => http.request('/api/admin/seo-settings'),
      saveSEO: (enabled) => post(http, '/api/admin/save-seo-settings', { enabled }),
      testIndexNow: () => post(http, '/api/admin/test-indexnow', {}),
      saveHttpNotify: (settings) => post(http, '/api/admin/save-http-notify-settings', { settings }),
      sensitiveWordSettings: async () => {
        const { settings, hasToken } = await http.request<{ settings: import('./types.js').SensitiveWordSettings; hasToken: boolean }>('/api/admin/sensitive-word-settings')
        return { ...settings, hasToken }
      },
      saveSensitiveWordSettings: ({ hasToken: _hasToken, ...settings }, clearToken) => post(http, '/api/admin/save-sensitive-word-settings', { settings, clearToken }),
      sensitiveWords: async () => (await http.request<{ words: import('./types.js').SensitiveWord[] | null }>('/api/admin/sensitive-words')).words || [],
      saveSensitiveWord: async (word) => (await post<{ word: import('./types.js').SensitiveWord }>(http, '/api/admin/sensitive-word-save', { word })).word,
      deleteSensitiveWord: (id) => post(http, '/api/admin/sensitive-word-delete', { id }),
      oauth: () => http.request('/api/admin/oauth-settings'),
      saveOAuth: (settings) => post(http, '/api/admin/save-oauth-settings', { settings }),
      oidcStatus: () => http.request('/api/admin/oidc-provider'),
      saveOIDCStatus: (enabled) => post(http, '/api/admin/oidc-provider', { enabled }),
      rotateOIDCSigningKey: () => post(http, '/api/admin/oidc-provider/rotate-signing-key'),
      resetOIDCSigningKey: () => post(http, '/api/admin/oidc-provider/reset-signing-key'),
      deleteOIDCClient: (clientId) => post(http, '/api/admin/oidc-clients/delete', { clientId }),
      oidcClientGrants: (clientId, after, userId) => http.request('/api/admin/oidc-clients/grants', { query: { clientId, after, userId } }),
      revokeOIDCClientGrant: (clientId, userId) => post(http, '/api/admin/oidc-clients/revoke-grant', { clientId, userId }),
      oidcClients: () => http.request('/api/admin/oidc-clients'),
      createOIDCClient: (input) => post(http, '/api/admin/oidc-clients/create', input),
      updateOIDCClient: (client) => post(http, '/api/admin/oidc-clients/update', client),
      rotateOIDCClientSecret: (clientId) => post(http, '/api/admin/oidc-clients/rotate-secret', { clientId }),
    },
    audit: {
      authLogs: (input = {}) => http.request('/api/admin/auth-logs', { query: { ...input } }),
      records: (input) => post(http, '/api/admin/opt-record-page', input),
    },
    assets: {
      frames: () => http.request('/api/admin/frames'),
      saveFrame: (input) => post(http, '/api/admin/frame-save', input),
      frameHistory: (input) => post(http, '/api/admin/frame-history', input),
      frameRecipients: (input) => post(http, '/api/admin/frame-recipients', input),
      frameGrant: (input) => post(http, '/api/admin/frame-grant', input),
      badges: () => http.request('/api/admin/badges'),
      saveBadge: (badge) => post(http, '/api/admin/badge-save', badge),
      deleteBadge: (code) => post(http, '/api/admin/badge-delete', { code }),
      badgeRecipients: (input) => post(http, '/api/admin/badge-recipients', input),
      updateBadgeRecipient: (input) => post(http, '/api/admin/badge-recipient-update', input),
      files: (input) => post(http, '/api/admin/file-resources', input),
    },
    pages: {
      links: () => http.request('/api/admin/friend-links'),
      saveLinks: (groups) => post(http, '/api/admin/save-friend-links', { linksInfo: groups }),
      sponsors: () => http.request('/api/admin/sponsors'),
      saveSponsors: (config) => post(http, '/api/admin/save-sponsors', { sponsorsInfo: config }),
      uploadImage: (file) => uploadImage(http, file, {
        init: '/api/admin/img-upload/init',
        complete: '/api/admin/img-upload/complete',
        abort: '/api/admin/img-upload/abort',
        proxy: '/api/admin/img-upload',
      }, uploads),
    },
    topics: {
      list: (input) => post(http, '/api/admin/topics/list', input),
      reviewPosts: (input) => post(http, '/api/admin/posts/review-list', input),
      source: (topicId) => post(http, '/api/admin/topics/source', { topicId }),
      setProcessStatus: (topicId, processStatus) => post(http, '/api/admin/topics/edit', { topicId, processStatus }),
      delete: (topicId) => post(http, '/api/admin/topics/delete', { topicId }),
      setPin: (topicId, pinWeight) => post(http, '/api/admin/topics/pin-edit', { topicId, pinWeight }),
      setCategories: (topicId, categoryId) => post(http, '/api/admin/topics/categories-edit', { topicId, categoryId }),
      review: (kind, input) => post(http, `/api/admin/${kind === 'topic' ? 'topics' : 'posts'}/review`, input),
      reviewBatch: (kind, input) => post(http, `/api/admin/${kind === 'topic' ? 'topics' : 'posts'}/review-batch`, input),
    },
    users: {
      mfaStatus: (userId) => post(http, '/api/admin/user-mfa-status', { userId }),
      resetMFA: (userId, reason) => post(http, '/api/admin/user-mfa-reset', { userId, reason }),
	  restrictionHistory: (input) => http.request('/api/admin/user-restriction-history', { query: { ...input } }),
      lookup: (input) => post(http, '/api/admin/user-lookup', input),
      list: (input) => post(http, '/api/admin/user-list', input),
      edit: (input) => post(http, '/api/admin/user-edit', input),
      roles: () => http.request('/api/admin/get-all-role-item'),
      badgeOptions: (userId) => post(http, '/api/admin/user-badge-options', { userId }),
      saveBadges: (userId, badgeCodes) => post(http, '/api/admin/save-user-badges', { userId, badgeCodes }),
      registrationInvitations: (input) => http.request('/api/admin/registration-invitations', { query: input }),
      createRegistrationInvitation: (input) => post(http, '/api/admin/registration-invitations/create', input),
      revokeRegistrationInvitation: (id) => post(http, '/api/admin/registration-invitations/revoke', { id }),
      retryRegistrationInvitationEmail: (id) => post(http, '/api/admin/registration-invitations/retry-email', { id }),
    },
    roles: {
      list: (lang) => http.request('/api/admin/role-list', { method: 'POST', json: {}, query: { lang } }),
      permissions: (lang) => http.request('/api/admin/get-permission-list', { method: 'POST', json: {}, query: { lang } }),
      save: (input) => post(http, '/api/admin/role-save', input),
      delete: (id) => post(http, '/api/admin/role-delete', { id }),
    },
    accessGroups: {
      overview: () => post(http, '/api/admin/access-control/overview'),
      save: (input) => post(http, '/api/admin/access-group/save', input),
      delete: (id) => post(http, '/api/admin/access-group/delete', { id }),
      saveMember: (input) => post(http, '/api/admin/access-group/member-save', input),
      deleteMember: (groupId, memberId) => post(http, '/api/admin/access-group/member-delete', { groupId, memberId }),
      reviewApplication: (groupId, memberId, approve) => post(http, '/api/admin/access-group/application-review', { groupId, memberId, approve }),
    },
    categories: {
      list: () => post(http, '/api/admin/category-list'),
      save: (category) => post(http, '/api/admin/category-save', category),
      delete: (id) => post(http, '/api/admin/category-delete', { id }),
      access: () => post(http, '/api/admin/access-control/overview'),
      saveAccess: (categoryId, grants) => post(http, '/api/admin/category-access/save', { categoryId, grants }),
      addModerator: (categoryId, user) => post(http, '/api/admin/category-moderator-add', { categoryId, ...user }),
      deleteModerator: (id) => post(http, '/api/admin/category-moderator-delete', { id }),
    },
    moderators: {
      list: () => post(http, '/api/admin/global-moderator-list'),
      add: (user) => post(http, '/api/admin/global-moderator-add', user),
      delete: (id) => post(http, '/api/admin/global-moderator-delete', { id }),
    },
  }
}

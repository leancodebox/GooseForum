import { GooseClientError, GooseProtocolError } from '../http/error.js'
import { appendQuery, type GooseHttpClient } from '../http/client.js'
import type { GooseSiteApi, OIDCConsentDetails, OIDCConsentResult } from './types.js'
import { uploadImage, type ImageUploadPolicy } from './image-upload.js'
import { siteApiRoutes } from './routes.js'
import { protocolRoutes } from './protocol-routes.js'

type SiteApiRouteName = keyof typeof siteApiRoutes
const route = (name: SiteApiRouteName) => siteApiRoutes[name][1]

const post = <T>(http: GooseHttpClient, path: string, json?: unknown, init: RequestInit = {}) =>
  http.request<T>(path, { ...init, method: 'POST', json })

const postWithMeta = <T>(http: GooseHttpClient, path: string, json?: unknown) =>
  http.requestWithMeta<T>(path, { method: 'POST', json })

export function createSiteApi(http: GooseHttpClient, uploads: ImageUploadPolicy = {}): GooseSiteApi {
  return {
    async events(notifications, signal, known) {
      const url = appendQuery(route('siteEvents'), { notifications, ...known })
      const response = await http.fetch(url, { signal, cache: 'no-store', headers: { Accept: 'application/json' } })
      if (!response.ok) throw new GooseClientError(`Site events returned HTTP ${response.status}`, { status: response.status })
      // Older nodes may ignore viewerId during a rolling release.
      if (known?.viewerId !== undefined && response.headers.get('X-Goose-Event-Viewer') !== String(known.viewerId)) {
        throw new GooseProtocolError('Site events did not confirm the requested viewer', { status: response.status })
      }
      const payload = await response.json()
      if (!Array.isArray(payload)) {
        throw new GooseProtocolError('Expected an array of site events', { status: response.status })
      }
      return payload
    },
    status: (signal) => http.request(route('siteStatus'), { signal, cache: 'no-store' }),
    attachments: {
      policy: () => http.request('/file/attachments/policy'),
      upload: (file) => { const body = new FormData(); body.append('file', file); return http.request('/file/attachments', { method: 'POST', body }); },
      cancel: (id) => http.request(`/file/attachments/${id}`, { method: 'DELETE' }),
    },
    accessGroups: {
      list: () => http.request(route('accessGroupsList')),
      apply: (groupId) => post(http, route('accessGroupsApply'), { groupId }),
      managed: () => http.request(route('accessGroupsManaged')),
      review: (groupId, memberId, approve) => post(http, route('accessGroupsReview'), { groupId, memberId, approve }),
    },
    posts: {
      preview: (content, sourceVersion, signal, cardsOnly, editPostId) => post(http, route('postsPreview'), { content, sourceVersion, cardsOnly, editPostId }, { signal }),
      create: (input) => post(http, route('postsCreate'), { replyToPostId: 0, ...input }),
      update: (input) => post(http, route('postsUpdate'), input),
      delete: (postId) => post(http, route('postsDelete'), { postId }),
      window: (input) => http.request(route('postsWindow'), { query: {
        topicId: input.topicId,
        anchorPostId: input.anchorPostId,
        anchorPostNo: input.anchorPostNo,
        beforePostNo: input.beforePostNo,
        afterPostNo: input.afterPostNo,
        limit: input.limit,
      } }),
      revisions: (postId, cursor = 0, limit = 20) => http.request(route('postsRevisions'), { query: { postId, cursor, limit } }),
      revision: (postId, revisionNo) => http.request(route('postsRevision'), { query: { postId, revisionNo } }),
    },
    topics: {
      like: (topicId, action) => post(http, route('topicsLike'), { topicId, action }),
      bookmark: (topicId, action) => post(http, route('topicsBookmark'), { topicId, action }),
      watch: (topicId, action) => post(http, route('topicsWatch'), { topicId, action }),
      setStatus: (topicId, topicStatus) => post(http, route('topicsStatus'), { topicId, topicStatus }),
      write: (input) => post(http, route('topicsWrite'), input),
      writeReviewed: (input) => post(http, route('topicsWrite'), { ...input, returnReview: true }),
    },
    moderation: {
      question: (topicId, action, postId) => post(http, route('question'), {topicId, action, postId}),
      setDiscussion: (topicId, action) => post(http, route('moderationDiscussion'), { topicId, action }),
      setTopicStatus: (topicId, action) => post(http, route('moderationTopicStatus'), { topicId, action }),
      setPostStatus: (postId, action) => post(http, route('moderationPostStatus'), { postId, action }),
      report: (targetType, targetId, reason, note) => post(http, route('moderationReport'), { targetType, targetId, reason, note }),
      reports: (cursor = 0, pageSize = 20, status = 'open') => post(http, route('moderationReports'), { cursor, pageSize, status }),
      setReportStatus: (id, action) => post(http, route('moderationReportStatus'), { id, action }),
      logs: (cursor = 0, pageSize = 20) => post(http, route('moderationLogs'), { cursor, pageSize }),
    },
    notifications: {
      list: (filter, cursor = 0, limit = 20) => http.request(route('notificationsList'), { query: { filter, cursor, limit } }),
      markRead: (notificationId) => post(http, route('notificationsMarkRead'), { notificationId }, { keepalive: true }),
      markAllRead: () => post(http, route('notificationsMarkAllRead')),
    },
    users: {
		trustLevel: () => http.request('/api/trust-level'),
      mentions: (query) => http.request(route('mentionUsers'), { query: { query } }),
      card: (userId) => http.request(route('userCard'), { query: { userId } }),
      follow: (userId, following) => post(http, route('userFollow'), { id: userId, action: following ? 2 : 1 }),
      savePrivacy: (input) => post(http, route('userSavePrivacy'), input),
      interactionVisit: () => post(http, route('interactionVisit'),{}),
      interactionMail: (input) => input ? post(http, route('saveInteractionMail'),input) : http.request(route('interactionMail')),
      saveInfo: (input) => post(http, route('userSaveInfo'), input),
      saveCover: (profileCoverUrl) => post(http, route('userSaveCover'), { profileCoverUrl }),
      savePresetAvatar: (avatarUrl) => post(http, route('userSavePresetAvatar'), { avatarUrl }),
      frames: () => http.request(route('frames')),
      frameDisplays: (ids) => post(http, route('frameDisplays'), { ids }),
      wearFrame: (id) => post(http, route('wearFrame'), { id }),
      wearBadge: (badgeCode) => post(http, route('userWearBadge'), { badgeCode }),
      saveEmail: (email, mfaCode) => post(http, route('userSaveEmail'), { email, mfaCode }),
      resendActivationEmail: () => postWithMeta(http, route('userResendActivationEmail')),
      saveUsername: (username) => post(http, route('userSaveUsername'), { username }),
      changePassword: (oldPassword, newPassword, mfaCode) => post(http, route('userChangePassword'), { oldPassword, newPassword, mfaCode }),
      authSessions: () => http.request(route('userAuthSessions')),
      authLogs: (input = {}) => http.request(route('userAuthLogs'), { query: { ...input } }),
      mfaStatus: () => http.request(route('userMfaStatus')),
      mfaBegin: (password) => post(http, route('userMfaBegin'), { password }),
      mfaChange: (password, code, action) => post(http, route('userMfaChange'), { password, code, action }),
      revokeAuthSession: (id) => post(http, route('userRevokeAuthSession'), { id }),
      revokeOtherAuthSessions: () => post(http, route('userRevokeOtherAuthSessions')),
      oauthBindings: () => http.request(route('userOauthBindings')),
      prepareOAuthBind: (provider, mfaCode) => post(http, route('userPrepareOauthBind').replace(':provider', encodeURIComponent(provider)) + '?mode=bind', { mfaCode }),
      unbindOAuth: (provider, mfaCode) => post(http, route('userUnbindOauth').replace(':provider', encodeURIComponent(provider)), { mfaCode }),
      oidcGrants: () => http.request(route('userOidcGrants')),
      agentTokens: () => http.request(route('userAgentTokens')),
      createAgentToken: (input) => post(http, route('userCreateAgentToken'), input),
      revokeAgentToken: (id) => post(http, route('userRevokeAgentToken'), { id }),
      deleteAgentToken: (id) => post(http, route('userDeleteAgentToken'), { id }),
      revokeAllAgentTokens: () => post(http, route('userRevokeAllAgentTokens')),
      revokeOIDCGrant: (clientId) => post(http, route('userRevokeOidcGrant'), { clientId }),
    },
    chat: {
      messages: (input) => post(http, route('chatMessages'), {
        convId: input.convId,
        beforeId: input.beforeId || 0,
        afterId: input.afterId || 0,
        limit: input.limit || 30,
      }),
      send: (peerId, content) => post(http, route('chatSend'), { peerId, content, msgType: 1 }),
      markRead: (convId) => post(http, route('chatMarkRead'), { convId }),
    },
    auth: {
      captcha: () => http.request(route('authCaptcha')),
      loginPublicKey: () => http.request(route('authLoginPublicKey')),
      login: (input) => post(http, route('authLogin'), input),
      mfaLogin: (code) => post(http, route('authMfaLogin'), { code }),
      register: (input) => postWithMeta(http, route('authRegister'), {
        accepted: input.accepted,
        userName: input.username,
        email: input.email,
        passWord: input.password,
        locale: input.locale,
        captchaToken: input.captchaToken,
        captchaId: input.captchaId,
        captchaCode: input.captchaCode,
        invitationCode: input.invitationCode,
      }),
      forgotPassword: (email, ...captcha) => {
        const fields = captcha.length === 2 ? { captchaId: captcha[0], captchaCode: captcha[1] } : captcha[0]
        return postWithMeta(http, route('authForgotPassword'), { email, ...fields })
      },
      resetPassword: (token, newPassword) => postWithMeta(http, route('authResetPassword'), { token, newPassword }),
      logout: () => post(http, route('authLogout')),
    },
    oidc: {
      consentDetails: (interaction) => rawJSON<OIDCConsentDetails>(
        http,
        protocolRoutes.oidcConsentDetails[1],
        { query: { interaction } },
      ),
      consentDecision: (interaction, decision) => rawJSON<OIDCConsentResult>(
        http,
        protocolRoutes.oidcConsentDecision[1],
        { method: 'POST', json: { interaction, decision } },
      ),
    },
    themes: {
      save: (settings) => post(http, route('themeSave'), { settings }),
      publish: () => post(http, route('themePublish')),
    },
    uploads: {
      image: async (file) => (await uploadImage(http, file, {
        init: route('imageUploadInit'),
        complete: route('imageUploadComplete'),
        abort: route('imageUploadAbort'),
        proxy: route('imageUpload'),
      }, uploads)).url,
      avatar: (avatar) => uploadAvatar(http, avatar),
    },
  }
}

async function rawJSON<T>(http: GooseHttpClient, path: string, init: import('../http/client.js').GooseRequestInit = {}) {
  const { json, query, headers: inputHeaders, ...requestInit } = init
  const url = query ? http.resolve(`${path}?${new URLSearchParams(Object.entries(query)
    .filter((entry): entry is [string, string | number | boolean] => entry[1] !== undefined && entry[1] !== null)
    .map(([key, value]) => [key, String(value)]))}`) : path
  const headers = new Headers(inputHeaders)
  headers.set('Accept', 'application/json')
  let body = requestInit.body
  if (json !== undefined) {
    headers.set('Content-Type', 'application/json')
    body = JSON.stringify(json)
  }
  const response = await http.fetch(url, { ...requestInit, headers, body })
  const payload = await response.json().catch((cause) => {
    throw new GooseClientError('GooseForum OIDC endpoint returned invalid JSON', { status: response.status, cause })
  }) as T & { error?: string, error_description?: string }
  if (!response.ok) {
    throw new GooseClientError(payload.error_description || payload.error || `GooseForum OIDC request failed with HTTP ${response.status}`, {
      status: response.status,
    })
  }
  return payload
}

async function uploadAvatar(http: GooseHttpClient, avatar: Blob | Blob[]) {
  const formData = new FormData()
  const avatars = Array.isArray(avatar) ? avatar : [avatar]
  const fields = ['avatar', 'avatarMedium']
  const filenames = ['avatar.webp', 'avatar_medium.webp']
  avatars.slice(0, 2).forEach((item, index) => {
    const filename = typeof File !== 'undefined' && item instanceof File ? item.name : filenames[index]
    formData.append(fields[index]!, item, filename)
  })
  const result = await http.request<string | { avatarUrl?: string; url?: string }>(route('avatarUpload'), {
    method: 'POST', body: formData,
  })
  const url = typeof result === 'string' ? result : result?.avatarUrl || result?.url
  if (!url) throw new GooseClientError('GooseForum avatar upload returned no URL')
  return url
}

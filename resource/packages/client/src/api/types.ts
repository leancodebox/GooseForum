import type { AttachmentInfo, AttachmentPolicy, ImageUploadMode, UserSearchHit } from "../contracts/payload.js"
import type {
  ModerationLogListResponse,
  ModerationReportListResponse,
  NotificationFilter,
  NotificationListResponse,
  PostWindowPayload,
  SiteThemeConfig,
  UnreadStatusPayload,
  UserCardPayload,
} from '../contracts/payload.js'
import type { GooseApiResult } from '../http/client.js'

export type ToggleAction = 1 | 2

export interface AgentTokenPayload {
  id: string
  name: string
  prefix: string
  scopes: string[]
  createdAt: string
  expiresAt: string
  revokedAt: string | null
}

export interface CreateAgentTokenInput {
  name: string
  scopes: string[]
  days: number
  password: string
  mfaCode?: string
}

export interface CreatePostInput {
  sourceVersion?: 0 | 1
  topicId: number
  content: string
  replyToPostId?: number
}

export interface CreatePostResult {
 attachments?: AttachmentInfo[]
 version?: number
  content?: string
  sourceVersion?: 0 | 1
  processStatus?: number
  moderationStatus?: string
  id: number
  postNo?: number
  renderedContent: string
}

export interface UpdatePostInput {
 version?: number
  sourceVersion?: 0 | 1
  postId: number
  content: string
}

export interface UpdatePostResult {
 attachments?: AttachmentInfo[]
 version?: number
  sourceVersion?: 0 | 1
  moderationStatus?: string
  processStatus?: number
  id: number
  postNo?: number
  content: string
  renderedContent: string
  updatedAt: string
}

export interface PostWindowInput {
  topicId: number
  anchorPostId?: number
  anchorPostNo?: number
  beforePostNo?: number
  afterPostNo?: number
  limit?: number
}

export interface PostRevision {
  id: number
  postId: number
  revisionNo: number
  authorId: number
  content: string
  sourceVersion: 0 | 1
  moderationVersion: number
  visibilitySnapshot: string
  createdAt: string
}

export interface PostRevisionPage {
  items: PostRevision[]
  nextCursor: number
  hasMore: boolean
}

export interface SubmitTopicInput {
 attachmentIds?: number[]
 version?: number
  sourceVersion?: 0 | 1
  topicId: number
  title: string
  content: string
  categoryId: number[]
  topicStatus: 0 | 1
}

export interface JoinableAccessGroup {
  id: number
  name: string
  categories: string[]
  status: number
}

export interface ManagedAccessGroup {
  id: number
  name: string
  applications: Array<{ id: number; userId: number; username: string }>
}

export interface ChatMessagePayload {
  id: number
  senderId: number
  content: string
  msgType: number
  isRead: number
  createdAt: string
  isSelf: boolean
}

export interface ChatMessagesResponse {
  list: ChatMessagePayload[]
  hasMoreBefore: boolean
  hasMoreAfter: boolean
  nextBeforeId: number
  latestId: number
}

export interface ChatMessagesInput {
  convId: number
  beforeId?: number
  afterId?: number
  limit?: number
}

export interface SaveUserInfoInput {
  nickname: string
  locale?: string
  bio: string
  signature: string
  website: string
  websiteName: string
  externalInformation: Record<string, { link?: string }>
}

export interface OAuthBindingPayload {
  key: string
  displayName: string
  enabled: boolean
  bound: boolean
  boundAt?: string
}

export type OAuthBindingsPayload = OAuthBindingPayload[]

export interface CaptchaPayload {
  captchaId: string
  captchaImg: string
}

export interface LoginPublicKeyPayload {
  publicKey: string
  serverTs: number
}

export interface OIDCConsentDetails {
  client: {
    id: string
    name: string
    public: boolean
  }
  scopes: string[]
  expires_at: string
}

export interface OIDCConsentResult {
  redirect_url: string
}

export interface LoginInput {
  username: string
  encryptedPassword: string
  captchaId?: string
  captchaCode?: string
  captchaToken?: string
}

export interface RegisterInput {
  accepted: boolean
  username: string
  email: string
  password: string
  captchaToken?: string
  captchaId?: string
  captchaCode?: string
  locale?: string
  invitationCode?: string
}

export interface ImageUploadInitResult {
  mode: ImageUploadMode
  name?: string
  upload?: {
    url: string
    method: string
    fields?: Record<string, string>
    headers?: Record<string, string>
    expiresAt: string
  }
}

export interface SiteStatusPayload {
  reportCursor?: string
  siteCursor?: string
  publicMaxTopicId?: number
  deploymentId: string
  unread?: UnreadStatusPayload
  unreadCursor?: string
  unreadReset?: boolean
  unreadChanges?: { id: string; kind: 'notifications' | 'messages' }[]
}

export type SiteEvent =
  | { channel: 'me'; type: 'unread.changed'; data: Pick<SiteStatusPayload, 'unreadCursor' | 'unreadChanges'> & { unread: Partial<UnreadStatusPayload> } }
  | { channel: 'site'; type: 'status.snapshot'; data: Omit<SiteStatusPayload, 'unread'> & { unread?: Partial<UnreadStatusPayload> } }
  | { channel: 'me'; type: 'notifications.changed'; data: { notifications: boolean } }
  | { channel: 'me'; type: 'moderation.changed'; data: { moderationReports: boolean; reportCursor?: string } }
  | { channel: 'site'; type: 'topics.publicMaxChanged'; data: { publicMaxTopicId: number; siteCursor?: string } }

export type SiteEventsPayload = SiteEvent[]

export interface GooseSiteApi {
  events(notifications?: boolean, signal?: AbortSignal, known?: { reportCursor?: string; siteCursor?: string; unreadCursor?: string; publicMaxTopicId?: number; moderationReports?: boolean; viewerId?: number }): Promise<SiteEventsPayload>
  status(signal?: AbortSignal): Promise<SiteStatusPayload>
 attachments: { policy(): Promise<AttachmentPolicy>; upload(file: File): Promise<AttachmentInfo>; cancel(id: number): Promise<boolean> }
  accessGroups: {
    list(): Promise<JoinableAccessGroup[]>
    apply(groupId: number): Promise<boolean>
    managed(): Promise<ManagedAccessGroup[]>
    review(groupId: number, memberId: number, approve: boolean): Promise<boolean>
  }
  posts: {
    preview(content: string, sourceVersion: 0 | 1, signal?: AbortSignal, cardsOnly?: boolean, editPostId?: number): Promise<string>
    create(input: CreatePostInput): Promise<CreatePostResult | number | boolean>
    update(input: UpdatePostInput): Promise<UpdatePostResult>
    delete(postId: number): Promise<boolean>
    window(input: PostWindowInput): Promise<PostWindowPayload>
    revisions(postId: number, cursor?: number, limit?: number): Promise<PostRevisionPage>
    revision(postId: number, revisionNo: number): Promise<PostRevision>
  }
  topics: {
    like(topicId: number, action: ToggleAction): Promise<boolean>
    bookmark(topicId: number, action: ToggleAction): Promise<boolean>
    watch(topicId: number, action: ToggleAction): Promise<boolean>
    setStatus(topicId: number, topicStatus: 0 | 1): Promise<boolean>
    write(input: SubmitTopicInput): Promise<number>
    writeReviewed(input: SubmitTopicInput): Promise<{ id: number, version?: number, moderationStatus: string, topicStatus: number, content?: string, sourceVersion?: 0 | 1 }>
  }
  moderation: {
    question(topicId: number, action: 'accept' | 'revoke', postId: number): Promise<boolean>
    setDiscussion(topicId: number, action: 'close' | 'reopen' | 'takeOver'): Promise<boolean>
    setTopicStatus(topicId: number, action: 'ban' | 'unban'): Promise<boolean>
    setPostStatus(postId: number, action: 'ban' | 'unban'): Promise<boolean>
    report(targetType: 'topic' | 'post', targetId: number, reason: string, note: string): Promise<boolean>
    reports(cursor?: number, pageSize?: number, status?: string): Promise<ModerationReportListResponse>
    setReportStatus(id: number, action: 'ban' | 'resolve' | 'reject'): Promise<boolean>
    logs(cursor?: number, pageSize?: number): Promise<ModerationLogListResponse>
  }
  notifications: {
    list(filter: NotificationFilter, cursor?: number, limit?: number): Promise<NotificationListResponse>
    markRead(notificationId: number): Promise<boolean>
    markAllRead(): Promise<boolean>
  }
  users: {
	trustLevel(): Promise<import('../trust.js').TrustProgress>
    mentions(query: string): Promise<UserSearchHit[]>
    card(userId: number): Promise<UserCardPayload>
    follow(userId: number, following: boolean): Promise<boolean>
    savePrivacy(input: { showActivity: boolean; showTopics: boolean; showFollowing: boolean }): Promise<void>
    interactionVisit(): Promise<void>
    interactionMail(input?:{enabled:boolean;types:string[];revision:number}):Promise<{enabled:boolean;types:string[]|null;revision:number;available:boolean;address:string;allowed:string[];daily:number;hours:number}>
    saveInfo(input: SaveUserInfoInput): Promise<void>
    saveCover(profileCoverUrl: string): Promise<void>
    savePresetAvatar(avatarUrl: string): Promise<{ avatarUrl?: string }>
    frames(): Promise<import('../frames.js').Wardrobe>
    frameDisplays(ids: number[]): Promise<import('../frames.js').FrameDisplay[]>
    wearFrame(id: number): Promise<void>
    wearBadge(badgeCode: string): Promise<void>
    saveEmail(email: string, mfaCode?: string): Promise<void>
    resendActivationEmail(): Promise<GooseApiResult<void>>
    saveUsername(username: string): Promise<void>
    changePassword(oldPassword: string, newPassword: string, mfaCode?: string): Promise<void>
    authSessions(): Promise<AuthSessionPayload[]>
    authLogs(input?: AuthLogFilter): Promise<AuthLogPage>
    mfaStatus(): Promise<{ enabled: boolean; available: boolean; remainingCodes: number }>
    mfaBegin(password: string): Promise<{ secret: string; uri: string }>
    mfaChange(password: string, code: string, action: 'enable' | 'disable' | 'regenerate'): Promise<{ recoveryCodes: string[] | null }>
    revokeAuthSession(id: number): Promise<boolean>
    revokeOtherAuthSessions(): Promise<boolean>
    oauthBindings(): Promise<OAuthBindingsPayload>
    prepareOAuthBind(provider: string, mfaCode?: string): Promise<{ redirect: string }>
    unbindOAuth(provider: string, mfaCode?: string): Promise<void>
    oidcGrants(): Promise<OIDCGrantPayload[]>
    agentTokens(): Promise<AgentTokenPayload[]>
    createAgentToken(input: CreateAgentTokenInput): Promise<{ token: string; entry: AgentTokenPayload }>
    revokeAgentToken(id: string): Promise<boolean>
    deleteAgentToken(id: string): Promise<boolean>
    revokeAllAgentTokens(): Promise<boolean>
    revokeOIDCGrant(clientId: string): Promise<boolean>
  }
  chat: {
    messages(input: ChatMessagesInput): Promise<ChatMessagesResponse>
    send(peerId: number, content: string): Promise<{ convId: number; messageId: number }>
    markRead(convId: number): Promise<boolean>
  }
  auth: {
    captcha(): Promise<CaptchaPayload>
    loginPublicKey(): Promise<LoginPublicKeyPayload>
    login(input: LoginInput): Promise<{ mfaRequired?: boolean } | void>
    mfaLogin(code: string): Promise<{ redirect: string }>
    register(input: RegisterInput): Promise<GooseApiResult<void>>
    forgotPassword(email: string, ...captcha: [captchaId: string, captchaCode: string] | [fields: Pick<LoginInput, 'captchaId' | 'captchaCode' | 'captchaToken'>]): Promise<GooseApiResult<void>>
    resetPassword(token: string, newPassword: string): Promise<GooseApiResult<void>>
    logout(): Promise<void>
  }
  oidc: {
    consentDetails(interaction: string): Promise<OIDCConsentDetails>
    consentDecision(interaction: string, decision: 'approve' | 'deny'): Promise<OIDCConsentResult>
  }
  themes: {
    save(settings: SiteThemeConfig): Promise<SiteThemeConfig>
    publish(): Promise<SiteThemeConfig>
  }
  uploads: {
    image(file: File): Promise<string>
    avatar(avatar: Blob | Blob[]): Promise<string>
  }
}

export interface OIDCGrantPayload {
  clientId: string
  name: string
  scopes: string[]
  grantedAt: string
  enabled: boolean
}

export interface AuthLogFilter {
  cursor?: number
  pageSize?: number
  userId?: number
  result?: string
  method?: string
  since?: string
  until?: string
}
export interface AuthLogPayload {
  id: number
  userId: number
  action: string
  authMethod: string
  oauthProvider: string
  result: string
  reason?: string
  clientIp: string
  userAgent: string
  location?: IPLocation
  createdAt: string
}
export interface AuthLogPage { list: AuthLogPayload[]; nextCursor: number; hasMore: boolean; pageSize: number }

export interface IPLocation {
  countryCode?: string
  country?: string
  region?: Record<string, string>
  city?: Record<string, string>
  district?: string
  isp?: string
  asn?: number
  organization?: string
}

export interface AuthSessionPayload {
  id: number
  authMethod: string
  oauthProvider?: string
  clientIp: string
  userAgent: string
  location?: IPLocation
  createdAt: string
  lastSeenAt: string
  current: boolean
}

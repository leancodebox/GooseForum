import type { ImageUploadMode, UserSearchHit } from "../contracts/payload.js"

export interface PageResult<T> {
  list: T[]
  total: number
  hasNext?: boolean
  page: number
  pageSize?: number
  size?: number
}

export interface AgentSettings {
  enabled: boolean
  manualTokens: boolean
  readPerMinute: number
  userReadPerMinute: number
  writePerMinute: number
  anonymousReadPerMinute: number
  ipPerMinute: number
}

export interface AdminCategoryModerator {
  id: number
  userId: number
  nickname?: string
  username: string
  avatarUrl?: string | null
  status: number
}

export interface AdminCategory {
  categoryType?: 0 | 1
  autoCloseDays?: number
  id: number
  category: string
  desc?: string
  icon?: string
  color?: string
  slug?: string
  sort?: number
  moderators?: AdminCategoryModerator[]
}

export interface AccessGroupGrant {
  categoryId: number
  level: number
}

export interface AccessGroupMember {
  id: number
  userId: number
  nickname?: string
  username: string
  avatarUrl?: string | null
  memberRole: 'member' | 'manager'
  status: number
}

export interface AccessGroup {
  id: number
  name: string
  systemKey?: string
  joinMode: 'system' | 'invite_only' | 'application'
  status: number
  members: AccessGroupMember[]
  grants: AccessGroupGrant[]
}

export interface AccessCategory {
  id: number
  name: string
  color: string
  isRestricted: boolean
  multiCategoryTopicCount: number
}

export interface AccessControlOverview {
  groups: AccessGroup[]
  categories: AccessCategory[]
}

export interface AdminUser {
	trustLevel?: number
	 restrictionStatus?: 'normal' | 'suspended' | 'banned'
	 restrictionUntil?: string | null
	 restrictionReason?: string

  userId: number
  nickname?: string
  username: string
  avatarUrl?: string | null
  email: string
  validate: number
  prestige: number
  roleId?: number | null
  roleList?: { name: string; value: number }[] | null
  createTime: string
  lastActiveTime?: string | null
  badges?: UserBadge[]
}

export interface AdminBadge {
  code: string
  type: 'system' | 'custom' | string
  grantMode: 'auto' | 'manual' | string
  name: string
  description: string
  iconType?: string
  iconKey?: string
  iconUrl: string
  color: string
  level: string
  isEnabled: boolean
  isWearable: boolean
  sortOrder: number
  isSystem?: boolean
  canDelete?: boolean
  grantedCount?: number
  grantRule?: {
    metric: 'topics' | 'replies' | 'likesGiven' | 'likesReceived' | 'followers'
    threshold: number
  }
}

export type AdminFrameRecipient = import('../frames.js').FrameGrant & {
  username: string
  avatarUrl: string
  grantedByName: string
  revokeReason?: string
}

export interface AdminFrameRecipientPage {
  list: AdminFrameRecipient[]
  total: number
  size: number
  asOf: string
}

export interface AdminBadgeRecipient {
  userId: number
  username: string
  avatarUrl: string
  source: string
  reason: string
  grantedBy: number
  grantedByName: string
  grantedAt: string
}

export interface AdminBadgeRecipientPage {
  list: AdminBadgeRecipient[]
  page: number
  size: number
  hasNext: boolean
  /** Persisted recipient count; omitted for filtered searches. */
  total?: number
}

export interface AdminFileResource {
  id: number
  name: string
  type: string
  size: number
  userId: number
  uploaderUsername?: string
  createdAt: string
  url: string
}

export interface AdminOptRecord {
  id: number
  optUserId: number
  optType: number
  targetType: number
  targetId: string
  optInfo: string
  optInfoPayload?: { messageCode?: string; params?: Record<string, unknown> }
  createdAt: string
}

export interface AgreementDocument { title: string; body: string }
export type AgreementTranslations = Record<string, Record<"terms" | "privacy", AgreementDocument>>
export interface SiteSettings { maxConcurrentEventPolls?:number; defaultLocale?:string; siteName:string;siteUrl:string;siteLogo:string;siteIcon?:{favicon:string;touch:string;small:string;large:string};disableDefaultAvatar?:boolean;defaultAvatarFile?:string;avatarPool?:Array<{file:string;enabled:boolean}> | null;siteEmail:string;siteDescription:string;siteKeywords:string;externalLinks?:string }
export interface SiteChromeItem { id:string;enabled:boolean;type:'link'|'text'|string;label:string;i18nLabel:string;url:string;icon?:string }
export interface SiteChromeGroup { id:string;title:string;i18nLabel:string;items:SiteChromeItem[] }
export interface SiteChromeConfig {
  header: SiteChromeItem[]
  mainMenu: SiteChromeItem[]
  resources: SiteChromeItem[]
  hiddenSidebarSystemLinks?: string[]
  sidebarGroups: SiteChromeGroup[]
  footerInfo?: { primary: { content: string }[]; list: { name: string; url: string }[] }
  brandType?: string
  brandText?: string
  brandImage?: string
}
export interface MailSettings { enableMail:boolean;smtpHost:string;smtpPort:number;useSSL:boolean;smtpUsername:string;smtpPassword:string;fromName:string;fromEmail:string
 dailyUsed?:number
 interaction?: {enabled:boolean;allowedTypes:string[];delayMinutes:number;minIntervalHours:number;maxUnreturned:number;inactiveDays:number;dailyUserLimit:number;dailySiteLimit:number;backoffHours:number[]}
}
export interface RegistrationCaptchaSettings {
  provider: import("../contracts/payload.js").RegistrationCaptchaProvider
  siteKey?: string
  secret?: string
  difficulty?: "low" | "medium" | "high"
  scoreThreshold?: number
}
export type IPProvider = '' | 'maxmind' | 'ip2region'
export type IPDatabaseKey = 'city' | 'network' | 'v4' | 'v6'
export type XDBFormat = 'official' | 'pro' | 'geocn' | 'custom' | 'legacy'
export type XDBField = 'ignore' | 'country' | 'countryCode' | 'region' | 'city' | 'district' | 'isp' | 'asn' | 'organization'
export interface IPStatus {
  provider: IPProvider
  xdbFormat?: XDBFormat
  xdbFields?: XDBField[]
  revision: string
  activeRevision: string
  state: 'off' | 'loading' | 'ready' | 'error'
  updatedAt: number
  files: Partial<Record<IPDatabaseKey, { name: string; digest: string; size: number }>> | null
}

export interface SecuritySettings { registrationCaptcha?: RegistrationCaptchaSettings;enableSignup:boolean;inviteOnly?:boolean;enableEmailVerification:boolean;allowedDomains:string[];registrationIPLimit?:number;registrationEmailLimit?:number;registrationGlobalLimit?:number }
export interface OneboxLimits {
  authorPerMinute: number
  globalPerMinute: number
  hostPerMinute: number
  hostPerSecond: number
  concurrency: number
  requestSeconds: number
  captureSeconds: number
  cacheMinutes: number
  failureSeconds: number
  deniedSeconds: number
  cooldownSeconds: number
}
export interface OneboxStatus {
  requests: number
  limit: number
  now: number
  local: { lookups: number; hits: number; fetches: number; successes: number; limited: number }
  cooldowns: { host: string; code: number; until: number }[]
}
export interface PostingSettings { onebox?: { enabled: boolean; allowAll?: boolean; domains: string[]; blockedDomains?: string[]; cards?: boolean; inlineTitles?: boolean; maxPerPost?: number; limits?: OneboxLimits }; discussion?: { allowAuthorClose: boolean }; attachments?: import("../contracts/payload.js").AttachmentPolicy; externalLinks?:{enabled:boolean;whitelist:string[]};textControl:{minPostLength:number;maxPostLength:number;minTitleLength:number;maxTitleLength:number};uploadControl:{allowAttachments:boolean;authorizedExtensions:string[];maxAttachmentSizeKb:number} }
export interface AnnouncementItemConfig { id: string; title: string; content: string; enabled: boolean }
export interface AnnouncementConfig { enabled: boolean; content: string; publishedAt?: number | string; items?: AnnouncementItemConfig[] }
export interface HttpNotifyEndpoint { id:string;name:string;enabled:boolean;url:string;secret:string;events:string[];timeoutSeconds:number;failureCount:number;lastError:string;abnormalTerminated:boolean }
export interface HttpNotifySettings { enabled:boolean;endpoints:HttpNotifyEndpoint[] }
export interface SubmissionResult { at:string; status:number }
export interface AIModel { id:string; name:string; enabled:boolean; maxTokens:number }
export interface AIProvider {
  id:string
  name:string
  enabled:boolean
  protocol:'chat'|'responses'|'anthropic'|'gemini'
  baseUrl:string
  apiKey?:string
  hasKey?:boolean
  clearKey?:boolean
  proxy:{mode:'direct'|'custom';url?:string;username?:string;password?:string;hasPassword?:boolean;clearPassword?:boolean}
  models:AIModel[]
  timeout:number
  concurrency:number
  rpm:number
  retries:number
}
export interface AISettings {
  revision:number
  enabled:boolean
  defaultModel:{providerId:string;modelId:string}|null
  providers:AIProvider[]
}
export interface TopicSummarySettings {
  revision:number
  modelRevision?:number
  method:'local'|'model'|'external'
  model:AISettings['defaultModel']
  minLength:number
  targetLength:number
  maxInput:number
  prompt:string
  defaultPrompt:string
  url:string
  token?:string
  hasToken?:boolean
  clearToken?:boolean
}
export interface TopicSummaryPreview { summary:string; elapsed:number; length:number }
export interface AIProbe {revision:number; provider:AIProvider; modelId?:string}
export interface AIResult {text:string; elapsed:number; inputTokens:number; outputTokens:number}

export interface SEOSettings {
  enabled: boolean
  siteUrl: string
  siteStatus: 'ready' | 'missing' | 'invalid' | 'path'
  last: SubmissionResult | null
}
export interface SensitiveWordSettings { provider?:'local'|'external';url?:string;token?:string;hasToken?:boolean;enabled:boolean;mode:'after_review'|'visible_then_review' }
export interface SensitiveWord { id:number;word:string;action:'reject'|'replace'|'record';replacement:string;enabled:boolean }
export interface OAuthProviderSettings { key:string;displayName:string;kind:string;enabled:boolean;clientId:string;clientSecret?:string;clientSecretConfigured:boolean;clearClientSecret?:boolean;callbackUrl:string;discoveryUrl?:string;scopes?:string[] }
export interface OAuthSettings { siteUrl:string;providers:OAuthProviderSettings[] }
export type OIDCClientAuthMethod='none'|'client_secret_basic'|'client_secret_post'
export interface OIDCProviderStatus { enabled:boolean;available:boolean;issuer?:string;error?:string }
export interface OIDCClient { clientId:string;name:string;redirectUris:string[];scopes:string[];grantTypes:string[];tokenEndpointAuthMethod:OIDCClientAuthMethod;requirePkce:boolean;public:boolean;enabled:boolean }
export type OIDCClientInput=Omit<OIDCClient,'clientId'>
export interface OIDCClientCredentials { client:OIDCClient;clientSecret?:string }
export interface OIDCAdminGrant { userId:string;username:string;scopes:string[];createdAt:string;updatedAt:string }
export interface SiteStatistics { userCount:number;userMonthCount:number;topicMaxId:number;topicMonthCount:number;postMaxId:number;linksCount:number }
export interface DailyTraffic { date:string;regCount:number;topicCount:number;replyCount:number }
export interface ServerVersion { version:string;commit:string;buildDate:string;mode:'development'|'snapshot'|'release'|'custom'|string }
export interface GithubRelease { id:number;tag_name:string;published_at:string;body:string;html_url:string;prerelease:boolean;draft:boolean }

export interface UserBadge extends AdminBadge {
  source?: string
  reason?: string
  grantedAt?: string
}

export interface UserBadgeOptions {
  options: AdminBadge[]
  active: UserBadge[]
}

export interface AdminTopic {
  moderationStatus: string
  moderationReason: string
  moderationVersion: number
  moderatedAt?: string
  id: number
  title: string
  description?: string | null
  categoryId: number[]
  userId: number
  nickname?: string
  username: string
  userAvatarUrl?: string | null
  topicStatus: number
  processStatus: number
  deleted: boolean
  viewCount: number
  replyCount: number
  likeCount: number
  pinWeight: number
  createdAt: string
  updatedAt?: string
}

export interface TopicSource extends AdminTopic {
  content: string
}

export interface ReviewPost {
  username: string
  nickname: string
  userAvatarUrl: string
  createdAt: string
  id: number
  topicId: number
  topicTitle: string
  userId: number
  postNo: number
  content: string
  moderationStatus: string
  moderationReason: string
  moderationVersion: number
  processStatus: number
  updatedAt: string
}

export interface ReviewBatchItem {
  id: number
  version: number
}

export interface ReviewBatchItemResult {
  id: number
  success: boolean
  messageCode?: string
}

export interface ReviewBatchResult {
  items: ReviewBatchItemResult[]
}

export interface FriendLink {
  name: string
  url: string
  desc?: string
  logoUrl?: string
  status?: number
}

export interface FriendLinkGroup {
  name: string
  emoji?: string
  color?: string
  links: FriendLink[]
}

export interface SponsorItem {
  name: string
  avatarUrl: string
  message: string
  link: string
}

export type SponsorLevel = 'level0' | 'level1' | 'level2' | 'level3'

export interface SponsorsConfig {
  sponsors: Record<SponsorLevel, SponsorItem[]>
  content: { title: string; description: string }
  contact: { title: string; description: string; buttonText: string; buttonLink: string }
  rules: { content: string }[]
}

export interface AdminImageUploadResult {
  objectName?: string
  url?: string
  filename?: string
  size?: number
}

export interface AdminPermissionOption {
  name: string
  label?: string
  value: number
}

export interface AdminRole {
  roleId: number
  roleName: string
  effective: number
  permissions: { id: number; name: string }[]
  createTime: string
}

export interface RegistrationInvitation {
  id: number
  prefix: string
  maxUses: number
  usedCount: number
  createdBy: number
  expiresAt?: string | null
  revokedAt?: string | null
  lastUsedAt?: string | null
  lastUsedUserId?: number
  createdAt: string
  updatedAt: string
  emailTaskId?: number
  emailTaskStatus?: number
}

export type StoragePurpose = 'image' | 'attachment'
export type StorageDriver = 's3' | 'openlist'
export interface StorageLocation {
  endpoint?: string
  bucket?: string
  region?: string
  secure?: boolean
  pathStyle?: boolean
  publicUrl?: string
  baseUrl?: string
  dir?: string
  proxyUpload?: boolean
}
export type StorageSecret = 'accessKey' | 'secretKey' | 'sessionToken' | 'username' | 'password'
export interface StorageConnection {
  id: string
  name: string
  purpose: StoragePurpose
  driver: StorageDriver
  uploadMode?: ImageUploadMode
  location: StorageLocation
  configured: Record<StorageSecret, boolean>
  archived: boolean
}
export interface StorageSelection {
  revision: number
  imageConnectionId: string
  attachmentConnectionId: string
}
export interface StorageOverview extends StorageSelection {
  connections: StorageConnection[]
}
export interface StorageChange {
  revision: number
  name: string
  driver?: StorageDriver
  purpose?: StoragePurpose
  location?: StorageLocation
  region?: string
  uploadMode?: ImageUploadMode
  /** @deprecated Use uploadMode instead. */
  proxyUpload?: boolean
  credentials: Partial<Record<StorageSecret, string>>
  clearSessionToken: boolean
}
export type ThemeValues = Record<string, unknown>
export interface ThemeField {
  key: string
  label: string
  type: 'text' | 'textarea' | 'select' | 'color' | 'image' | 'switch' | 'number' | 'list'
  description?: string
  required?: boolean
  default?: unknown
  options?: { label: string; value: string }[]
  min?: number
  max?: number
  maxLength?: number
  minItems?: number
  maxItems?: number
  fields?: ThemeField[]
}
export interface ThemeProfile {
  fields: ThemeField[]
  active: boolean
  generation: number
  revision: number
  digest: string
  values: ThemeValues
}
export interface PluginSlot {
  standard?: boolean
  id: string
  name: string
  contract: number
  fields?: ThemeField[]
}
export interface ThemePlugin extends PluginSlot {
  theme?: string
  target?: 'global' | 'slot'
  slot: string
  version: string
  digest: string
}
export interface PackageAbout {
  author?: string
  summary?: string
  cover?: string
  invalid?: boolean
  links?: Partial<Record<'homepage' | 'source' | 'docs' | 'releases' | 'demo' | 'plugins', string>>
  slots?: Record<string, { description?: string; desktop?: string; mobile?: string; docs?: string; plugins?: string }>
}
export interface PluginView {
  published?: Record<string, boolean>
  references?: Record<string, string[]>
  about?: Record<string, PackageAbout>
  generation: number
  slots: PluginSlot[] | null
  packages: ThemePlugin[] | null
  config: {
    slots: Record<string, ThemeValues>
    bindings: Record<string, { enabled: boolean; values: ThemeValues }>
  }
}
export interface PluginEdit {
  action?: 'remove' | 'disableAll'
  generation: number
  digest: string
  plugin: string
  enabled: boolean
  values: ThemeValues
  slotValues: ThemeValues
}
export interface PackageInspection {
  id: string
  name: string
  version: string
  digest: string
  generation: number
  theme?: string
  slots?: string[]
  contract?: number
  about?: PackageAbout
  block?: 'pkgInstalled' | 'pkgConflict' | 'pluginTheme'
  warning?: 'themeSetup' | 'themeLegacy' | 'pluginContract' | 'pluginSlot'
}
export interface ReleasePreview {
  digest: string
  settings: ThemeValues | null
  slots: Record<string, { settings: ThemeValues; plugins: { id: string; version: string; settings: ThemeValues }[] }> | null
}
export interface ThemeCheck {
  before: ReleasePreview
  after: ReleasePreview
  pending: boolean
  revision: number
}
export interface ThemeCatalog {
  about?: Record<string, PackageAbout>
  settingsHash?: string
  fallback?: boolean
  generation: number
  revision: number
  active: string
  packages: Array<{ id: string; name: string; version: string; digest: string; shared?: boolean; hasSlots?: boolean; hasFields?: boolean; needsSetup?: boolean; invalidFields?: boolean }>
}

export interface GooseAdminApi {
  themes: {
    list(): Promise<ThemeCatalog>
    resync(): Promise<ThemeCatalog>
    inspect(file: File, digest?: string): Promise<PackageInspection>
    check(action: 'activate', digest: string, generation: number): Promise<ThemeCheck>
    install(file: File, generation: number, expectedDigest: string): Promise<ThemeCatalog>
    profile(digest: string): Promise<ThemeProfile>
    plugins(digest: string): Promise<PluginView>
    installPlugin(digest: string, generation: number, file: File, expectedDigest: string): Promise<PluginView>
    savePlugin(edit: PluginEdit): Promise<PluginView>
    saveProfile(input: Pick<ThemeProfile, 'digest' | 'generation' | 'values'>): Promise<ThemeCatalog>
    change(action: 'activate' | 'remove', digest: string, generation: number): Promise<ThemeCatalog>
  }
  storage: {
    overview(): Promise<StorageOverview>
    save(id: string | undefined, input: StorageChange): Promise<{id: string, revision: number}>
    select(input: StorageSelection): Promise<{revision: number}>
    archive(id: string, revision: number): Promise<{revision: number}>
    restore(id: string, revision: number): Promise<{revision: number}>
    test(id: string, browser?: boolean): Promise<boolean>
  }
	trust: {
		settings(): Promise<import('../trust.js').TrustConfig>
		saveSettings(settings: import('../trust.js').TrustConfig): Promise<unknown>
		user(userId: number): Promise<import('../trust.js').TrustProgress>
		setUser(input: { userId: number; level: number; locked: boolean; expectedVersion: number; reason: string }): Promise<import('../trust.js').TrustProgress>
		history(userId: number, after?: number): Promise<import('../trust.js').TrustHistory[]>
	}
  dashboard: {
    nodes(): Promise<{
      mode: 'memory' | 'redis'
      instanceId: string
      incomplete: boolean
      observedAt: string
      nodes: Array<{
        theme?: {
          settingsHash?: string
          profiles?: boolean
          pluginRuntime?: boolean
          pluginAssets?: string[]
          id: string
          version?: string
          digest: string
          generation: number
          target: number
          revision: number
          ready: number
          total: number
          error?: string
        }
        instanceId: string
        name: string
        version: string
        deploymentId: string
        startedAt: string
        state: 'starting' | 'ready' | 'draining' | 'stopped' | 'lost'
        ageSeconds?: number
      }>
    }>
    statistics(): Promise<SiteStatistics>
    traffic(startDate?: string, endDate?: string): Promise<DailyTraffic[]>
    version(): Promise<ServerVersion>
    releases(): Promise<GithubRelease[]>
  }
  settings: {
    site(): Promise<SiteSettings & { builtinAvatarFiles: string[] }>
    saveSite(settings: SiteSettings): Promise<unknown>
    chrome(): Promise<SiteChromeConfig>
    saveChrome(settings: SiteChromeConfig): Promise<unknown>
    mail(): Promise<MailSettings>
    saveMail(settings: MailSettings): Promise<unknown>
    testMail(settings: MailSettings, testEmail: string): Promise<unknown>
    ipLocation(): Promise<IPStatus>
    saveIPLocation(form: FormData): Promise<IPStatus>
    previewIPLocation(form: FormData): Promise<{ raw: string; location: import('../api/types.js').IPLocation | null; mismatch: boolean }>
    testIPLocation(ip: string): Promise<import('../api/types.js').IPLocation | null>
    security(): Promise<SecuritySettings>
    saveSecurity(settings: SecuritySettings): Promise<unknown>
    agent(): Promise<AgentSettings>
    saveAgent(settings: AgentSettings): Promise<unknown>
    posting(): Promise<PostingSettings>
    oneboxStatus(): Promise<OneboxStatus>
    savePosting(settings: PostingSettings): Promise<unknown>
    announcement(): Promise<AnnouncementConfig>
    templates(locale: string): Promise<Array<{id: string; group: string; name: string; body: string; default: string; revision: number; updatedAt: number; expressions: string[]}>>
    previewTemplate(id: string, source: string, locale: string): Promise<string>
    saveTemplate(id: string, source: string, revision: number, reset: boolean): Promise<{body: string; revision: number; updatedAt: number}>
    testTemplate(id: string, source: string, locale: string): Promise<void>
    agreements(): Promise<{agreements: AgreementTranslations; defaultLocale: string}>
    saveAgreement(locale: string, kind: "terms" | "privacy", document: AgreementDocument): Promise<unknown>
    previewAgreement(content: string, signal?: AbortSignal): Promise<string>
    previewAnnouncement(content: string, signal?: AbortSignal): Promise<string>
    saveAnnouncement(settings: AnnouncementConfig): Promise<unknown>
    httpNotify(): Promise<HttpNotifySettings>
    topicSummary(): Promise<TopicSummarySettings>
    saveTopicSummary(settings:TopicSummarySettings): Promise<unknown>
    previewTopicSummary(settings:TopicSummarySettings,content:string): Promise<TopicSummaryPreview>
    ai(): Promise<AISettings>
    saveAI(settings: AISettings): Promise<unknown>
    aiModels(probe: AIProbe): Promise<string[]>
    testAI(probe: AIProbe): Promise<AIResult>
    seo(): Promise<SEOSettings>
    saveSEO(enabled:boolean): Promise<unknown>
    testIndexNow(): Promise<SubmissionResult>
    saveHttpNotify(settings: HttpNotifySettings): Promise<unknown>
    sensitiveWordSettings(): Promise<SensitiveWordSettings>
    saveSensitiveWordSettings(settings: SensitiveWordSettings, clearToken?: boolean): Promise<unknown>
    sensitiveWords(): Promise<SensitiveWord[]>
    saveSensitiveWord(word: SensitiveWord): Promise<SensitiveWord>
    deleteSensitiveWord(id: number): Promise<unknown>
    oauth(): Promise<OAuthSettings>
    saveOAuth(settings: Pick<OAuthSettings, 'providers'>): Promise<OAuthSettings>
    oidcStatus(): Promise<OIDCProviderStatus>
    saveOIDCStatus(enabled: boolean): Promise<OIDCProviderStatus>
    rotateOIDCSigningKey(): Promise<OIDCProviderStatus>
    resetOIDCSigningKey(): Promise<OIDCProviderStatus>
    deleteOIDCClient(clientId:string): Promise<boolean>
    oidcClientGrants(clientId:string, after?:string, userId?:string): Promise<{items:OIDCAdminGrant[];hasMore:boolean}>
    revokeOIDCClientGrant(clientId:string, userId?:string): Promise<boolean>
    oidcClients(): Promise<OIDCClient[]>
    createOIDCClient(input: OIDCClientInput): Promise<OIDCClientCredentials>
    updateOIDCClient(client: OIDCClient): Promise<OIDCClient>
    rotateOIDCClientSecret(clientId: string): Promise<OIDCClientCredentials>
  }
  audit: {
    authLogs(input?: import('../api/types.js').AuthLogFilter): Promise<import('../api/types.js').AuthLogPage>
    records(input: { page?: number; pageSize?: number; optUserId?: number; optType?: number; targetType?: number; targetId?: number }): Promise<PageResult<AdminOptRecord>>
  }
  assets: {
    frames(): Promise<import('../frames.js').AvatarFrame[]>
    saveFrame(input: Partial<import('../frames.js').AvatarFrame> & { svg?: string }): Promise<void>
    frameHistory(input: {code: string; before?: number}): Promise<import('../frames.js').FrameGrant[]>
    frameRecipients(input: { code: string; history: boolean; duration: string; search: string; page: number }): Promise<AdminFrameRecipientPage>
    frameGrant(input: {revokeId: number; reason?: string} | {code: string; userId: number; reason: string; expiresAt?: string}): Promise<void>
    badges(): Promise<AdminBadge[]>
    saveBadge(badge: AdminBadge): Promise<unknown>
    deleteBadge(code: string): Promise<unknown>
    badgeRecipients(input: { code: string; page?: number; pageSize?: number; search?: string }): Promise<AdminBadgeRecipientPage>
    updateBadgeRecipient(input: { code: string; userId: number | string; action: 'grant' | 'revoke'; reason: string }): Promise<unknown>
    files(input: { page?: number; pageSize?: number }): Promise<PageResult<AdminFileResource>>
  }
  pages: {
    links(): Promise<FriendLinkGroup[]>
    saveLinks(groups: FriendLinkGroup[]): Promise<unknown>
    sponsors(): Promise<SponsorsConfig>
    saveSponsors(config: SponsorsConfig): Promise<unknown>
    uploadImage(file: File): Promise<AdminImageUploadResult>
  }
  topics: {
    list(input: { page?: number; pageSize?: number; search?: string; moderationStatus?: string; categoryId?: number; userId?: number }): Promise<PageResult<AdminTopic>>
    reviewPosts(input: { page: number; pageSize: number; moderationStatus?: string; search?: string }): Promise<PageResult<ReviewPost>>
    source(topicId: number): Promise<TopicSource>
    setProcessStatus(topicId: number, processStatus: number): Promise<unknown>
    delete(topicId: number): Promise<unknown>
    setPin(topicId: number, pinWeight: number): Promise<unknown>
    setCategories(topicId: number, categoryId: number[]): Promise<unknown>
    review(kind: 'topic' | 'post', input: { id: number; version: number; action: 'approve' | 'reject' | 'recheck'; reason: string }): Promise<boolean>
    reviewBatch(kind: 'topic' | 'post', input: { items: ReviewBatchItem[]; action: 'approve' | 'reject' | 'recheck'; reason: string }): Promise<ReviewBatchResult>
  }
  users: {
    mfaStatus(userId: number): Promise<{ enabled: boolean }>
    resetMFA(userId: number, reason: string): Promise<unknown>
    lookup(input: { query: string; limit: number; byId?: boolean }): Promise<UserSearchHit[]>
    list(input: { page?: number; pageSize?: number; username?: string; userId?: number; email?: string; trustLevel?: number }): Promise<PageResult<AdminUser>>
    edit(input: { userId: number; validate: number; roleId: number; restrictionStatus?: 'normal' | 'suspended' | 'banned'; restrictionUntil?: string | null; restrictionReason?: string }): Promise<unknown>
    restrictionHistory(input: { userId: number; page?: number; pageSize?: number }): Promise<PageResult<UserRestrictionHistory>>
    roles(): Promise<{ name: string; value: number }[]>
    badgeOptions(userId: number): Promise<UserBadgeOptions>
    saveBadges(userId: number, badgeCodes: string[]): Promise<unknown>
    registrationInvitations(input?: { page?: number; pageSize?: number }): Promise<PageResult<RegistrationInvitation>>
    createRegistrationInvitation(input: { maxUses: number; expiresAt?: string | null; email?: string }): Promise<{ code: string; entry: RegistrationInvitation; emailQueued?: boolean }>
    revokeRegistrationInvitation(id: number): Promise<unknown>
    retryRegistrationInvitationEmail(id: number): Promise<unknown>
  }
  roles: {
    list(lang?: string): Promise<PageResult<AdminRole>>
    permissions(lang?: string): Promise<AdminPermissionOption[]>
    save(input: { id: number; roleName: string; permissions: number[] }): Promise<unknown>
    delete(id: number): Promise<unknown>
  }
  accessGroups: {
    overview(): Promise<AccessControlOverview>
    save(input: { id?: number; name: string; joinMode: 'invite_only' | 'application'; status: number }): Promise<number>
    delete(id: number): Promise<unknown>
    saveMember(input: { groupId: number; userId?: number | string; username?: string; memberRole: 'member' | 'manager' }): Promise<number>
    deleteMember(groupId: number, memberId: number): Promise<unknown>
    reviewApplication(groupId: number, memberId: number, approve: boolean): Promise<unknown>
  }
  categories: {
    list(): Promise<AdminCategory[]>
    save(category: AdminCategory): Promise<unknown>
    delete(id: number): Promise<unknown>
    access(): Promise<AccessControlOverview>
    saveAccess(categoryId: number, grants: { accessGroupId: number; level: number }[]): Promise<unknown>
    addModerator(categoryId: number, user: { userId?: number | string; username?: string }): Promise<unknown>
    deleteModerator(id: number): Promise<unknown>
  }
  moderators: {
    list(): Promise<AdminCategoryModerator[]>
    add(user: { userId?: number | string; username?: string }): Promise<unknown>
    delete(id: number): Promise<unknown>
  }
}

export interface UserRestrictionHistory {
  id: number
  userId: number
  actorId: number
  status: string
  until?: string | null
  reason: string
  createdAt: string
}

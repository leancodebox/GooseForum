export interface AttachmentInfo { id: number; filename: string; size: number; url: string }
export interface AttachmentPolicy { enabled: boolean; maxFileSizeKb: number; maxFilesPerPost: number; extensions: string[] }
export interface PagePayload<TProps = unknown, TComponent extends string = string> {
  component: TComponent
  props: TProps
  meta: PageMeta
  layout: LayoutPayload
  url: string
  version: string
}

export interface OIDCConsentPageProps { interaction: string }

export interface PageMeta {
  title: string
  description?: string
  canonical?: string
  prevUrl?: string
  nextUrl?: string
  robots?: string
  openGraph?: {
    title?: string
    description?: string
    type?: string
    url?: string
    siteName?: string
    image?: string
    publishedTime?: string
    modifiedTime?: string
    author?: string
    section?: string
    tags?: string[]
  }
  twitter?: {
    card?: string
    title?: string
    description?: string
    image?: string
  }
  jsonLd?: unknown
}

export interface ErrorPageProps {
  code: string
  title: string
  messageCode?: string
  params?: Record<string, unknown>
}

export type RegistrationCaptchaProvider = 'image' | 'none' | 'altcha' | 'hcaptcha' | 'recaptcha_v2' | 'recaptcha_v3'

export interface LoginPageProps {
  agreementTitles?: Record<string, { terms: string; privacy: string }>
  registrationCaptcha?: RegistrationCaptchaProvider
  captchaSiteKey?: string
  initialMode: 'login' | 'register' | 'forgot'
  redirectUrl: string
  oauthProviders: OAuthProviderPayload[]
  inviteOnly?: boolean
  invitationCode?: string
}

export interface OAuthProviderPayload {
  key: string
  displayName: string
  loginUrl: string
}

export interface ResetPasswordPageProps {
  token: string
}

type NavigationIconNode = [string, Record<string, string | number>] | [string, Record<string, string | number>, NavigationIconNode[]]

export interface LayoutPayload {
  icons?: Record<string, { name: string; size: number; node: NavigationIconNode[] }>
  site: SitePayload
  viewer: ViewerPayload
  header?: NavItemPayload[]
  sidebar: SidebarPayload
  footer: FooterPayload
  unread: UnreadStatusPayload
  theme: ThemePayload
}

export interface ThemePayload {
  enabled: boolean
  href?: string
  colors?: Record<string, string>
  current: 'gf-light' | 'gf-dark'
  themeColor: string
}

export const siteThemeTokenKeys = [
  'color-base-100',
  'color-base-200',
  'color-base-300',
  'color-base-content',
  'color-icon-muted',
  'color-line',
  'color-primary',
  'color-primary-content',
  'color-secondary',
  'color-secondary-content',
  'color-accent',
  'color-accent-content',
  'color-neutral',
  'color-neutral-content',
  'color-info',
  'color-info-content',
  'color-success',
  'color-success-content',
  'color-warning',
  'color-warning-content',
  'color-error',
  'color-error-content',
  'radius-selector',
  'radius-field',
  'radius-box',
  'size-selector',
  'size-field',
  'border',
  'depth',
] as const

export type SiteThemeTokenKey = typeof siteThemeTokenKeys[number]

export interface SiteThemeTokens {
  'color-base-100': string
  'color-base-200': string
  'color-base-300': string
  'color-base-content': string
  'color-icon-muted': string
  'color-line': string
  'color-primary': string
  'color-primary-content': string
  'color-secondary': string
  'color-secondary-content': string
  'color-accent': string
  'color-accent-content': string
  'color-neutral': string
  'color-neutral-content': string
  'color-info': string
  'color-info-content': string
  'color-success': string
  'color-success-content': string
  'color-warning': string
  'color-warning-content': string
  'color-error': string
  'color-error-content': string
  'radius-selector': string
  'radius-field': string
  'radius-box': string
  'size-selector': string
  'size-field': string
  border: string
  depth: string
}

export function createEmptySiteThemeTokens(): SiteThemeTokens {
  return {
    'color-base-100': '',
    'color-base-200': '',
    'color-base-300': '',
    'color-base-content': '',
    'color-icon-muted': '',
    'color-line': '',
    'color-primary': '',
    'color-primary-content': '',
    'color-secondary': '',
    'color-secondary-content': '',
    'color-accent': '',
    'color-accent-content': '',
    'color-neutral': '',
    'color-neutral-content': '',
    'color-info': '',
    'color-info-content': '',
    'color-success': '',
    'color-success-content': '',
    'color-warning': '',
    'color-warning-content': '',
    'color-error': '',
    'color-error-content': '',
    'radius-selector': '',
    'radius-field': '',
    'radius-box': '',
    'size-selector': '',
    'size-field': '',
    border: '',
    depth: '',
  }
}

export function cloneSiteThemeTokens(tokens: SiteThemeTokens): SiteThemeTokens {
  return { ...tokens }
}

export interface SiteThemeConfig {
  version: number
  enabled: boolean
  themes: SiteThemeDefinition[]
  prepublish?: SiteThemePrepublish
  publishedAt?: string
}

export interface SiteThemeDefinition {
  name: 'gf-light' | 'gf-dark'
  label: string
  colorScheme: 'light' | 'dark'
  tokens: SiteThemeTokens
}

export interface SiteThemePrepublish {
  enabled: boolean
  themes: SiteThemeDefinition[]
  updatedAt?: string
}

export interface ThemePreviewProps {
  theme: SiteThemeConfig
  defaults: SiteThemeConfig
}

export interface UnreadStatusPayload {
  notifications: boolean
  messages: boolean
  moderationReports?: boolean
}

export type ImageUploadMode = 'proxy' | 'direct'

export interface SitePayload {
  defaultLocale?: string
  name: string
  description: string
  logo: string
  favicon: string
  touchIcon?: string
  externalLinks?: string
  brandType: string
  brandText: string
  brandImage: string
  imageUploadMode?: ImageUploadMode
}

export interface ViewerPayload {
  interactionMail?: boolean
	trustLevel?: number
	 restrictionStatus?: 'normal' | 'suspended' | 'banned'
	 restrictionUntil?: string | null
	 restrictionReason?: string
  id: number
  username: string
  nickname?: string
  email: string
  avatarUrl: string
  isAuthenticated: boolean
  canAccessAdmin: boolean
  isModerator: boolean
  requiresEmailVerification: boolean
  adminPermissions: number[]
}

export interface CategoryNavPayload {
  id: number
  label: string
  url: string
  color: string
  icon?: string
}

export interface NavItemPayload {
  icon?: string
  key: string
  label: string
  i18nLabel?: string
  url: string
}

export interface SidebarPayload {
  main?: NavItemPayload[]
  resources?: NavItemPayload[]
  hiddenSystemLinks?: string[]
  groups?: Array<{
    key: string
    title: string
    i18nLabel?: string
    items: NavItemPayload[]
  }>
  categories: CategoryNavPayload[]
  activeKey: string
}

export interface FooterPayload {
  links: Array<{ name: string; url: string }>
  primary: string[]
}

export interface PaginationPayload {
  page: number
  nextPage: number
  hasNext: boolean
  nextUrl: string
}

export interface CursorPagination {
  nextCursor: number
  hasNext: boolean
}

export interface HomeProps {
  publicMaxTopicId?: number
  sort: string
  tabs: Array<{ key: string; label?: string; url: string; active: boolean }>
  topics: TopicPayload[]
  pagination: PaginationPayload
  announcement: {
    items?: Array<{ id: string; title: string; html: string }>
    enabled: boolean
    html: string
    publishedAt?: number | string
  }
}

export interface TopicDetailProps {
  answers?: Array<{postId: number; postNo: number; excerpt: string}>
  topic: TopicDetailPayload
  postStream: PostWindowPayload
  hotTopics: TopicPayload[]
  permissions: {
    isOwnTopic: boolean
    canPost: boolean
    canManageAnswers?: boolean
    canCloseDiscussion?: boolean
    canReopenDiscussion?: boolean
    canTakeOverDiscussion?: boolean
    managerClose?: boolean
    canModerateTopic: boolean
  }
}

export interface TopicCategoryPayload {
  id: number
  name: string
  url: string
  color: string
  icon?: string
}

export interface TopicDetailPayload {
  isQuestion?: boolean
  id: number
  title: string
  description: string
  url: string
  topicStatus: number
  processStatus: number
  discussionClosed?: boolean
  discussionClosedByAuthor?: boolean
  author: {
    id: number
    username: string
    nickname?: string
    avatarUrl: string
    wornBadge?: UserBadgePayload | null
  }
  participants: Array<{ id: number; username: string; nickname?: string; avatarUrl: string; wornBadge?: UserBadgePayload | null }>
  categories: TopicCategoryPayload[]
  replyCount: number
  maxPostNo: number
  viewCount: number
  likeCount: number
  isLiked: boolean
  isBookmarked: boolean
  isWatched: boolean
  createdAt: string
  updatedAt: string
  lastPostedAt?: string
}

export interface PostPayload {
  attachments?: AttachmentInfo[]
  version?: number
  sourceVersion?: 0 | 1
  id: number
  topicId: number
  postNo: number
  content: string
  renderedContent: string
  processStatus: number
  isHidden: boolean
  canModerate: boolean
  author: {
    id: number
    username: string
    nickname?: string
    avatarUrl: string
    wornBadge?: UserBadgePayload | null
  }
  createdAt: string
  replyToPostId?: number
  replyToUserId?: number
  replyToUsername?: string
  isOwnPost: boolean
  updatedAt?: string
}

export interface ReplyTargetPayload {
  id: number
  postNo?: number
  author: {
    id: number
    username: string
    nickname?: string
    avatarUrl: string
    wornBadge?: UserBadgePayload | null
  }
  renderedContent?: string
  unavailable?: boolean
}

export interface PostWindowPayload {
  posts: PostPayload[]
  replyTargets: ReplyTargetPayload[]
  anchorPostId?: number
  beforePostNo?: number
  afterPostNo?: number
  hasBefore: boolean
  hasAfter: boolean
  total: number
  maxPostNo: number
}

export interface TopicPayload {
  isQuestion?: boolean
  solved?: boolean
  id: number
  title: string
  description: string
  url: string
  author: {
    id: number
    username: string
    nickname?: string
    avatarUrl: string
    wornBadge?: UserBadgePayload | null
  }
  participants: Array<{ id: number; username: string; nickname?: string; avatarUrl: string; wornBadge?: UserBadgePayload | null }>
  categories: TopicCategoryPayload[]
  replyCount: number
  viewCount: number
  pinWeight: number
  processStatus: number
  discussionClosed?: boolean
  activityText: string
  lastUpdateTime: string
  unseen?: boolean
}

export interface ModerationPageProps {
  categoryTabs: Array<{ key: string; label?: string; color?: string; url: string; active: boolean }>
  topics: TopicPayload[]
  pagination: PaginationPayload
}

export interface ModerationLogSubject {
  type: 'topic' | 'post' | 'category' | 'user' | 'system' | string
  id: number
  title: string
  url?: string
  excerpt?: string
}

export interface ModerationLogItem {
  id: number
  action: string
  actor: {
    id: number
    username: string
    avatarUrl: string
  }
  subject: ModerationLogSubject
  categories: Array<{ id: number; name: string; url: string; color: string }>
  messageCode: string
  params: Record<string, unknown>
  createdAt: string
}

export interface ModerationLogListResponse extends CursorPagination {
  items: ModerationLogItem[]
}

export interface ModerationReportItem {
  id: number
  targetType: 'topic' | 'post'
  targetId: number
  targetUrl: string
  title: string
  excerpt: string
  reason: string
  note: string
  status: string
  resolution: string
  reporter: {
    id: number
    nickname?: string
    username: string
    avatarUrl: string
  }
  handler: {
    id: number
    nickname?: string
    username: string
    avatarUrl: string
  }
  categories: Array<{ id: number; name: string; url: string; color: string }>
  createdAt: string
  handledAt?: string
}

export interface ModerationReportListResponse extends CursorPagination {
  items: ModerationReportItem[]
}

export interface UserCardPayload {
	trustLevel?: number
  userId: number
  username: string
  nickname: string
  avatarUrl: string
  profileCoverUrl: string
  bio: string
  signature: string
  websiteName: string
  website: string
  prestige: number
  externalInformation: Record<string, { link?: string }>
  isAdmin: boolean
  topicCount: number
  replyCount: number
  likeReceivedCount: number
  likeGivenCount: number
  followerCount: number
  followingCount: number
  collectionCount: number
  isOnline: boolean
  isFollowing: boolean
  isSelf: boolean
  badges: UserBadgePayload[]
  wornBadge?: UserBadgePayload | null
  lastActiveTime: string
  createdAt: string
}

export interface UserProfileProps {
  user: UserCardPayload
  section: 'summary' | 'activity' | 'badges'
  activityTab: 'timeline' | 'topics' | 'likes' | 'following' | 'followers'
  tabs: Array<{ key: string; label?: string; url: string; active: boolean }>
  activityTabs: Array<{ key: string; label?: string; url: string; active: boolean }>
  pagination: PaginationPayload
  badges: UserBadgePayload[]
  topics: TopicPayload[]
  activities: UserActivityPayload[]
  likes: UserLikePayload[]
  following: UserConnectionPayload[]
  followers: UserConnectionPayload[]
  isOwnProfile: boolean
  canMessage: boolean
  canFollow: boolean
  messageUrl: string
  settingsUrl: string
}

export interface BadgePayload {
  code: string
  type: string
  grantMode: string
  name: string
  description: string
  iconType: string
  iconKey: string
  iconUrl: string
  color: string
  level: string
  isEnabled: boolean
  isWearable: boolean
  sortOrder: number
}

export interface UserBadgePayload extends BadgePayload {
  source: string
  reason: string
  grantedAt: string
}

export interface UserActivityPayload {
  id: number
  action: number
  subjectType: string
  subjectId: number
  contentPreview: string
  url: string
  label: string
  createdAt: string
}

export interface UserLikePayload {
  id: number
  topicId: number
  title: string
  url: string
  likedAt: string
}

export interface UserConnectionPayload {
  id: number
  username: string
  nickname: string
  avatarUrl: string
  bio: string
  url: string
}

export interface CategoryPageProps {
  category: {
    id: number
    name: string
    description: string
    icon: string
    color: string
    url: string
  }
  sort: string
  tabs: Array<{ key: string; label?: string; url: string; active: boolean }>
  topics: TopicPayload[]
  pagination: PaginationPayload
}

export interface CategoriesPageProps {
  categories: CategoryDirectoryPayload[]
  total: number
}

export interface CategoryDirectoryPayload {
  id: number
  name: string
  description: string
  icon: string
  color: string
  url: string
  topicCount: number
}

export interface UserSearchHit { id: string; username: string; nickname?: string }

export interface MembersPageProps {
  query?: string
  results?: UserSearchHit[]
  members: MemberDirectoryPayload[]
  previousUrl: string
  pagination: PaginationPayload
}

export interface MemberDirectoryPayload {
  id: number
  username: string
  nickname: string
  avatarUrl: string
  wornBadge?: UserBadgePayload | null
  bio: string
  prestige: number
  topicCount: number
  replyCount: number
  lastActiveAt?: string
  joinedAt: string
  url: string
}

export interface LinksPageProps {
  groups: LinkGroupPayload[]
  totalCount: number
}

export interface LinkGroupPayload {
  name: string
  emoji: string
  color: string
  links: FriendLinkPayload[]
}

export interface FriendLinkPayload {
  name: string
  desc: string
  url: string
  logoUrl: string
}

export interface SponsorsPageProps {
  sections: SponsorSectionPayload[]
  totalCount: number
  content: SponsorsPageIntroPayload
  contact: SponsorsContactPayload
  rules: SponsorsRulePayload[]
}

export interface SponsorSectionPayload {
  key: string
  label: string
  tone: string
  sponsors: SponsorPayload[]
}

export interface SponsorPayload {
  name: string
  message: string
  link: string
  avatarUrl: string
}

export interface SponsorsPageIntroPayload {
  title: string
  description: string
}

export interface SponsorsContactPayload {
  title: string
  description: string
  buttonText: string
  buttonLink: string
}

export interface SponsorsRulePayload {
  content: string
}

export interface NotificationsPageProps {
  total: number
  unreadCount: number
  notifications: NotificationPayload[]
  pagination: PaginationPayload
}

export type NotificationFilter = 'all' | 'unread'

export interface NotificationListResponse extends CursorPagination {
  items: NotificationPayload[]
  unreadCount: number
}

export type NotificationTemplateKey =
  | 'notifications.templates.trustPromotion'
  | 'notifications.templates.mention'
  | 'notifications.templates.comment'
  | 'notifications.templates.postReply'
  | 'notifications.templates.topicPost'
  | 'notifications.templates.follow'
  | 'notifications.templates.badge'

export interface DraftsPageProps {
  total: number
  drafts: DraftPayload[]
  pagination: PaginationPayload
}

export interface DraftPayload {
  id: number
  title: string
  description: string
  editUrl: string
  replyCount: number
  viewCount: number
  processStatus: number
  updatedAt: string
  createdAt: string
  categories: Array<{ id: number; name: string; url: string; color: string }>
}

export interface NotificationPayload {
  id: number
  eventType: string
  isRead: boolean
  createdAt: string
  title: string
  content: string
  actor: {
    id: number
    username: string
    avatarUrl?: string
  }
  topic?: {
    id: number
    title: string
    url: string
  }
  payload: {
    title?: string
    content?: string
    templateKey?: NotificationTemplateKey
    templateParams?: NotificationTemplateParams
    actorId: number
    actorName?: string
    topicId?: number
    postId?: number
    postNo?: number
    topicTitle?: string
    metadata?: {
      followerName?: string
      badgeCode?: string
      badgeName?: string
      badgeIconUrl?: string
      profileUrl?: string
    }
  }
}

export interface NotificationTemplateParams {
  trustLevel?: number
  preview?: string
  followerName?: string
  badgeCode?: string
  badgeName?: string
}

export interface MessagesPageProps {
  conversations: ChatItemPayload[]
  suggestedUsers: UserConnectionPayload[]
}

export interface ChatItemPayload {
  id: number
  peerId: number
  peerNickname?: string
  peerUsername: string
  peerAvatar: string
  lastMsg: string
  lastMsgTime: string
  unreadCount: number
  convId: number
  peerUrl: string
}

export interface PrivacySettingsPayload {
  showActivity: boolean
  showTopics: boolean
  showFollowing: boolean
}

export interface SettingsPageProps {
  avatarPresets: Array<{ file: string; url: string }>
  currentPresetFile: string
  privacy: PrivacySettingsPayload
  user: SettingsUserPayload
  stats: {
    topicCount: number
    replyCount: number
    followerCount: number
    followingCount: number
    likeReceivedCount: number
    likeGivenCount: number
    collectionCount: number
    createdAt: string
  }
  tabs: Array<{ key: string; label?: string; url: string; active: boolean }>
}

export interface SettingsUserPayload {
	trustLevel?: number
  id: number
  username: string
  email: string
  nickname: string
  locale: string
  avatarUrl: string
  profileCoverUrl: string
  bio: string
  signature: string
  websiteName: string
  website: string
  prestige: number
  createdAt: string
  externalInformation: Record<string, { link?: string }>
  wornBadgeCode: string
  badges: UserBadgePayload[]
  wearableBadges: UserBadgePayload[]
  wornBadge?: UserBadgePayload | null
}

export interface PublishPageProps {
  topicId: number
  isEditing: boolean
  categories: PublishCategoryPayload[]
  topic: {
    postId?: number
    oneboxHtml?: string
    attachments?: AttachmentInfo[]
    version?: number
    sourceVersion?: 0 | 1
    title: string
    content: string
    categoryIds: number[]
    topicStatus: number
  }
}

export type AccessGroupsPageProps = Record<string, never>

export interface PublishCategoryPayload {
  isQuestion?: boolean
  id: number
  name: string
  color: string
  isRestricted: boolean
  canCreate: boolean
}

export interface SearchPageProps {
  questionFilter?: string
  query: string
  sort: 'relevance' | 'new' | 'updated'
  matches: Record<number, {
    postId: number
    postNo: number
    excerpt: Array<{ text: string; matched: boolean }>
  }>
  topics: TopicPayload[]
  total: number
  totalPages: number
  pagination: PaginationPayload
}

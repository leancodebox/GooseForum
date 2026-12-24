import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type {
  AnyPagePayload,
  GooseSiteApi,
  LayoutPayload,
  SettingsPageProps,
  NotificationsPageProps,
  NotificationPayload,
  MessagesPageProps,
  ModerationReportItem,
  DraftsPageProps,
  ModerationPageProps,
  PublishPageProps,
  TopicDetailProps,
  ThemePreviewProps,
  UserProfileProps,
} from "@gooseforum/client";
import { createEmptySiteThemeTokens, pageComponents } from "@gooseforum/client";
import { GooseApp } from "../src/app/root";
import { prepareGoosePage } from "@gooseforum/runtime/prepared-page";
import { GooseI18nProvider } from "@gooseforum/runtime/i18n";
import { GooseRuntimeProvider, type GooseRuntime } from "@gooseforum/runtime";
import { unreadStatusEvent } from "@gooseforum/runtime/unread-status";

afterEach(() => {
  cleanup();
});

beforeAll(async () => {
  await Promise.all(pageComponents.map(prepareGoosePage));
});

const layout = {
  site: {
    name: "GooseForum",
    description: "",
    logo: "",
    favicon: "",
    brandType: "default",
    brandText: "",
    brandImage: "",
  },
  viewer: {
    id: 0,
    username: "",
    email: "",
    avatarUrl: "",
    isAuthenticated: false,
    canAccessAdmin: false,
    isModerator: false,
    requiresEmailVerification: false,
    adminPermissions: [],
  },
  header: [
    {
      key: "sponsors",
      label: "Sponsors",
      i18nLabel: "shell.nav.sponsors",
      url: "/sponsors",
    },
    {
      key: "links",
      label: "Links",
      i18nLabel: "shell.nav.links",
      url: "/links",
    },
  ],
  sidebar: {
    activeKey: "links",
    categories: [
      { id: 4, label: "Coding", url: "/c/Coding/4", color: "#8241d6" },
    ],
  },
  footer: {
    links: [{ name: "RSS", url: "/rss.xml" }],
    primary: ["GooseForum © 2024"],
  },
  unread: { notifications: false, messages: false },
  theme: { enabled: true, current: "gf-light", themeColor: "#fbfdff" },
} satisfies LayoutPayload;

function renderPage(page: AnyPagePayload, api: Partial<GooseSiteApi> = {}) {
  const toggleTheme = vi.fn();
  const setThemePreference = vi.fn();
  const navigate = vi.fn();
  const runtime: GooseRuntime = {
    api: { attachments: { policy: vi.fn().mockResolvedValue({ enabled: true, maxFileSizeKb: 5120, maxFilesPerPost: 5, extensions: [".txt"] }) }, ...api } as GooseSiteApi,
    currentUrl: page.url,
    isNavigating: false,
    locale: "zh",
    theme: "gf-light",
    navigate,
    queueFlash: vi.fn(),
    redirect: vi.fn(),
    refresh: vi.fn(),
    setLocale: vi.fn(),
    toggleTheme,
    setThemePreference,
  };
  render(
    <GooseI18nProvider locale="zh">
      <GooseRuntimeProvider runtime={runtime}>
        <GooseApp page={page} />
      </GooseRuntimeProvider>
    </GooseI18nProvider>,
  );
  return { navigate, toggleTheme, setThemePreference, user: userEvent.setup() };
}

function payload(
  component:
    | "home.index"
    | "links.index"
    | "sponsors.index"
    | "categories.index"
    | "members.index"
    | "category.index"
    | "search.index"
    | "user.profile"
    | "settings.index"
    | "notifications.index"
    | "messages.index"
    | "drafts.index"
    | "access-groups.index"
    | "moderation.index"
    | "error.index"
    | "publish.index"
    | "topic.detail"
    | "theme.preview",
  props: unknown,
): AnyPagePayload {
  return {
    component,
    props,
    layout: {
      ...layout,
      sidebar: {
        ...layout.sidebar,
        activeKey: component.replace(".index", ""),
      },
    },
    meta: { title: "Static page" },
    url: `/${component.replace(".index", "")}`,
    version: "1.0",
  } as AnyPagePayload;
}

function userProfileProps(): UserProfileProps {
  const topic: UserProfileProps["topics"][number] = {
    id: 20,
    title: "Profile topic",
    description: "A recent discussion",
    url: "/p/profile-topic/20",
    author: { id: 7, username: "alice", avatarUrl: "" },
    participants: [{ id: 7, username: "alice", avatarUrl: "" }],
    categories: [
      { id: 1, name: "Coding", url: "/c/Coding/1", color: "#8241d6" },
    ],
    replyCount: 8,
    viewCount: 120,
    pinWeight: 0,
    processStatus: 0,
    activityText: "",
    lastUpdateTime: new Date().toISOString(),
    unseen: false,
  };
  return {
    user: {
      userId: 7,
      username: "alice",
      nickname: "Alice",
      avatarUrl: "/alice.webp",
      profileCoverUrl: "/cover.webp",
      bio: "Builds the forum.",
      signature: "",
      websiteName: "Alice's site",
      website: "https://example.com",
      prestige: 1_250,
      externalInformation: { github: { link: "https://github.com/alice" } },
      isAdmin: true,
      topicCount: 12,
      replyCount: 34,
      likeReceivedCount: 56,
      likeGivenCount: 21,
      followerCount: 9,
      followingCount: 4,
      collectionCount: 6,
      isOnline: true,
      isFollowing: false,
      isSelf: false,
      badges: [],
      wornBadge: null,
      lastActiveTime: new Date().toISOString(),
      createdAt: "2025-01-02T08:00:00Z",
    },
    section: "summary",
    activityTab: "timeline",
    tabs: [
      { key: "summary", url: "/u/7", active: true },
      { key: "activity", url: "/u/7?section=activity", active: false },
      { key: "badges", url: "/u/7?section=badges", active: false },
    ],
    activityTabs: [
      { key: "timeline", url: "/u/7?section=activity", active: true },
      { key: "topics", url: "/u/7?section=activity&tab=topics", active: false },
      { key: "likes", url: "/u/7?section=activity&tab=likes", active: false },
      {
        key: "following",
        url: "/u/7?section=activity&tab=following",
        active: false,
      },
      {
        key: "followers",
        url: "/u/7?section=activity&tab=followers",
        active: false,
      },
    ],
    pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
    badges: [
      {
        code: "contributor",
        type: "system",
        grantMode: "manual",
        name: "Contributor",
        description: "Contributed to the community",
        iconType: "preset",
        iconKey: "contributor",
        iconUrl: "/badge.svg",
        color: "blue",
        level: "special",
        isEnabled: true,
        isWearable: true,
        sortOrder: 1,
        source: "manual",
        reason: "Thanks",
        grantedAt: "2026-01-01",
      },
    ],
    topics: [topic],
    activities: [
      {
        id: 1,
        action: 2,
        subjectType: "topic",
        subjectId: 20,
        contentPreview: "Profile topic",
        url: "/p/profile-topic/20",
        label: "post",
        createdAt: "2026-01-03T08:00:00Z",
      },
    ],
    likes: [],
    following: [],
    followers: [],
    isOwnProfile: false,
    canMessage: true,
    canFollow: true,
    messageUrl: "/messages?user=7",
    settingsUrl: "/settings",
  };
}

function settingsProps(): SettingsPageProps {
  return {
    avatarPresets: [{ file: "/static/pic/1.webp", url: "/static/pic/1.webp?t=1791244800" }],
    currentPresetFile: "",
    privacy: { showActivity: true, showTopics: true, showFollowing: true },
    user: {
      id: 7,
      username: "alice",
      email: "alice@example.com",
      nickname: "Alice",
      locale: "zh",
      avatarUrl: "/alice.webp",
      profileCoverUrl: "/cover.webp",
      bio: "Builds the forum.",
      signature: "",
      websiteName: "Alice's site",
      website: "https://example.com",
      prestige: 1250,
      createdAt: "2025-01-02",
      externalInformation: { github: { link: "https://github.com/alice" } },
      wornBadgeCode: "",
      badges: [],
      wearableBadges: [],
      wornBadge: null,
    },
    stats: {
      topicCount: 12,
      replyCount: 34,
      followerCount: 9,
      followingCount: 4,
      likeReceivedCount: 56,
      likeGivenCount: 21,
      collectionCount: 6,
      createdAt: "2025-01-02",
    },
    tabs: [
      { key: "profile", url: "/settings", active: true },
      { key: "account", url: "/settings?tab=account", active: false },
      { key: "sessions", url: "/settings?tab=sessions", active: false },
      { key: "privacy", url: "/settings?tab=privacy", active: false },
      { key: "binding", url: "/settings?tab=binding", active: false },
      { key: "applications", url: "/settings?tab=applications", active: false },
    ],
  };
}

it('links a localized trust promotion notification to personal level details', async () => {
  const props = notificationsProps()
  props.notifications = [{ id: 101, eventType: 'system', isRead: false, createdAt: '2026-10-20T00:00:00Z', title: '', content: '', actor: { id: 0, username: '' }, payload: { actorId: 0, templateKey: 'notifications.templates.trustPromotion', templateParams: { trustLevel: 200 } } }]
  const markRead = vi.fn().mockResolvedValue(true)
  const { user, navigate } = renderPage(payload('notifications.index', props), { notifications: { markRead } as unknown as GooseSiteApi['notifications'] })
  const link = await screen.findByRole('link', { name: '你已晋升为「稳定成员」，查看当前权限与额度' })
  expect(link.getAttribute('href')).toBe('/settings?tab=account')
  await user.click(link)
  expect(markRead).toHaveBeenCalledWith(101)
  expect(navigate).toHaveBeenCalled()
})

it('shows current level limits and the next level changes without usage polling', async () => {
  const originalURL = window.location.href
  window.history.replaceState(null, '', '/settings?tab=account')
  try {
    const limits = { level: 0, allowImageUpload: true, maxDailyTopics: 3, maxDailyReplies: 10, maxDailyUploads: 10, maxImagesPerPost: 1, maxExternalLinksPerPost: 2, maxMentionsPerPost: 2 }
    const trustLevel = vi.fn().mockResolvedValue({ level: 0, locked: false, visitDays: 1, topicsVisited: 3, createdAt: '2026-01-01T00:00:00Z', next: { level: 100, minVisitDays: 2, minTopicsVisited: 5, minAccountAgeHours: 24 }, limits, nextLimits: { ...limits, level: 100, maxDailyTopics: 10, maxDailyReplies: null, maxImagesPerPost: null }, registrationCooldown: { minPostAccountAgeMinutes: 0, minUploadAccountAgeMinutes: 1440 }, communityUploadsEnabled: true, communityUploadRoleExempt: true })
    renderPage(payload('settings.index', settingsProps()), { users: { trustLevel } as unknown as GooseSiteApi['users'] })
    const table = await screen.findByRole('table')
    const row = within(table).getByRole('row', { name: /每日回复/ })
    expect(row.textContent).toContain('10')
    expect(row.textContent).toContain('不限')
    expect(screen.getByText('角色账号的社区图片上传豁免每日上传额度和上传冷静期；头像仍受限制。')).toBeTruthy()
    expect(trustLevel).toHaveBeenCalledOnce()
  } finally { window.history.replaceState(null, '', originalURL) }
})

function notificationsProps(): NotificationsPageProps {
  return {
    total: 1,
    unreadCount: 1,
    notifications: [
      {
        id: 91,
        eventType: "comment",
        isRead: false,
        createdAt: "2026-09-14T08:00:00Z",
        title: "New comment",
        content: "Useful reply",
        actor: { id: 8, username: "bob", avatarUrl: "/bob.webp" },
        topic: { id: 20, title: "React migration", url: "/p/react/20" },
        payload: {
          actorId: 8,
          actorName: "bob",
          templateKey: "notifications.templates.comment",
          topicId: 20,
          topicTitle: "React migration",
        },
      },
    ],
    pagination: {
      page: 1,
      nextPage: 2,
      hasNext: false,
      nextUrl: "",
    },
  };
}

function messagesProps(): MessagesPageProps {
  return {
    conversations: [
      {
        id: 4,
        peerId: 9,
        peerUsername: "bob",
        peerAvatar: "/bob.webp",
        lastMsg: "Previous message",
        lastMsgTime: "2026-09-14T08:00:00Z",
        unreadCount: 2,
        convId: 4,
        peerUrl: "/u/9",
      },
      {
        id: 5,
        peerId: 11,
        peerUsername: "dave",
        peerAvatar: "/dave.webp",
        lastMsg: "Another conversation",
        lastMsgTime: "2026-09-13T08:00:00Z",
        unreadCount: 0,
        convId: 5,
        peerUrl: "/u/11",
      },
    ],
    suggestedUsers: [
      {
        id: 10,
        username: "carol",
        nickname: "Carol",
        avatarUrl: "/carol.webp",
        bio: "",
        url: "/u/10",
      },
      {
        id: 11,
        username: "dave",
        nickname: "Dave",
        avatarUrl: "/dave.webp",
        bio: "",
        url: "/u/11",
      },
    ],
  };
}

describe("AppShell and static pages", () => {
  it("receives host unread events without starting a second poll", async () => {
    vi.useFakeTimers();
    const unread = vi.fn();
    try {
      const page = payload("home.index", {
        sort: "", tabs: [], topics: [],
        pagination: { page: 1, nextPage: 0, hasNext: false, nextUrl: "" },
        announcement: { enabled: false, html: "", publishedAt: "" },
      });
      page.layout = { ...page.layout, viewer: { ...page.layout.viewer, id: 7, username: "alice", isAuthenticated: true } };
      renderPage(page, { notifications: { unread } as unknown as GooseSiteApi["notifications"] });
      await act(() => vi.advanceTimersByTimeAsync(30_000));
      expect(unread).not.toHaveBeenCalled();
      fireEvent(window, new CustomEvent(unreadStatusEvent, { detail: { messages: true } }));
      expect(screen.getByRole("button", { name: "alice" }).querySelector(".bg-destructive")).not.toBeNull();
      fireEvent(window, new CustomEvent(unreadStatusEvent, { detail: { messages: false, notifications: false } }));
      expect(screen.getByRole("button", { name: "alice" }).querySelector(".bg-destructive")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("renders the home topic hierarchy and pagination controls", () => {
    renderPage(
      payload("home.index", {
        sort: "",
        tabs: [
          { key: "latest", url: "/", active: true },
          { key: "hot", url: "/?sort=hot", active: false },
        ],
        topics: [
          {
            id: 9,
            title: "React migration",
            description: "Shared topic list",
            url: "/p/post/9",
            author: { id: 7, username: "alice", avatarUrl: "" },
            participants: [{ id: 7, username: "alice", avatarUrl: "" }],
            categories: [
              { id: 1, name: "Coding", url: "/c/Coding/1", color: "#8241d6" },
            ],
            replyCount: 12,
            viewCount: 650,
            pinWeight: 1,
            processStatus: 0,
            activityText: "",
            lastUpdateTime: new Date().toISOString(),
            unseen: true,
          },
        ],
        pagination: {
          page: 1,
          nextPage: 2,
          hasNext: true,
          nextUrl: "/?page=2",
        },
        announcement: {
          enabled: true,
          html: "<p><strong>System notice</strong></p>",
          publishedAt: new Date().toISOString(),
        },
      }),
    );
    expect(screen.getByRole("link", { name: "React migration" })).toBeTruthy();
    const topicCategories = document.querySelectorAll('a[href="/c/Coding/1"]');
    expect(topicCategories).toHaveLength(2);
    for (const topicCategory of topicCategories) {
      expect(topicCategory.classList.contains("leading-none")).toBe(true);
      expect(topicCategory.classList.contains("shrink-0")).toBe(true);
    }
    expect(screen.getAllByText("hot")).toHaveLength(2);
    const loadMoreButton = screen.getByRole("button", { name: "加载更多" });
    expect(loadMoreButton.classList.contains("focus-visible:ring-2")).toBe(true);
    expect(loadMoreButton.classList.contains("bg-clip-padding")).toBe(false);
    expect(loadMoreButton.classList.contains("focus-visible:border-ring")).toBe(
      false,
    );
    const topicTabs = screen
      .getByRole("link", { name: "最新" })
      .closest("nav");
    expect(topicTabs?.classList.contains("overflow-x-auto")).toBe(true);
    expect(topicTabs?.classList.contains("p-0.5")).toBe(true);
    expect(topicTabs?.getAttribute("data-filter")).toBe("group");
    expect(screen.getByRole("link", { name: "最新" }).getAttribute("aria-current")).toBe("page");
    const primaryNavItem = document.querySelector('aside a[href="/"]');
    const categoryNavItem = document.querySelector(
      'aside a[href="/c/Coding/4"]',
    );
    expect(primaryNavItem?.classList.contains("h-8")).toBe(true);
    expect(primaryNavItem?.classList.contains("gap-2")).toBe(true);
    expect(primaryNavItem?.classList.contains("focus-visible:ring-2")).toBe(
      true,
    );
    expect(primaryNavItem?.classList.contains("focus-visible:border-ring")).toBe(
      false,
    );
    expect(categoryNavItem?.classList.contains("h-7")).toBe(true);
    expect(categoryNavItem?.classList.contains("gap-2")).toBe(true);
    expect(categoryNavItem?.closest("ul")?.classList.contains("gap-px")).toBe(
      true,
    );
    const announcement = screen.getByLabelText("公告");
    expect(announcement.classList.contains("rounded-none")).toBe(true);
    expect(announcement.classList.contains("mb-0")).toBe(true);
    expect(announcement.classList.contains("lg:rounded-xl")).toBe(true);
    expect(announcement.classList.contains("lg:mb-3")).toBe(true);
    expect(announcement.classList.contains("border-y")).toBe(true);
    const announcementContent = screen
      .getByText("System notice")
      .closest(".gf-prose-announcement");
    expect(announcementContent).toBeTruthy();
    expect(announcementContent?.classList.contains("typeset")).toBe(true);
    expect(announcementContent?.getAttribute("data-content-variant")).toBe(
      "announcement",
    );
    expect(
      announcementContent?.classList.contains("typeset-announcement"),
    ).toBe(true);
  });

  it("renders the complete user summary hierarchy", () => {
    const props = userProfileProps();
    props.topics[0].categories[0].icon = "💻";
    renderPage(payload("user.profile", props));

    expect(
      screen.getByRole("heading", { level: 1, name: "Alice" }),
    ).toBeTruthy();
    expect(screen.getByText("@alice")).toBeTruthy();
    expect(screen.getByText("Admin")).toBeTruthy();
    expect(screen.getByText("最近活跃")).toBeTruthy();
    expect(screen.queryByText(/上次活跃/)).toBeNull();
    const cover = document.querySelector('[data-slot="profile-cover"]');
    expect(cover?.getAttribute("style")).toContain('url("/cover.webp")');
    const bio = screen
      .getAllByText("Builds the forum.")
      .find((element) => element.tagName === "P")!;
    expect(bio).toBeTruthy();
    expect(bio.classList.contains("max-w-3xl")).toBe(false);
    expect(bio.parentElement?.classList.contains("flex-1")).toBe(true);
    expect(screen.getByText("1.3k")).toBeTruthy();
    const recentTopics = screen.getByRole("heading", { name: "近期主题" }).closest("section")!;
    const recentTopic = within(recentTopics).getByText("Coding").closest("a")!;
    expect(recentTopic.getAttribute("href")).toBe("/p/profile-topic/20");
    expect(within(recentTopic).getByText("💻")).toBeTruthy();
    expect(within(recentTopic).queryByRole("link")).toBeNull();
    expect(screen.getByText("Contributor")).toBeTruthy();
    const recentActivity = document.querySelector('[data-slot="recent-user-activity"]');
    expect(recentActivity?.classList.contains("gap-2")).toBe(true);
    expect(recentActivity?.classList.contains("flex-col")).toBe(true);
    expect(recentActivity?.classList.contains("divide-y")).toBe(false);
    expect(
      screen.getByRole("link", { name: "GitHub" }).getAttribute("rel"),
    ).toBe("noopener noreferrer ugc");
  });

  it("places the own-profile edit action beside the display name and status badges", () => {
    const props = userProfileProps();
    props.isOwnProfile = true;
    props.canMessage = false;
    props.canFollow = false;
    renderPage(payload("user.profile", props));

    const heading = screen.getByRole("heading", { level: 1, name: "Alice" });
    const editLink = screen.getByRole("link", { name: "编辑资料" });
    const identityRow = heading.parentElement!;
    expect(identityRow.contains(editLink)).toBe(true);
    expect(within(identityRow).getByText("Admin")).toBeTruthy();
    expect(within(identityRow).getByText("最近活跃")).toBeTruthy();
    expect(editLink.getAttribute("href")).toBe(props.settingsUrl);
    expect(editLink.getAttribute("data-slot")).toBe("badge");
  });

  it("updates follow state through the shared site API", async () => {
    const follow = vi.fn().mockResolvedValue(true);
    const { user } = renderPage(payload("user.profile", userProfileProps()), {
      users: { follow } as unknown as GooseSiteApi["users"],
    });

    await user.click(screen.getByRole("button", { name: "关注" }));
    expect(follow).toHaveBeenCalledWith(7, false);
    expect(await screen.findByRole("button", { name: "已关注" })).toBeTruthy();
  });

  it("renders profile topic activity with the shared topic table", () => {
    const props = userProfileProps();
    props.section = "activity";
    props.activityTab = "topics";
    props.tabs = props.tabs.map((tab) => ({
      ...tab,
      active: tab.key === "activity",
    }));
    props.activityTabs = props.activityTabs.map((tab) => ({
      ...tab,
      active: tab.key === "topics",
    }));
    renderPage(payload("user.profile", props));

    expect(screen.getByRole("navigation", { name: "用户动态" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Profile topic" })).toBeTruthy();
    expect(
      within(screen.getByRole("navigation", { name: "用户动态" }))
        .getByRole("link", { name: "主题" })
        .getAttribute("aria-current"),
    ).toBe("page");
  });

  it("saves a preset avatar using the path accepted by the server", async () => {
    const savePresetAvatar = vi.fn().mockResolvedValue({ avatarUrl: "/static/pic/1.webp" });
    const { user } = renderPage(payload("settings.index", settingsProps()), {
      users: { savePresetAvatar } as unknown as GooseSiteApi["users"],
    });
    await user.click(screen.getAllByRole("button", { name: "选择预设头像" })[0]);
    await user.click(screen.getByRole("button", { name: "应用头像" }));
    expect(savePresetAvatar).toHaveBeenCalledWith("/static/pic/1.webp");
  });

  it("keeps personal upload available when the preset catalog is empty", async () => {
    const { user } = renderPage(payload("settings.index", { ...settingsProps(), avatarPresets: [] }), { users: {} as GooseSiteApi["users"] });
    expect(screen.queryByRole("heading", { name: "预设头像" })).toBeNull();
    expect(screen.queryByRole("button", { name: "选择预设头像" })).toBeNull();
    expect(screen.queryByRole("button", { name: "上传自定义" })).toBeNull();
    const fileInput = document.querySelector<HTMLInputElement>('input[type="file"][accept="image/*"]')!;
    const chooseFile = vi.spyOn(fileInput, "click");
    await user.click(screen.getByRole("button", { name: "更换头像" }));
    expect(chooseFile).toHaveBeenCalledOnce();
  });

  it("edits and saves the React settings profile", async () => {
    const saveInfo = vi.fn().mockResolvedValue(undefined);
    const saveCover = vi.fn().mockResolvedValue(undefined);
    const { user } = renderPage(payload("settings.index", settingsProps()), {
      users: { saveInfo, saveCover, trustLevel: vi.fn().mockResolvedValue({ limits: { allowProfileCover: true } }) } as unknown as GooseSiteApi["users"],
    });

    expect(
      await screen.findByRole("heading", { level: 1, name: "Alice" }),
    ).toBeTruthy();
    expect(
      screen.getAllByRole("button", { name: "选择预设头像" }),
    ).toHaveLength(1);
    const cover = document.querySelector('[data-slot="profile-cover"]');
    expect(cover?.getAttribute("style")).toContain('url("/cover.webp")');
    expect(
      cover?.contains(await screen.findByRole("button", { name: "设置封面" })),
    ).toBe(true);
    expect(screen.getAllByRole("button", { name: "更换头像" })).toHaveLength(
      1,
    );
    const bio = screen
      .getAllByText("Builds the forum.")
      .find((element) => element.tagName === "P")!;
    expect(bio.classList.contains("max-w-3xl")).toBe(false);
    expect(bio.parentElement?.classList.contains("flex-1")).toBe(true);
    const nickname = screen.getByRole("textbox", { name: "显示名称" });
    await user.clear(nickname);
    await user.type(nickname, "Builder");
    await user.click(screen.getByRole("button", { name: "保存资料" }));
    expect(saveInfo).toHaveBeenCalledWith(
      expect.objectContaining({ nickname: "Builder", locale: "zh" }),
    );
    expect(await screen.findByText("资料已保存。")).toBeTruthy();
  });

  it("hides the cover editor when the trust level does not permit it", async () => {
    const trustLevel = vi.fn().mockResolvedValue({ limits: { allowProfileCover: false } });
    renderPage(payload("settings.index", settingsProps()), {
      users: { saveCover: vi.fn(), trustLevel } as unknown as GooseSiteApi["users"],
    });
    await vi.waitFor(() => expect(trustLevel).toHaveBeenCalled());
    expect(screen.queryByRole("button", { name: "设置封面" })).toBeNull();
  });

  it("keeps the current settings until ready and ignores superseded tab requests", async () => {
    let finish!: (value: []) => void;
    const oauthBindings = vi.fn(() => new Promise<[]>(resolve => { finish = resolve; }));
    const oidcGrants = vi.fn().mockResolvedValue([]);
    const mfaStatus = vi.fn().mockResolvedValue({enabled:false, available:true, remainingCodes:0});
    const { user } = renderPage(payload("settings.index", settingsProps()), {
      users: { oauthBindings, oidcGrants, mfaStatus } as unknown as GooseSiteApi["users"],
    });
    const tab = (name:string) => screen.getByRole("tab", {name});
    const originalUrl = location.href;
    await user.click(tab("绑定"));
    expect(tab("资料").getAttribute("aria-selected")).toBe("true");
    expect(location.href).toBe(originalUrl);
    expect(oauthBindings).toHaveBeenCalledOnce();
    await user.click(tab("授权应用"));
    await act(async () => finish([]));
    expect(tab("授权应用").getAttribute("aria-selected")).toBe("true");
    expect(location.search).toContain("tab=applications");
    await user.click(tab("资料"));
    expect(mfaStatus).toHaveBeenCalledOnce();
  });

  it("refreshes the remaining recovery code count when opening MFA settings", async () => {
    const props = settingsProps();
    props.tabs.push({key:"mfa",url:"/settings?tab=mfa",active:false});
    const mfaStatus = vi.fn()
      .mockResolvedValueOnce({ enabled: true, available: true, remainingCodes: 10 })
      .mockResolvedValue({ enabled: true, available: true, remainingCodes: 9 });
    const { user } = renderPage(payload("settings.index", props), {
      users: { mfaStatus } as unknown as GooseSiteApi["users"],
    });
    const originalUrl = location.href;
    await waitFor(() => expect(mfaStatus).toHaveBeenCalledOnce());
    await user.click(screen.getByRole("tab", { name: "双因素认证" }));
    expect(await screen.findByText(/剩余 9 个恢复码/)).toBeTruthy();
    window.history.replaceState(null, "", originalUrl);
  });

  it("attributes an MFA load failure to MFA rather than the binding list", async () => {
    const mfaStatus = vi.fn().mockRejectedValue(new Error("offline"));
    const { user } = renderPage(payload("settings.index", settingsProps()), {
      users: { mfaStatus, oauthBindings: vi.fn().mockResolvedValue([]) } as unknown as GooseSiteApi["users"],
    });
    await waitFor(() => expect(mfaStatus).toHaveBeenCalledOnce());
    await user.click(screen.getByRole("tab", { name: "绑定" }));
    await waitFor(() => expect(mfaStatus).toHaveBeenCalledTimes(2));
    expect(screen.queryByText("账号绑定加载失败。")).toBeNull();
    expect(screen.getByRole("tab", { name: "资料" }).getAttribute("aria-selected")).toBe("true");
  });

  it("keeps the current tab on mail load failure and waits for the retry before switching", async () => {
    const originalUrl = location.href;
    const props = settingsProps();
    props.tabs.push({ key: "notifications", url: "/settings?tab=notifications", active: false });
    let finish!: () => void;
    const pending = new Promise<void>(resolve => { finish = resolve; });
    const interactionMail = vi.fn(async () => {
      await pending;
      return { enabled: false, types: null, allowed: ["comment"], available: true, revision: 2, address: "***@example.invalid", daily: 3, hours: 2 };
    });
    interactionMail.mockRejectedValueOnce(new Error());
    const { user } = renderPage(payload("settings.index", props), {
      users: { interactionMail } as unknown as GooseSiteApi["users"],
    });
    try {
      const mail = screen.getByRole("tab", { name: "互动邮件" });
      await user.click(mail);
      expect((await screen.findByRole("alert")).textContent).toContain("加载失败，请稍后重试。");
      expect(location.href).toBe(originalUrl);
      await user.click(mail);
      expect(screen.getByRole("tab", { name: "资料" }).getAttribute("aria-selected")).toBe("true");
      expect(screen.queryByText("...")).toBeNull();
      finish();
      await screen.findByRole("checkbox", { name: /互动邮件/ });
      expect(interactionMail).toHaveBeenCalledTimes(2);
    } finally {
      window.history.replaceState(null, "", originalUrl);
    }
  });

  it("keeps the current tab after load failure and allows a retry", async () => {
    const oauthBindings = vi.fn().mockRejectedValueOnce(new Error("offline")).mockResolvedValue([]);
    const { user } = renderPage(payload("settings.index", settingsProps()), {
      users: { oauthBindings } as unknown as GooseSiteApi["users"],
    });
    const binding = screen.getByRole("tab", { name: "绑定" });
    const originalUrl = location.href;
    await user.click(binding);
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(location.href).toBe(originalUrl);
    expect(binding.getAttribute("aria-selected")).toBe("false");
    await user.click(binding);
    await waitFor(() => expect(binding.getAttribute("aria-selected")).toBe("true"));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(oauthBindings).toHaveBeenCalledTimes(2);
    window.history.replaceState(null, "", originalUrl);
  });

  it("loads bindings and authorized apps only when their settings surface is opened", async () => {
    const oauthBindings = vi
      .fn()
      .mockResolvedValue([
        { key: "github", displayName: "GitHub", enabled: true, bound: true },
      ]);
    const oidcGrants = vi.fn().mockResolvedValue([
      {
        clientId: "docs",
        name: "Docs",
        scopes: ["openid", "profile"],
        grantedAt: "2026-01-02",
        enabled: true,
      },
    ]);
    const unbindOAuth = vi.fn().mockResolvedValue(undefined);
    const { user } = renderPage(payload("settings.index", settingsProps()), {
      users: {
        oauthBindings,
        oidcGrants,
        unbindOAuth,
      } as unknown as GooseSiteApi["users"],
    });

    expect(oauthBindings).not.toHaveBeenCalled();
    const profileTab = screen.getByRole("tab", { name: "资料" });
    expect(profileTab.getAttribute("aria-selected")).toBe("true");
    expect(profileTab.classList.contains("h-9")).toBe(true);
    expect(profileTab.classList.contains("border-0")).toBe(true);
    expect(
      profileTab.classList.contains("group-data-horizontal/tabs:after:bottom-0"),
    ).toBe(true);
    await user.click(await screen.findByRole("tab", { name: "绑定" }));
    expect(await screen.findByText("GitHub")).toBeTruthy();
    expect(oidcGrants).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "解除绑定" }));
    expect(unbindOAuth).not.toHaveBeenCalled();
    await user.click(await screen.findByRole("button", { name: "取消" }));
    expect(unbindOAuth).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "解除绑定" }));
    await user.click(await screen.findByRole("button", { name: "解除绑定" }));
    expect(unbindOAuth).toHaveBeenCalledWith("github");
    await user.click(screen.getByRole("tab", { name: "授权应用" }));
    expect(await screen.findByText("Docs")).toBeTruthy();
    expect(oidcGrants).toHaveBeenCalledOnce();
    expect(oauthBindings).toHaveBeenCalledOnce();
    expect(screen.getByText("openid")).toBeTruthy();
  });

  it("marks an individual notification read optimistically", async () => {
    const markRead = vi.fn().mockResolvedValue(true);
    const { user } = renderPage(
      payload("notifications.index", notificationsProps()),
      {
        notifications: { markRead } as unknown as GooseSiteApi["notifications"],
      },
    );

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "通知",
    });
    expect(heading.closest("header")?.classList.contains("lg:pb-2")).toBe(
      true,
    );
    expect(heading.closest("header")?.classList.contains("lg:mb-2")).toBe(
      true,
    );
    expect(heading.closest("header")?.classList.contains("lg:border-b-0")).toBe(
      true,
    );
    const allTab = screen.getByRole("tab", { name: "全部" });
    expect(allTab.getAttribute("data-filter")).toBe("item");
    const tabsList = allTab.closest('[data-slot="tabs-list"]');
    expect(tabsList?.getAttribute("data-filter")).toBe("group");
    expect(allTab.getAttribute("data-state")).toBe("active");
    expect(
      allTab.closest("section")?.classList.contains("lg:rounded-xl"),
    ).toBe(true);
    expect(screen.getByRole("link", { name: "React migration" })).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "标为已读" }));
    expect(markRead).toHaveBeenCalledWith(91);
    expect(screen.queryByText("1 未读")).toBeNull();
  });

  it("rolls back only the failed notification when reads finish out of order", async () => {
    let rejectFirst!: (reason?: unknown) => void;
    const markRead = vi.fn().mockImplementation((id: number) =>
      id === 91
        ? new Promise((_resolve, reject) => { rejectFirst = reject; })
        : Promise.resolve(true),
    );
    const props = notificationsProps();
    props.unreadCount = 2;
    props.notifications = [
      props.notifications[0],
      { ...props.notifications[0], id: 92, title: "Another notification" },
    ];
    const { user } = renderPage(
      payload("notifications.index", props),
      { notifications: { markRead } as unknown as GooseSiteApi["notifications"] },
    );

    const readButtons = await screen.findAllByRole("button", { name: "标为已读" });
    await user.click(readButtons[0]);
    await user.click(screen.getAllByRole("button", { name: "标为已读" })[0]);
    rejectFirst(new Error("first notification read failed"));
    await waitFor(() => expect(screen.getAllByRole("button", { name: "标为已读" })).toHaveLength(1));
    expect(markRead).toHaveBeenNthCalledWith(1, 91);
    expect(markRead).toHaveBeenNthCalledWith(2, 92);
  });

  it("does not restore an older notification snapshot after mark all read", async () => {
    let rejectRead!: (reason?: unknown) => void;
    const markRead = vi.fn().mockReturnValue(new Promise((_resolve, reject) => { rejectRead = reject; }));
    const markAllRead = vi.fn().mockResolvedValue(true);
    const props = notificationsProps();
    props.total = 2;
    props.unreadCount = 2;
    props.notifications = [props.notifications[0], { ...props.notifications[0], id: 92, title: "Another notification" }];
    const { user } = renderPage(
      payload("notifications.index", props),
      { notifications: { markRead, markAllRead } as unknown as GooseSiteApi["notifications"] },
    );

    await user.click(screen.getAllByRole("button", { name: "标为已读" })[0]);
    await user.click(screen.getByRole("button", { name: "全部已读" }));
    await waitFor(() => expect(markAllRead).toHaveBeenCalledOnce());
    rejectRead(new Error("stale read failed"));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByText("2 未读")).toBeNull();
    expect(screen.queryByText("1 未读")).toBeNull();
  });

  it("loads the unread notification filter on demand", async () => {
    const list = vi.fn().mockResolvedValue({
      items: [{ ...notificationsProps().notifications[0], id: 92 }],
      nextCursor: 0,
      hasNext: false,
      unreadCount: 1,
    });
    const { user } = renderPage(
      payload("notifications.index", notificationsProps()),
      {
        notifications: { list } as unknown as GooseSiteApi["notifications"],
      },
    );

    await user.click(await screen.findByRole("tab", { name: /未读/ }));
    await waitFor(() => expect(list).toHaveBeenCalledWith("unread", 0, 20));
    expect(
      await screen.findByRole("link", { name: "React migration" }),
    ).toBeTruthy();
  });

  it("appends the next notification page and stops after the last cursor", async () => {
    vi.stubGlobal("IntersectionObserver", class {
      constructor(private readonly callback: IntersectionObserverCallback) {}
      observe() { this.callback([{ isIntersecting: true } as IntersectionObserverEntry], this as unknown as IntersectionObserver); }
      disconnect() {}
    });
    const props = notificationsProps();
    props.pagination = { page: 1, nextPage: 2, hasNext: true, nextUrl: "/notifications?cursor=91" };
    const list = vi.fn().mockResolvedValue({
      items: [{
        ...props.notifications[0],
        id: 92,
        title: "Next notification",
        topic: { id: 21, title: "Next migration", url: "/p/next/21" },
        payload: { ...props.notifications[0].payload, topicId: 21, topicTitle: "Next migration" },
      }],
      nextCursor: 0,
      hasNext: false,
      unreadCount: 2,
    });
    renderPage(
      payload("notifications.index", props),
      { notifications: { list } as unknown as GooseSiteApi["notifications"] },
    );

    await waitFor(() => expect(list).toHaveBeenCalledWith("all", 91, 20));
    expect(await screen.findByRole("link", { name: "React migration" })).toBeTruthy();
    expect(await screen.findByRole("link", { name: "Next migration" })).toBeTruthy();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(list).toHaveBeenCalledTimes(1);
  });

  it("does not retry a failed unread notification load automatically", async () => {
    const list = vi.fn().mockRejectedValue(new Error("temporary notification failure"));
    const { user } = renderPage(
      payload("notifications.index", notificationsProps()),
      {
        notifications: { list } as unknown as GooseSiteApi["notifications"],
      },
    );

    await user.click(await screen.findByRole("tab", { name: /未读/ }));
    await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(list).toHaveBeenCalledTimes(1);
  });

  it("keeps an optimistic read state when a stale list response arrives", async () => {
    let resolveList!: (value: { items: NotificationPayload[]; nextCursor: number; hasNext: boolean; unreadCount: number }) => void;
    const list = vi.fn().mockReturnValue(new Promise((resolve) => { resolveList = resolve; }));
    const markAllRead = vi.fn().mockResolvedValue(true);
    const { user } = renderPage(
      payload("notifications.index", notificationsProps()),
      { notifications: { list, markAllRead } as unknown as GooseSiteApi["notifications"] },
    );

    await user.click(await screen.findByRole("tab", { name: /未读/ }));
    await waitFor(() => expect(list).toHaveBeenCalledWith("unread", 0, 20));
    await user.click(screen.getByRole("button", { name: "全部已读" }));
    expect(markAllRead).toHaveBeenCalledOnce();

    resolveList({ items: notificationsProps().notifications, nextCursor: 0, hasNext: false, unreadCount: 1 });
    await waitFor(() => expect(screen.queryByText("1 未读")).toBeNull());
    expect(screen.queryByRole("link", { name: "React migration" })).toBeNull();
  });

  it("ignores a stale notification load failure after mark all read", async () => {
    let rejectList!: (reason?: unknown) => void;
    const list = vi.fn().mockReturnValue(new Promise((_resolve, reject) => { rejectList = reject; }));
    const markAllRead = vi.fn().mockResolvedValue(true);
    const { user } = renderPage(
      payload("notifications.index", notificationsProps()),
      { notifications: { list, markAllRead } as unknown as GooseSiteApi["notifications"] },
    );

    await user.click(await screen.findByRole("tab", { name: /未读/ }));
    await waitFor(() => expect(list).toHaveBeenCalledWith("unread", 0, 20));
    await user.click(screen.getByRole("button", { name: "全部已读" }));
    rejectList(new Error("stale notification load failed"));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(document.querySelector("p.text-destructive")).toBeNull();
  });

  it("clears a stale notification load state after mark all read", async () => {
    const existingIntersectionObserver = globalThis.IntersectionObserver;
    vi.stubGlobal("IntersectionObserver", class {
      observe() {}
      disconnect() {}
    });
    let resolveList!: (value: { items: NotificationPayload[]; nextCursor: number; hasNext: boolean; unreadCount: number }) => void;
    const list = vi.fn().mockReturnValue(new Promise((resolve) => { resolveList = resolve; }));
    const markAllRead = vi.fn().mockResolvedValue(true);
    const props = notificationsProps();
    props.unreadCount = 1;
    props.pagination = { page: 1, nextPage: 2, hasNext: true, nextUrl: "/notifications?cursor=91" };
    try {
      const { user } = renderPage(
        payload("notifications.index", props),
        { notifications: { list, markAllRead } as unknown as GooseSiteApi["notifications"] },
      );

      await user.click(screen.getByRole("button", { name: "加载更多" }));
      await waitFor(() => expect(list).toHaveBeenCalledWith("all", 91, 20));
      await user.click(screen.getByRole("button", { name: "全部已读" }));
      resolveList({ items: [], nextCursor: 0, hasNext: false, unreadCount: 0 });
      await waitFor(() => expect(screen.getByRole<HTMLButtonElement>("button", { name: "加载更多" }).disabled).toBe(false));
    } finally {
      vi.stubGlobal("IntersectionObserver", existingIntersectionObserver);
    }
  });

  it("loads a user card only after a topic participant avatar is clicked", async () => {
    const card = vi.fn().mockResolvedValue({
      ...userProfileProps().user,
      userId: 27,
      username: "hover-user",
      nickname: "Hover User",
      avatarUrl: "/hover.webp",
      badges: [],
    });
    const home = payload("home.index", {
      sort: "latest",
      tabs: [{ key: "latest", url: "/", active: true }],
      topics: [
        {
          ...userProfileProps().topics[0],
          participants: [
            {
              id: 27,
              username: "hover-user",
              nickname: "Hover User",
              avatarUrl: "/hover.webp",
              wornBadge: {
                code: "list-badge",
                type: "system",
                grantMode: "manual",
                name: "List badge",
                description: "Not rendered by the default topic list",
                iconType: "image",
                iconKey: "list-badge",
                iconUrl: "/list-badge.svg",
                color: "blue",
                level: "special",
                isEnabled: true,
                isWearable: true,
                sortOrder: 1,
                source: "manual",
                reason: "",
                grantedAt: "2026-09-01T08:00:00Z",
              },
            },
            { id: 28, username: "second-user", avatarUrl: "/second.webp" },
          ],
        },
      ],
      pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
      announcement: { enabled: false, html: "" },
    });
    const { navigate, user } = renderPage(home, {
      users: { card } as unknown as GooseSiteApi["users"],
    });

    const avatar = document.querySelector('a[title="Hover User"]');
    expect(avatar).toBeTruthy();
    expect(document.querySelector('img[src="/list-badge.svg"]')).toBeNull();
    expect(document.querySelector('[data-slot="topic-list-toolbar"]')).toBeTruthy();
    const categoryLinks = document.querySelectorAll(
      '[data-slot="topic-category-link"]',
    );
    expect(categoryLinks.length).toBe(2);
    expect(categoryLinks[0]?.hasAttribute("data-compact")).toBe(false);
    expect(categoryLinks[1]?.getAttribute("data-compact")).toBe("true");
    const avatarStack = avatar?.closest('[data-slot="avatar-stack"]');
    expect(avatarStack?.classList.contains("pl-3")).toBe(false);
    expect(avatarStack?.getAttribute("style")).toContain("var(--avatar-size) + 1 * var(--avatar-step)");
    expect(avatar?.getAttribute("style")).toContain("left: calc(0 * var(--avatar-step))");
    expect(
      avatarStack
        ?.querySelector('a[title="second-user"]')
        ?.getAttribute("style"),
    ).toContain("left: calc(1 * var(--avatar-step))");
    expect(avatar?.classList.contains("hover:z-10")).toBe(true);
    expect(avatar?.classList.contains("hover:scale-110")).toBe(true);
    expect(
      avatar?.querySelector('[data-slot="avatar"]')?.classList.contains("after:hidden"),
    ).toBe(true);
    await user.hover(avatar as Element);
    expect(card).not.toHaveBeenCalled();
    await user.click(avatar as Element);
    expect(await screen.findByLabelText("Hover User")).toBeTruthy();
    expect(screen.getByText("@hover-user")).toBeTruthy();
    await vi.waitFor(() => expect(screen.getByLabelText("Hover User").getAttribute("style")).toContain("/cover.webp"));
    expect(screen.getByLabelText("Hover User").getAttribute("style")).toContain("var(--popover)");
    expect(document.querySelector('[data-slot="user-card-cover"]')).toBeNull();
    expect(card).toHaveBeenCalledOnce();
    expect(navigate).not.toHaveBeenCalled();
    expect(screen.getByText("查看主页")).toBeTruthy();
  });

  it.each([0, 1, 2])("opens a user card from private message avatar %s without navigating", async (index) => {
    const peerId = 190 + index;
    const props = messagesProps();
    props.conversations[0].peerId = peerId;
    props.conversations[0].peerUrl = `/u/${peerId}`;
    const page = payload("messages.index", props);
    page.url = `/messages?userId=${peerId}`;
    const messages = vi.fn().mockResolvedValue({
      list: [{ id: 31, senderId: peerId, content: "Avatar card test", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:00:00Z", isSelf: false }],
      hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 0, latestId: 31,
    });
    const card = vi.fn().mockResolvedValue({ ...userProfileProps().user, userId: peerId, username: "bob", nickname: "Bob card", badges: [] });
    const { user, navigate } = renderPage(page, {
      chat: { messages, markRead: vi.fn().mockResolvedValue(true) } as unknown as GooseSiteApi["chat"],
      users: { card } as unknown as GooseSiteApi["users"],
    });
    await screen.findByText("Avatar card test");
    expect(card).not.toHaveBeenCalled();
    const avatars = screen.getAllByRole("link", { name: "bob" }).filter(link => link.querySelector('[data-slot="avatar"]'));
    expect(avatars).toHaveLength(3);
    expect(document.querySelector("button a")).toBeNull();
    await user.click(avatars[index]);
    expect(await screen.findByText("@bob")).toBeTruthy();
    expect(card).toHaveBeenCalledWith(peerId);
    expect(navigate).not.toHaveBeenCalled();
    expect(messages).toHaveBeenCalledTimes(1);
  });

  it.each([["👩🏽‍💻 Alice", "👩🏽‍💻"], ["   ", "A"]])("renders a text avatar for nickname %j", (nickname, expected) => {
    const props = userProfileProps();
    Object.assign(props.user, { avatarUrl: "", username: "alice", nickname });
    renderPage(payload("user.profile", props));
    expect(screen.getAllByText(expected, { selector: '[data-slot="avatar-fallback"]' }).length).toBeGreaterThan(0);
  });

  it("opens a new conversation using the resolved recipient", async () => {
    const page = payload("messages.index", messagesProps());
    page.url = "/messages?userId=404&username=unverified";
    const card = vi.fn().mockResolvedValue({ ...userProfileProps().user, userId: 404, nickname: "Resolved recipient" });
    renderPage(page, { users: { card } as unknown as GooseSiteApi["users"] });
    await screen.findAllByText("Resolved recipient");
    expect(document.querySelector("textarea")).toBeTruthy();
    expect(screen.queryByText("unverified")).toBeNull();
  });

  it("rejects a direct chat link when the recipient lookup fails", async () => {
    const page = payload("messages.index", messagesProps());
    page.url = "/messages?userId=404&username=unverified";
    const card = vi.fn().mockRejectedValue(new Error("User not found"));
    renderPage(page, { users: { card } as unknown as GooseSiteApi["users"] });
    expect((await screen.findByRole("alert")).textContent).toContain("User not found");
    expect(card).toHaveBeenCalledWith(404);
    expect(document.querySelector("textarea")).toBeNull();
  });

  it("loads a selected conversation, marks it read, and sends on Enter", async () => {
    const messages = vi
      .fn()
      .mockResolvedValueOnce({
        list: [
          {
            id: 31,
            senderId: 9,
            content: "Hello back",
            msgType: 1,
            isRead: 1,
            createdAt: "2026-09-14T08:00:00Z",
            isSelf: false,
          },
        ],
        hasMoreBefore: true,
        hasMoreAfter: false,
        nextBeforeId: 31,
        latestId: 31,
      })
      .mockResolvedValueOnce({
        list: [
          {
            id: 30,
            senderId: 7,
            content: "Older message",
            msgType: 1,
            isRead: 1,
            createdAt: "2026-09-13T08:00:00Z",
            isSelf: true,
          },
        ],
        hasMoreBefore: false,
        hasMoreAfter: true,
        nextBeforeId: 0,
        latestId: 31,
      });
    const markRead = vi.fn().mockResolvedValue(true);
    const send = vi.fn().mockResolvedValue({ convId: 4, messageId: 33 });
    const page = payload("messages.index", messagesProps());
    page.url = "/messages?userId=9";
    page.layout = {
      ...page.layout,
      viewer: {
        ...page.layout.viewer,
        id: 7,
        username: "alice",
        isAuthenticated: true,
      },
    };
    const { user } = renderPage(page, {
      chat: { messages, markRead, send } as unknown as GooseSiteApi["chat"],
    });

    expect(await screen.findByText("Hello back")).toBeTruthy();
    const conversationGroup = screen
      .getByRole("button", { name: /bob/i })
      .closest('[data-slot="item-group"]');
    expect(
      conversationGroup?.classList.contains("has-data-[size=sm]:gap-0"),
    ).toBe(true);
    expect(
      conversationGroup?.querySelectorAll('[data-slot="item-separator"]'),
    ).toHaveLength(1);
    expect(messages).toHaveBeenCalledWith({ convId: 4, limit: 30 });
    expect(markRead).toHaveBeenCalledWith(4);
    await user.click(screen.getByRole("button", { name: "加载更早消息" }));
    expect(await screen.findByText("Older message")).toBeTruthy();
    expect(messages).toHaveBeenLastCalledWith({
      convId: 4,
      beforeId: 31,
      limit: 30,
    });
    const composer = screen.getByPlaceholderText("输入消息…");
    await user.type(composer, "Hello Bob{enter}");
    expect(send).toHaveBeenCalledWith(9, "Hello Bob");
    expect(
      (await screen.findAllByText("Hello Bob")).length,
    ).toBeGreaterThanOrEqual(2);
  });

  it("surfaces a failed conversation read acknowledgement", async () => {
    const markRead = vi.fn().mockRejectedValue(new Error("read sync failed"));
    const page = payload("messages.index", messagesProps());
    page.url = "/messages?userId=9";
    renderPage(page, {
      chat: {
        messages: vi.fn().mockResolvedValue({ list: [], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 0, latestId: 0 }),
        markRead,
      } as unknown as GooseSiteApi["chat"],
    });

    await waitFor(() => expect(markRead).toHaveBeenCalledWith(4));
    expect(await screen.findByText("read sync failed")).toBeTruthy();
  });

  it("does not retry a failed conversation read until the peer is revisited", async () => {
    const markRead = vi.fn().mockRejectedValue(new Error("read sync failed"));
    const page = payload("messages.index", messagesProps());
    page.url = "/messages?userId=9";
    const { user } = renderPage(page, {
      chat: {
        messages: vi.fn().mockResolvedValue({ list: [], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 0, latestId: 0 }),
        markRead,
      } as unknown as GooseSiteApi["chat"],
    });

    await waitFor(() => expect(markRead).toHaveBeenCalledTimes(1));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(markRead).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole("button", { name: /dave/i }));
    await user.click(screen.getByRole("button", { name: /bob/i }));
    await waitFor(() => expect(markRead).toHaveBeenCalledTimes(2));
  });

  it("ignores a stale conversation load failure after switching peers", async () => {
    let rejectMessages!: (reason?: unknown) => void;
    const messages = vi.fn()
      .mockImplementationOnce(() => new Promise((_resolve, reject) => { rejectMessages = reject; }))
      .mockResolvedValueOnce({ list: [], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 0, latestId: 0 });
    const page = payload("messages.index", messagesProps());
    page.url = "/messages?userId=9";
    const { user } = renderPage(page, {
      chat: { messages, markRead: vi.fn().mockResolvedValue(true) } as unknown as GooseSiteApi["chat"],
    });

    await waitFor(() => expect(messages).toHaveBeenCalledWith({ convId: 4, limit: 30 }));
    await user.click(screen.getByRole("button", { name: /dave/i }));
    await waitFor(() => expect(messages).toHaveBeenCalledWith({ convId: 5, limit: 30 }));
    rejectMessages(new Error("stale conversation load failed"));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByText("stale conversation load failed")).toBeNull();
  });

  it("ignores a stale older-message failure after switching peers", async () => {
    let rejectOlder!: (reason?: unknown) => void;
    const messages = vi.fn()
      .mockResolvedValueOnce({ list: [{ id: 31, senderId: 9, content: "Hello back", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:00:00Z", isSelf: false }], hasMoreBefore: true, hasMoreAfter: false, nextBeforeId: 31, latestId: 31 })
      .mockImplementationOnce(() => new Promise((_resolve, reject) => { rejectOlder = reject; }))
      .mockResolvedValueOnce({ list: [], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 0, latestId: 0 });
    const page = payload("messages.index", messagesProps());
    page.url = "/messages?userId=9";
    const { user } = renderPage(page, { chat: { messages, markRead: vi.fn().mockResolvedValue(true) } as unknown as GooseSiteApi["chat"] });
    await screen.findByText("Hello back");
    await user.click(screen.getByRole("button", { name: "加载更早消息" }));
    await user.click(screen.getByRole("button", { name: /dave/i }));
    rejectOlder(new Error("stale older message failed"));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByText("stale older message failed")).toBeNull();
  });

  it("refreshes the active conversation with an after cursor", async () => {
    vi.useFakeTimers();
    try {
      const messages = vi.fn()
        .mockResolvedValueOnce({ list: [{ id: 31, senderId: 9, content: "Hello back", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:00:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 31 })
        .mockResolvedValueOnce({ list: [{ id: 32, senderId: 9, content: "New message", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:01:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 32 });
      const page = payload("messages.index", messagesProps());
      const messageProps = page.props as MessagesPageProps;
      messageProps.conversations = [...messageProps.conversations].reverse();
      page.url = "/messages?userId=9";
      renderPage(page, { chat: { messages, markRead: vi.fn().mockResolvedValue(true) } as unknown as GooseSiteApi["chat"] });
      await act(() => vi.advanceTimersByTimeAsync(0));
      expect(screen.getByText("Hello back")).toBeTruthy();
      await act(() => vi.advanceTimersByTimeAsync(15_000));
      expect(messages).toHaveBeenLastCalledWith({ convId: 4, afterId: 31, limit: 30 });
      expect(screen.getAllByText("New message").length).toBeGreaterThanOrEqual(2);
      expect(screen.getByText("New message", { selector: '[data-slot="item-description"]' })).toBeTruthy();
      const conversationDescriptions = screen.getAllByText(/message|conversation/, {
        selector: '[data-slot="item-description"]',
      });
      expect(conversationDescriptions[0].textContent).toContain("New message");
    } finally {
      vi.useRealTimers();
    }
  });

  it("refreshes the active conversation when connectivity returns", async () => {
    vi.useFakeTimers();
    try {
      const messages = vi.fn()
        .mockResolvedValueOnce({ list: [{ id: 31, senderId: 9, content: "Hello back", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:00:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 31 })
        .mockResolvedValueOnce({ list: [{ id: 32, senderId: 9, content: "Back online", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:01:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 32 });
      const page = payload("messages.index", messagesProps());
      page.url = "/messages?userId=9";
      renderPage(page, { chat: { messages, markRead: vi.fn().mockResolvedValue(true) } as unknown as GooseSiteApi["chat"] });
      await act(() => vi.advanceTimersByTimeAsync(0));
      window.dispatchEvent(new Event("online"));
      await act(() => vi.advanceTimersByTimeAsync(0));
      await Promise.resolve();
      expect(messages).toHaveBeenLastCalledWith({ convId: 4, afterId: 31, limit: 30 });
    } finally {
      vi.useRealTimers();
    }
  });

  it("skips chat refresh while the page is hidden", async () => {
    vi.useFakeTimers();
    const visibility = Object.getOwnPropertyDescriptor(document, "visibilityState");
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    try {
      const messages = vi.fn().mockResolvedValue({ list: [{ id: 31, senderId: 9, content: "Hello back", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:00:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 31 });
      const page = payload("messages.index", messagesProps());
      page.url = "/messages?userId=9";
      renderPage(page, { chat: { messages, markRead: vi.fn().mockResolvedValue(true) } as unknown as GooseSiteApi["chat"] });
      await act(() => vi.advanceTimersByTimeAsync(0));
      await act(() => vi.advanceTimersByTimeAsync(15_000));
      expect(messages).toHaveBeenCalledTimes(1);
    } finally {
      if (visibility) Object.defineProperty(document, "visibilityState", visibility);
      else Reflect.deleteProperty(document, "visibilityState");
      vi.useRealTimers();
    }
  });

  it("does not retry a failed chat refresh immediately", async () => {
    vi.useFakeTimers();
    let resolveRetry!: (value: { list: never[]; hasMoreBefore: boolean; hasMoreAfter: boolean; nextBeforeId: number; latestId: number }) => void;
    try {
      const messages = vi.fn()
        .mockResolvedValueOnce({ list: [{ id: 31, senderId: 9, content: "Hello back", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:00:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 31 })
        .mockRejectedValueOnce(new Error("refresh failed"))
        .mockImplementationOnce(() => new Promise(resolve => { resolveRetry = resolve; }));
      const page = payload("messages.index", messagesProps());
      page.url = "/messages?userId=9";
      renderPage(page, { chat: { messages, markRead: vi.fn().mockResolvedValue(true) } as unknown as GooseSiteApi["chat"] });
      await act(() => vi.advanceTimersByTimeAsync(0));
      await act(() => vi.advanceTimersByTimeAsync(15_000));
      await act(() => vi.advanceTimersByTimeAsync(0));
      expect(messages).toHaveBeenCalledTimes(2);
      expect(screen.getByText("refresh failed")).toBeTruthy();
      expect(screen.getByRole("button", { name: "重试加载" })).toBeTruthy();
      await act(() => vi.advanceTimersByTimeAsync(1_000));
      expect(messages).toHaveBeenCalledTimes(2);
      const retry = screen.getByRole("button", { name: "重试加载" });
      fireEvent.click(retry);
      expect((retry as HTMLButtonElement).disabled).toBe(true);
      fireEvent.click(retry);
      expect(messages).toHaveBeenCalledTimes(3);
      resolveRetry({ list: [], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 31 });
      await act(() => vi.advanceTimersByTimeAsync(0));
    } finally {
      vi.useRealTimers();
    }
  });

  it("ignores a stale refresh read failure after switching peers", async () => {
    vi.useFakeTimers();
    let rejectRefreshRead!: (reason?: unknown) => void;
    const markRead = vi.fn()
      .mockResolvedValueOnce(true)
      .mockImplementationOnce(() => new Promise((_resolve, reject) => { rejectRefreshRead = reject; }));
    try {
      const messages = vi.fn()
        .mockResolvedValueOnce({ list: [{ id: 31, senderId: 9, content: "Hello back", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:00:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 31 })
        .mockResolvedValueOnce({ list: [{ id: 32, senderId: 9, content: "New message", msgType: 1, isRead: 1, createdAt: "2026-09-14T08:01:00Z", isSelf: false }], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 31, latestId: 32 })
        .mockResolvedValueOnce({ list: [], hasMoreBefore: false, hasMoreAfter: false, nextBeforeId: 0, latestId: 0 });
      const page = payload("messages.index", messagesProps());
      page.url = "/messages?userId=9";
      renderPage(page, { chat: { messages, markRead } as unknown as GooseSiteApi["chat"] });
      await act(() => vi.advanceTimersByTimeAsync(0));
      await act(() => vi.advanceTimersByTimeAsync(15_000));
      await act(() => vi.advanceTimersByTimeAsync(0));
      fireEvent.click(screen.getByRole("button", { name: /dave/i }));
      rejectRefreshRead(new Error("stale refresh read failed"));
      await act(() => vi.advanceTimersByTimeAsync(0));
      expect(screen.queryByText("stale refresh read failed")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("starts a new conversation from the shadcn user picker", async () => {
    const card = vi.fn().mockResolvedValue({ ...userProfileProps().user, userId: 10, username: "carol", nickname: "Carol", badges: [] });
    const page = payload("messages.index", messagesProps());
    page.layout = {
      ...page.layout,
      viewer: {
        ...page.layout.viewer,
        id: 7,
        username: "alice",
        isAuthenticated: true,
      },
    };
    const { user } = renderPage(page, {
      chat: {} as GooseSiteApi["chat"],
      users: { card } as unknown as GooseSiteApi["users"],
    });

    await user.click(
      (await screen.findAllByRole("button", { name: "新私信" }))[0],
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      dialog.querySelectorAll('[data-slot="item-separator"]'),
    ).toHaveLength(1);
    await user.type(within(dialog).getByPlaceholderText("搜索用户…"), "carol");
    await user.click(within(dialog).getByRole("link", { name: "Carol" }));
    expect(await screen.findByText("@carol", { selector: "span" })).toBeTruthy();
    expect(card).toHaveBeenCalledWith(10);
    await user.keyboard("{Escape}");
    expect(dialog.isConnected).toBe(true);
    await user.click(within(dialog).getByRole("button", { name: /Carol/ }));
    expect(await screen.findByText("给 Carol 发第一条消息。")).toBeTruthy();
  });

  it("renders drafts and preserves edit navigation", async () => {
    const props: DraftsPageProps = {
      total: 1,
      drafts: [
        {
          id: 41,
          title: "Unfinished migration",
          description: "Continue later",
          editUrl: "/publish?id=41",
          replyCount: 2,
          viewCount: 9,
          processStatus: 1,
          updatedAt: "2026-09-14T08:00:00Z",
          createdAt: "2026-09-13T08:00:00Z",
          categories: [
            { id: 4, name: "Coding", url: "/c/Coding/4", color: "#8241d6" },
          ],
        },
      ],
      pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
    };
    renderPage(payload("drafts.index", props));
    expect(
      await screen.findByRole("heading", { level: 1, name: "草稿箱" }),
    ).toBeTruthy();
    expect(screen.getByText("已封禁")).toBeTruthy();
    expect(
      screen
        .getAllByRole("link", { name: /Unfinished migration|继续编辑/ })
        .some((link) => link.getAttribute("href") === "/publish?id=41"),
    ).toBe(true);
  });

  it("loads access groups in parallel and submits an application", async () => {
    const list = vi
      .fn()
      .mockResolvedValue([
        { id: 5, name: "Core", categories: ["Private"], status: 0 },
      ]);
    const managed = vi.fn().mockResolvedValue([]);
    const apply = vi.fn().mockResolvedValue(true);
    const { user } = renderPage(payload("access-groups.index", {}), {
      accessGroups: {
        list,
        managed,
        apply,
      } as unknown as GooseSiteApi["accessGroups"],
    });
    expect(await screen.findByText("Core")).toBeTruthy();
    expect(screen.getByRole('heading', { level: 1 }).closest('header')?.classList.contains('border-b')).toBe(false);
    expect(screen.getByText('Core').closest('section')?.classList.contains('border')).toBe(true);
    expect(list).toHaveBeenCalledOnce();
    expect(managed).toHaveBeenCalledOnce();
    await user.click(screen.getByRole("button", { name: "申请加入" }));
    expect(apply).toHaveBeenCalledWith(5);
    expect(await screen.findByText("等待审核")).toBeTruthy();
  });

  it("loads and handles moderation reports", async () => {
    const props: ModerationPageProps = {
      categoryTabs: [
        {
          key: "all",
          label: "全部",
          url: "/moderation?category=all",
          active: false,
        },
        {
          key: "chat",
          label: "吐槽/脑洞",
          color: "#8241d6",
          url: "/moderation?category=chat",
          active: true,
        },
      ],
      topics: [],
      pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
    };
    const reports = vi.fn().mockResolvedValue({
      items: [
        {
          id: 8,
          targetType: "topic",
          targetId: 21,
          targetUrl: "/p/spam/21",
          title: "Spam topic",
          excerpt: "Bad content",
          reason: "spam",
          note: "Please check the full conversation.",
          status: "open",
          resolution: "",
          reporter: { id: 2, username: "reporter", avatarUrl: "" },
          handler: { id: 0, username: "", avatarUrl: "" },
          categories: [],
          createdAt: "2026-09-14T08:00:00Z",
        },
      ],
      nextCursor: 0,
      hasNext: false,
    });
    const setTopicStatus = vi.fn().mockResolvedValue(true);
    const setReportStatus = vi.fn().mockResolvedValue(true);
    const { user } = renderPage(payload("moderation.index", props), {
      moderation: {
        reports,
        setTopicStatus,
        setReportStatus,
      } as unknown as GooseSiteApi["moderation"],
    });
    expect(
      await screen.findByRole("link", { name: "Spam topic" }),
    ).toBeTruthy();
    const tabsLists = document.querySelectorAll('[data-slot="tabs-list"]');
    expect(tabsLists).toHaveLength(2);
    expect(tabsLists[0]?.getAttribute("data-variant")).toBe("line");
    expect(tabsLists[1]?.getAttribute("data-variant")).toBe("default");
    expect(screen.getByText("Bad content")).toBeTruthy();
    expect(screen.getByText(/Please check the full conversation/)).toBeTruthy();
    expect(screen.getByRole("link", { name: /reporter/ })).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "刷新举报" }));
    await waitFor(() => expect(reports).toHaveBeenCalledTimes(2));
    expect(reports).toHaveBeenLastCalledWith(0, 20, "open");
    await user.click(screen.getByRole("tab", { name: "管理提醒" }));
    const reminder = screen
      .getByText(/权力越大责任越大/)
      .closest('[data-slot="alert"]');
    expect(reminder).toBeTruthy();
    expect(screen.getByText("先对照规则").closest("article")).toBeTruthy();
    await user.click(screen.getByRole("tab", { name: "举报" }));
    await user.click(screen.getByRole("button", { name: "封禁" }));
    expect(setTopicStatus).toHaveBeenCalledWith(21, "ban");
    expect(setReportStatus).toHaveBeenCalledWith(8, "ban");
    await waitFor(() => expect(screen.queryByText("Spam topic")).toBeNull());
    await user.click(screen.getByRole("tab", { name: "封禁记录" }));
    const activeCategory = screen.getByRole("link", { name: "吐槽/脑洞" });
    expect(activeCategory.getAttribute("data-variant")).toBe("outline");
    expect(activeCategory.getAttribute("aria-current")).toBe("page");
    expect(activeCategory.style.borderColor).toBe("rgb(130, 65, 214)");
    expect(activeCategory.querySelector("span")?.style.backgroundColor).toBe("rgb(130, 65, 214)");
  });

  it("waits for user action after the first moderation log request fails", async () => {
    const logs = vi.fn().mockRejectedValueOnce(new Error("log request failed"))
      .mockResolvedValue({ items: [], nextCursor: 0, hasNext: false });
    const props: ModerationPageProps = {
      categoryTabs: [], topics: [],
      pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
    };
    const { user } = renderPage(payload("moderation.index", props), {
      moderation: { logs, reports: vi.fn().mockResolvedValue({ items: [], hasNext: false, nextCursor: 0 }) } as unknown as GooseSiteApi["moderation"],
    });
    await user.click(await screen.findByRole("tab", { name: "操作日志" }));
    expect(logs).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole("alert")).toBeTruthy();
    await user.click(screen.getByRole("tab", { name: "封禁记录" }));
    await user.click(screen.getByRole("tab", { name: "操作日志" }));
    expect(logs).toHaveBeenCalledTimes(2);
    expect(await screen.findByText("暂无操作日志")).toBeTruthy();
  });

  it("ignores an older open report response after switching to closed", async () => {
    let resolveOpen!: (value: { items: ModerationReportItem[]; nextCursor: number; hasNext: boolean }) => void;
    const reports = vi.fn()
      .mockImplementationOnce(() => new Promise((resolve) => { resolveOpen = resolve; }))
      .mockResolvedValueOnce({ items: [], nextCursor: 0, hasNext: false });
    const props: ModerationPageProps = {
      categoryTabs: [],
      topics: [],
      pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
    };
    const { user } = renderPage(payload("moderation.index", props), {
      moderation: { reports } as unknown as GooseSiteApi["moderation"],
    });

    await waitFor(() => expect(reports).toHaveBeenCalledWith(0, 20, "open"));
    await user.click(await screen.findByRole("tab", { name: "已处理" }));
    await waitFor(() => expect(reports).toHaveBeenCalledWith(0, 20, "closed"));
    resolveOpen({
      items: [{
        id: 81,
        targetType: "topic",
        targetId: 81,
        targetUrl: "/p/stale-open/81",
        title: "Stale open report",
        excerpt: "old",
        reason: "spam",
        note: "",
        status: "open",
        resolution: "",
        reporter: { id: 2, username: "reporter", avatarUrl: "" },
        handler: { id: 0, username: "", avatarUrl: "" },
        categories: [],
        createdAt: "2026-09-14T08:00:00Z",
      }],
      nextCursor: 0,
      hasNext: false,
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByText("Stale open report")).toBeNull();
    expect(reports.mock.calls).toEqual([[0, 20, "open"], [0, 20, "closed"]]);
  });

  it("localizes server-backed error pages", async () => {
    renderPage(
      payload("error.index", {
        code: "404",
        title: "Not found",
        messageCode: "page.notFound",
      }),
    );
    expect(await screen.findByText("404 · 页面不存在")).toBeTruthy();
    expect(screen.getByText("页面不存在，或已经被删除。")).toBeTruthy();
  });

  it("publishes a topic from the React visual/Markdown composer", async () => {
    const props: PublishPageProps = {
      topicId: 0,
      isEditing: false,
      categories: [
        {
          id: 4,
          name: "Coding",
          color: "#8241d6",
          isRestricted: false,
          canCreate: true,
        },
        {
          id: 5,
          name: "Design",
          color: "#0f9d7a",
          isRestricted: false,
          canCreate: true,
        },
      ],
      topic: { title: "", content: "", categoryIds: [], topicStatus: 0 },
    };
    const writeReviewed = vi
      .fn()
      .mockResolvedValue({
        id: 51,
        moderationStatus: "approved",
        topicStatus: 1,
      });
    const renderPreview = vi.fn<GooseSiteApi["posts"]["preview"]>().mockResolvedValue("<p>Topic body</p>");
    const { navigate, user } = renderPage(payload("publish.index", props), {
      posts: { preview: renderPreview } as unknown as GooseSiteApi["posts"],
      topics: { writeReviewed } as unknown as GooseSiteApi["topics"],
      uploads: {} as GooseSiteApi["uploads"],
    });
    expect(
      await screen.findByRole("heading", { level: 1, name: "发布主题" }),
    ).toBeTruthy();
    const visualEditor = document.querySelector(
      ".visual-markdown-editor .ProseMirror",
    );
    expect(
      visualEditor?.classList.contains("markdown-composer-content"),
    ).toBe(true);
    expect(visualEditor?.classList.contains("px-1")).toBe(true);
    expect(visualEditor?.classList.contains("py-4")).toBe(true);
    await user.type(
      screen.getByRole("textbox", { name: "标题" }),
      "New React topic",
    );
    await user.click(screen.getByRole("button", { name: /Coding/ }));
    const mainCategory = screen.getByRole("button", {
      name: /Coding.*主分类/,
    });
    expect(mainCategory.getAttribute("data-variant")).toBe("default");
    expect(mainCategory.querySelector(".lucide-crown")).toBeTruthy();
    expect(mainCategory.querySelector('[data-slot="badge"]')).toBeNull();
    await user.click(screen.getByRole("button", { name: "Design" }));
    const secondaryCategory = screen
      .getAllByRole("button", { name: "Design" })
      .find((button) => button.getAttribute("aria-pressed") === "true")!;
    expect(secondaryCategory.getAttribute("data-variant")).toBe("secondary");
    expect(secondaryCategory.classList.contains("border-primary/50")).toBe(
      true,
    );
    expect(secondaryCategory.classList.contains("bg-primary/10")).toBe(true);
    expect(secondaryCategory.classList.contains("text-primary")).toBe(true);
    expect(secondaryCategory.querySelector(".lucide-check")).toBeTruthy();
    await user.click(secondaryCategory);
    await user.click(screen.getByRole("radio", { name: "Markdown" }));
    const markdownEditor = screen.getByPlaceholderText(/输入正文/);
    expect(markdownEditor.classList.contains("typeset")).toBe(true);
    expect(markdownEditor.classList.contains("typeset-forum")).toBe(true);
    expect(
      markdownEditor.classList.contains("markdown-composer-content"),
    ).toBe(true);
    expect(markdownEditor.classList.contains("font-mono")).toBe(false);
    expect(markdownEditor.classList.contains("resize-none")).toBe(true);
    expect(markdownEditor.classList.contains("resize-y")).toBe(false);
    expect(markdownEditor.classList.contains("px-1")).toBe(true);
    expect(markdownEditor.classList.contains("py-4")).toBe(true);
    await user.type(markdownEditor, "Topic body");
    await user.click(screen.getByRole("radio", { name: "预览" }));
    const preview = document.querySelector(
      '[data-slot="markdown-composer-preview"]',
    );
    await waitFor(() => expect(preview?.querySelector("p")?.textContent).toBe("Topic body"));
    expect(renderPreview).toHaveBeenCalledWith(
      "Topic body",
      1,
      expect.any(AbortSignal),
      undefined, // cardsOnly
      undefined, // editPostId
    );
    const previewContent = preview?.querySelector('[data-content-variant="post"]');
    expect(previewContent?.classList.contains("typeset-forum")).toBe(true);
    expect(previewContent?.classList.contains("markdown-composer-content")).toBe(true);
    expect(preview?.classList.contains("px-1")).toBe(true);
    expect(preview?.classList.contains("py-4")).toBe(true);
    await user.click(screen.getByRole("button", { name: "发布主题" }));
    await waitFor(() =>
      expect(writeReviewed).toHaveBeenCalledWith(
        expect.objectContaining({
          title: "New React topic",
          content: "Topic body",
          categoryId: [4],
          topicStatus: 1,
        }),
      ),
    );
    expect(navigate).toHaveBeenCalledWith("/p/post/51");
  });

  it("supports topic actions, reply windows, and posting replies", async () => {
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        readonly root = null;
        readonly rootMargin = "";
        readonly thresholds = [0];
        constructor(private callback: IntersectionObserverCallback) {}
        observe(target: Element) {
          if (target.tagName === "H1") {
            this.callback(
              [{ isIntersecting: false, target } as IntersectionObserverEntry],
              this as unknown as IntersectionObserver,
            );
          }
        }
        unobserve() {}
        disconnect() {}
        takeRecords() {
          return [];
        }
      },
    );
    const post = {
      id: 61,
      topicId: 60,
      postNo: 1,
      content: "Original body",
      renderedContent: '<p>Original body</p><img src="/first.webp" alt="First attachment" /><img src="/second.webp" alt="Second attachment" />',
      processStatus: 0,
      isHidden: false,
      canModerate: false,
      author: {
        id: 7,
        username: "alice",
        nickname: "Alice display name",
        avatarUrl: "",
        wornBadge: {
          code: "contributor",
          type: "manual",
          grantMode: "manual",
          name: "Contributor badge",
          description: "Contributed to GooseForum",
          iconType: "image",
          iconKey: "contributor",
          iconUrl: "/badge.svg",
          color: "blue",
          level: "special",
          isEnabled: true,
          isWearable: true,
          sortOrder: 1,
          source: "manual",
          reason: "Thanks",
          grantedAt: "2026-09-01T08:00:00Z",
        },
      },
      createdAt: "2026-09-14T08:00:00Z",
      isOwnPost: true,
    };
    const props: TopicDetailProps = {
      topic: {
        id: 60,
        title: "Topic detail",
        description: "Description",
        url: "/p/post/60",
        topicStatus: 1,
        processStatus: 0,
        author: post.author,
        participants: [post.author],
        categories: [],
        replyCount: 0,
        maxPostNo: 2,
        viewCount: 10,
        likeCount: 0,
        isLiked: false,
        isBookmarked: true,
        isWatched: true,
        createdAt: post.createdAt,
        updatedAt: post.createdAt,
        lastPostedAt: "2026-09-21 08:00:00",
      },
      postStream: {
        posts: [post],
        replyTargets: [],
        beforePostNo: 1,
        afterPostNo: 1,
        hasBefore: false,
        hasAfter: true,
        total: 2,
        maxPostNo: 2,
      },
      hotTopics: [],
      permissions: { isOwnTopic: true, canPost: true, canModerateTopic: false },
    };
    const like = vi.fn().mockResolvedValue(true);
    const watch = vi.fn().mockResolvedValue(true);
    const windowRequest = vi
      .fn()
      .mockResolvedValue({
        posts: [
          {
            ...post,
            id: 62,
            postNo: 2,
            content: "Second",
            renderedContent: "<p>Second</p>",
            createdAt: "2026-09-21 08:00:00",
            isOwnPost: false,
          },
        ],
        replyTargets: [],
        beforePostNo: 2,
        afterPostNo: 2,
        hasBefore: true,
        hasAfter: false,
        total: 2,
        maxPostNo: 2,
      });
    const create = vi
      .fn()
      .mockResolvedValue({
        id: 63,
        postNo: 80,
        renderedContent: "<p>Reply body</p>",
        processStatus: 0,
      });
    const topicPage = payload("topic.detail", props);
    topicPage.layout = {
      ...topicPage.layout,
      viewer: {
        ...topicPage.layout.viewer,
        id: 7,
        username: "alice",
        isAuthenticated: true,
        nickname: "Alice display name",
      },
    };
    const { user } = renderPage(topicPage, {
      topics: { like, watch } as unknown as GooseSiteApi["topics"],
      posts: {
        window: windowRequest,
        create,
      } as unknown as GooseSiteApi["posts"],
      users: { card: vi.fn() } as unknown as GooseSiteApi["users"],
    });
    expect(
      await screen.findByRole("heading", { level: 1, name: "Topic detail" }),
    ).toBeTruthy();
    expect(screen.getAllByRole("link", { name: "Alice display name" }).length).toBeGreaterThan(0);
    expect(
      await screen.findByRole("button", { name: "Topic detail" }),
    ).toBeTruthy();
    const renderedPost = screen.getByText("Original body").closest(".gf-prose-post");
    const firstImage = screen.getByAltText("First attachment");
    Object.defineProperties(firstImage, { naturalWidth: { value: 540 }, naturalHeight: { value: 804 } });
    await user.click(within(firstImage.closest(".gf-content-image") as HTMLElement).getByRole("button", { name: "图片预览" }));
    const imageDialog = screen.getByRole("dialog", { name: "图片预览" });
    expect(imageDialog.classList.contains("sm:max-w-none")).toBe(true);
    expect(imageDialog.classList.contains("bg-transparent")).toBe(true);
    expect(document.querySelector('[data-slot="dialog-overlay"]')).toBeTruthy();
    expect(imageDialog.classList.contains("ring-0")).toBe(true);
    expect(within(imageDialog).getByText("1 / 2")).toBeTruthy();
    expect(within(imageDialog).getByText("first.webp")).toBeTruthy();
    expect(within(imageDialog).getByText("540 × 804")).toBeTruthy();
    await user.click(within(imageDialog).getByRole("button", { name: "原始尺寸" }));
    expect(within(imageDialog).getByAltText("First attachment").getAttribute("style")).toContain("max-width: none");
    await user.click(within(imageDialog).getByRole("button", { name: "上一张图片" }));
    expect(within(imageDialog).getByAltText("Second attachment")).toBeTruthy();
    expect(within(imageDialog).getByText("second.webp")).toBeTruthy();
    await user.keyboard("{ArrowRight}");
    expect(within(imageDialog).getByAltText("First attachment")).toBeTruthy();
    await user.click(within(imageDialog).getByRole("button", { name: "关闭" }));
    expect(renderedPost?.classList.contains("typeset")).toBe(true);
    expect(renderedPost?.classList.contains("typeset-forum")).toBe(true);
    expect(renderedPost?.getAttribute("data-content-variant")).toBe("post");
    const topicHeader = screen
      .getByRole("heading", { level: 1, name: "Topic detail" })
      .closest("header");
    expect(
      topicHeader
        ?.querySelector(".lucide-clock")
        ?.classList.contains("size-3.5"),
    ).toBe(true);
    expect(
      topicHeader
        ?.querySelector('[data-slot="avatar"]')
        ?.classList.contains("size-5"),
    ).toBe(true);
    const topicReply = screen.getByRole("button", { name: "回复主题" });
    const firstPost = topicReply.closest("article")!;
    expect(within(firstPost).queryByRole("button", { name: /^回复$/ })).toBeNull();
    const topicActions = topicReply.closest('[data-slot="topic-actions"]');
    expect(topicActions?.previousElementSibling).toBe(renderedPost?.closest('[data-slot="post-body"]'));
    const watchButton = screen.getByRole("button", { name: "已关注" });
    expect(topicActions?.contains(watchButton)).toBe(true);
    expect(watchButton.getAttribute("aria-pressed")).toBe("true");
    expect(watchButton.querySelector(".lucide-bell-ring")).toBeTruthy();
    const postAvatarLink = firstPost.querySelector(':scope > a');
    expect(postAvatarLink?.classList.contains('lg:sticky')).toBe(true);
    expect(postAvatarLink?.classList.contains('lg:top-19')).toBe(true);
    expect(postAvatarLink?.classList.contains('self-start')).toBe(true);
    const desktopPermalink = Array.from(
      document.querySelectorAll('a[href="/p/post/60#post-61"]'),
    ).find((link) => link.classList.contains("lg:inline"));
    expect(
      desktopPermalink?.parentElement?.querySelector('a[href="/u/7"]'),
    ).toBeTruthy();
    expect(
      document
        .querySelector('[data-tone="bookmark"]')
        ?.classList.contains("text-primary"),
    ).toBe(true);
    expect(
      document
        .querySelector('[data-tone="watch"]')
        ?.classList.contains("text-success"),
    ).toBe(true);
    await user.click(watchButton);
    expect(watch).toHaveBeenCalledWith(60, 2);
    expect(screen.getByRole("button", { name: /^关注$/ })).toBe(watchButton);
    expect(watchButton.getAttribute("aria-pressed")).toBe("false");
    expect(watchButton.querySelector(".lucide-bell")).toBeTruthy();
    expect(
      document
        .querySelector('[data-tone="watch"]')
        ?.classList.contains("text-success"),
    ).toBe(false);
    const topicAside = screen
      .getByRole("heading", { level: 2, name: "主题概览" })
      .parentElement;
    expect(topicAside?.classList.contains("sticky")).toBe(true);
    expect(topicAside?.classList.contains("top-19")).toBe(true);
    expect(topicAside?.parentElement?.classList.contains("border-l")).toBe(
      false,
    );
    const topicSurface = topicAside?.closest("section");
    expect(topicSurface?.classList.contains("border-b")).toBe(true);
    expect(topicSurface?.classList.contains("lg:border")).toBe(true);
    expect(topicSurface?.classList.contains("border")).toBe(false);
    expect(
      screen.getByRole("button", { name: /^最早内容:/ }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: /^最新回复: .*9月21日$/ }),
    ).toBeTruthy();
    expect(
      screen
        .getByRole("slider", { name: "回复位置" })
        .getAttribute("data-orientation"),
    ).toBe("vertical");
    expect(within(screen.getByTestId("post-position-rail")).getByText("1 / 2")).toBeTruthy();
    const wornBadge = screen.getByAltText("Contributor badge");
    expect(wornBadge).toBeTruthy();
    expect(wornBadge.parentElement?.classList.contains("z-30")).toBe(true);
    expect(
      topicAside
        ?.querySelector('a[title="Alice display name"] [data-slot="avatar"]')
        ?.classList.contains("size-8"),
    ).toBe(true);
    expect(topicAside?.closest("section")?.classList.contains("overflow-hidden")).toBe(
      false,
    );
    expect(
      topicAside
        ?.closest("section")
        ?.classList.contains("xl:w-[calc(100%+292px)]"),
    ).toBe(false);
    await user.click(screen.getByRole("button", { name: "点赞" }));
    expect(like).toHaveBeenCalledWith(60, 1);
    expect(
      document
        .querySelector('[data-tone="like"]')
        ?.classList.contains("text-destructive"),
    ).toBe(true);
    await user.click(screen.getByRole("button", { name: "加载更多回复" }));
    expect(await screen.findByText("Second")).toBeTruthy();
    const createdReply = { ...post, id: 63, postNo: 80, content: "Reply body", renderedContent: "<p>Reply body</p>", replyToPostId: 62 };
    windowRequest.mockResolvedValueOnce({
      posts: [{ ...post, id: 79, postNo: 79, renderedContent: "<p>Near tail</p>" }, createdReply],
      replyTargets: [], beforePostNo: 79, afterPostNo: 80,
      hasBefore: true, hasAfter: false, total: 80, maxPostNo: 80,
    });
    await user.click(within(screen.getByText("Second").closest("article")!).getByRole("button", { name: /^回复$/ }));
    const publishReply = screen.getByRole("button", { name: "发布回复" });
    const composerToolbar = publishReply.closest(
      '[data-slot="markdown-composer-toolbar"]',
    );
    expect(composerToolbar).toBeTruthy();
    expect(
      within(composerToolbar as HTMLElement).getByRole("radio", {
        name: "Markdown",
      }),
    ).toBeTruthy();
    await user.click(
      within(composerToolbar as HTMLElement).getByRole("radio", {
        name: "Markdown",
      }),
    );
    await user.type(screen.getByPlaceholderText(/写点什么/), "Reply body");
    await user.click(publishReply);
    expect(create).toHaveBeenCalledWith({
      topicId: 60,
      content: "Reply body",
      replyToPostId: 62,
      sourceVersion: 1,
    });
    expect(await screen.findByText("Reply body")).toBeTruthy();
    const reference = screen.getByText("Reply body").closest("article")!.querySelector('[data-slot="reply-reference"]')!;
    expect(within(reference as HTMLElement).getByText("Second")).toBeTruthy();
    expect(reference.querySelector(".typeset-forum")).toBeTruthy();
    expect(within(reference as HTMLElement).queryByText("原始内容不可见")).toBeNull();
    expect(windowRequest).toHaveBeenLastCalledWith({ topicId: 60, anchorPostNo: 80, limit: 20 });
    expect(screen.queryByText("Original body")).toBeNull();
    await waitFor(() => expect(screen.getByRole("slider").getAttribute("aria-valuenow")).toBe("80"));
    expect(screen.getByRole("slider").getAttribute("aria-valuemax")).toBe("80");
    expect(HTMLElement.prototype.scrollIntoView).toHaveBeenCalledWith({ block: "start", behavior: "auto" });
    windowRequest.mockResolvedValueOnce({
      posts: [{ ...post, id: 78, postNo: 78, renderedContent: "<p>Earlier tail</p>" }],
      replyTargets: [], beforePostNo: 78, afterPostNo: 78,
      hasBefore: true, hasAfter: true, total: 80, maxPostNo: 80,
    });
    await user.click(screen.getByRole("button", { name: "加载更早回复" }));
    expect(await screen.findByText("Earlier tail")).toBeTruthy();
    expect(windowRequest).toHaveBeenLastCalledWith({ topicId: 60, beforePostNo: 79, limit: 20 });
    expect(screen.queryByRole("button", { name: "加载更多回复" })).toBeNull();
    windowRequest.mockResolvedValueOnce({
      posts: [{ ...post, id: 77, postNo: 77, renderedContent: "<p>Middle remains reachable</p>" }],
      replyTargets: [], beforePostNo: 77, afterPostNo: 77,
      hasBefore: true, hasAfter: true, total: 80, maxPostNo: 80,
    });
    await user.click(screen.getByRole("button", { name: "加载更早回复" }));
    expect(await screen.findByText("Middle remains reachable")).toBeTruthy();
    expect(windowRequest).toHaveBeenLastCalledWith({ topicId: 60, beforePostNo: 78, limit: 20 });
  });

  // Allow for the full editor flow with coverage instrumentation on CI runners.
  it("edits and saves the complete site theme draft", async () => {
    const tokens = createEmptySiteThemeTokens();
    Object.assign(tokens, {
      "color-base-100": "#ffffff",
      "color-base-200": "#f8fafc",
      "color-base-300": "#f1f5f9",
      "color-base-content": "#111827",
      "color-icon-muted": "#64748b",
      "color-line": "#e2e8f0",
      "color-primary": "#315ef4",
      "color-primary-content": "#ffffff",
      "color-secondary": "#f0f4f8",
      "color-secondary-content": "#1f2937",
      "color-accent": "#10b981",
      "color-accent-content": "#052e2b",
      "color-neutral": "#1f2937",
      "color-neutral-content": "#ffffff",
      "color-info": "#2563eb",
      "color-info-content": "#eff6ff",
      "color-success": "#16a34a",
      "color-success-content": "#f0fdf4",
      "color-warning": "#f59e0b",
      "color-warning-content": "#fffbeb",
      "color-error": "#dc2626",
      "color-error-content": "#fef2f2",
      "radius-selector": "0.5rem",
      "radius-field": "0.5rem",
      "radius-box": "0.5rem",
      "size-selector": "0.25rem",
      "size-field": "0.25rem",
      border: "1px",
      depth: "1",
    });
    const props: ThemePreviewProps = {
      theme: {
        version: 1,
        enabled: true,
        themes: [
          { name: "gf-light", label: "Light", colorScheme: "light", tokens },
          {
            name: "gf-dark",
            label: "Dark",
            colorScheme: "dark",
            tokens: {
              ...tokens,
              "color-base-100": "#111111",
              "color-base-content": "#eeeeee",
            },
          },
        ],
      },
      defaults: {
        version: 1,
        enabled: true,
        themes: [
          {
            name: "gf-light",
            label: "Light",
            colorScheme: "light",
            tokens: { ...tokens },
          },
          {
            name: "gf-dark",
            label: "Dark",
            colorScheme: "dark",
            tokens: {
              ...tokens,
              "color-base-100": "#111111",
              "color-base-content": "#eeeeee",
            },
          },
        ],
      },
    };
    const save = vi.fn(async (value: unknown) => value);
    const themePage = payload("theme.preview", props);
    themePage.layout = {
      ...themePage.layout,
      viewer: { ...themePage.layout.viewer, adminPermissions: [5] },
    };
    const { user } = renderPage(themePage, {
      themes: { save } as unknown as GooseSiteApi["themes"],
    });
    expect(
      await screen.findByRole("heading", { level: 1, name: "主题预览设置" }),
    ).toBeTruthy();
    const descriptor = Object.getOwnPropertyDescriptor(document, "startViewTransition");
    const snapshots: string[] = [];
    const start = vi.fn((update: () => void) => {
      snapshots.push(document.documentElement.dataset.theme || "");
      const updated = new Promise<void>(resolve => setTimeout(() => {
        update();
        resolve();
      }, 10));
      return { updateCallbackDone: updated, finished: updated, skipTransition: vi.fn() };
    });
    Object.defineProperty(document, "startViewTransition", { configurable: true, value: start });
    try {
      await user.click(screen.getByRole("tab", { name: "暗色" }));
      await waitFor(() => expect(document.documentElement.dataset.theme).toBe("gf-dark"));
      expect(document.documentElement.style.getPropertyValue("--gf-color-base-100")).toBe("#111111");
      await user.click(screen.getByRole("tab", { name: "明亮" }));
      await waitFor(() => expect(document.documentElement.dataset.theme).toBe("gf-light"));
      expect(snapshots).toEqual(["gf-light", "gf-dark"]);
      expect(start).toHaveBeenCalledTimes(2);
      expect(save).not.toHaveBeenCalled();
    } finally {
      if (descriptor) Object.defineProperty(document, "startViewTransition", descriptor);
      else Reflect.deleteProperty(document, "startViewTransition");
    }
    expect(document.documentElement.style.getPropertyValue("--gf-color-line")).toBe("#e2e8f0");
    await user.click(screen.getByRole("button", { name: /Goose/ }));
    expect(document.documentElement.style.getPropertyValue("--gf-color-line")).toBe("#e2e8f0");
    await user.click(screen.getByRole("button", { name: /Warm/ }));
    await user.click(screen.getByRole('button', { name: 'Canvas color' }));
    await user.click(screen.getByRole('button', { name: '#ffffff' }));
    await user.click(screen.getByRole('button', { name: '完成' }));
    expect(screen.getByLabelText<HTMLInputElement>('Canvas value').value).toBe('#ffffff');
    expect(screen.getByText("未保存")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "保存草稿" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        expect.objectContaining({ enabled: true }),
      ),
    );
    expect(
      await screen.findByText("主题草稿已保存，不会影响全站。"),
    ).toBeTruthy();
  }, 15_000);

  it("reuses the topic list for a category without category chips or hot markers", () => {
    renderPage(
      payload("category.index", {
        category: {
          id: 4,
          name: "Coding",
          description: "Development topics",
          icon: "💻",
          color: "#8241d6",
          url: "/c/Coding/4",
        },
        sort: "latest",
        tabs: [{ key: "latest", url: "/c/Coding/4", active: true }],
        topics: [
          {
            id: 10,
            title: "Category topic",
            description: "Shared row",
            url: "/p/category-topic/10",
            author: { id: 7, username: "alice", avatarUrl: "" },
            participants: [{ id: 7, username: "alice", avatarUrl: "" }],
            categories: [
              {
                id: 9,
                name: "Hidden category",
                url: "/c/hidden/9",
                color: "#000",
              },
            ],
            replyCount: 3,
            viewCount: 900,
            pinWeight: 0,
            processStatus: 0,
            activityText: "",
            lastUpdateTime: new Date().toISOString(),
            unseen: false,
          },
        ],
        pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
      }),
    );

    expect(
      screen.getByRole("heading", { level: 1, name: "Coding" }),
    ).toBeTruthy();
    expect(screen.getByRole("link", { name: "最新回复" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Category topic" })).toBeTruthy();
    expect(screen.queryByText("Hidden category")).toBeNull();
    expect(screen.queryByText("hot")).toBeNull();
  });

  it("renders search results and submits through the SPA runtime", async () => {
    const { navigate, user } = renderPage(
      payload("search.index", {
        query: "react",
        sort: "relevance",
        matches: {
          11: { postId: 22, postNo: 3, excerpt: [
            { text: "A reply mentioning ", matched: false },
            { text: "react", matched: true },
            { text: " and <script>alert(1)</script>", matched: false },
          ] },
        },
        total: 1,
        totalPages: 2,
        topics: [
          {
            id: 11,
            title: "Search result",
            description: "Found topic",
            url: "/p/post/11/3#post-22",
            author: { id: 7, username: "alice", avatarUrl: "" },
            participants: [{ id: 7, username: "alice", avatarUrl: "" }],
            categories: [],
            replyCount: 0,
            viewCount: 5,
            pinWeight: 0,
            processStatus: 0,
            activityText: "",
            lastUpdateTime: new Date().toISOString(),
            unseen: false,
          },
        ],
        pagination: {
          page: 1,
          nextPage: 2,
          hasNext: true,
          nextUrl: "/search?q=react&page=2",
        },
      }),
    );

    expect(screen.getByRole("link", { name: "Search result" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Search result" }).getAttribute("href")).toBe("/p/post/11/3#post-22");
    expect(screen.getByText("回复 #3")).toBeTruthy();
    expect(screen.getByText("react", { selector: "mark" })).toBeTruthy();
    expect(document.querySelector("script")).toBeNull();
    expect(screen.getByText("react · 1 个结果")).toBeTruthy();
    const input = screen.getByRole("textbox", { name: "搜索主题..." });
    await user.clear(input);
    await user.type(input, "goose forum");
    await user.click(screen.getByRole("button", { name: "搜索" }));
    expect(navigate).toHaveBeenCalledWith("/search?q=goose+forum");
  });

  it("preserves search order when switching order and submitting new queries", async () => {
    const { navigate, user } = renderPage(
      payload("search.index", {
        query: "react",
        sort: "updated",
        matches: {},
        total: 0,
        totalPages: 0,
        topics: [],
        pagination: { page: 1, nextPage: 0, hasNext: false, nextUrl: "" },
      }),
    );
    expect(screen.getByRole("link", { name: "最近更新" }).getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: "最新发布" }).getAttribute("href")).toBe("/search?q=react&sort=new");
    const input = screen.getByRole("textbox", { name: "搜索主题..." });
    await user.clear(input);
    await user.type(input, "go & forum");
    await user.click(screen.getByRole("button", { name: "搜索" }));
    expect(navigate).toHaveBeenCalledWith("/search?q=go+%26+forum&sort=updated");
  });

  it("renders the Links information hierarchy and safe external links", () => {
    renderPage(
      payload("links.index", {
        totalCount: 1,
        groups: [
          {
            name: "COMMUNITY",
            emoji: "👥",
            color: "#64748b",
            links: [
              {
                name: "Example",
                desc: "Community site",
                url: "https://example.com",
                logoUrl: "",
              },
            ],
          },
        ],
      }),
    );

    expect(
      screen.getByRole("heading", { level: 1, name: "友情链接" }),
    ).toBeTruthy();
    expect(
      screen.getByRole("heading", { level: 2, name: /COMMUNITY/ }),
    ).toBeTruthy();
    const external = screen.getByRole("link", { name: /Example/ });
    expect(external.getAttribute("target")).toBe("_blank");
    expect(external.getAttribute("rel")).toBe("noopener noreferrer");
    expect(
      screen.getByRole("link", { name: "去发帖申请" }).getAttribute("href"),
    ).toBe("/publish");
    expect(
      screen
        .getAllByRole("link", { name: "友情链接" })
        .some((link) => link.getAttribute("aria-current") === "page"),
    ).toBe(true);
  });

  it("supports mobile navigation and the shell theme action", async () => {
    const { setThemePreference, user } = renderPage(
      payload("links.index", { totalCount: 0, groups: [] }),
    );

    await user.click(screen.getByRole("button", { name: "打开菜单" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("heading", { name: "菜单" })).toBeTruthy();
    expect(within(dialog).getByRole("link", { name: "Coding" })).toBeTruthy();

    await user.click(within(dialog).getByRole("button", { name: "关闭菜单" }));
    await user.hover(screen.getByRole("button", { name: "选择主题" }));
    await user.click(screen.getByRole("menuitemradio", { name: "跟随系统" }));
    expect(setThemePreference).toHaveBeenCalledWith("system");
  });

  it("renders sponsor tiers, defaults, contact, and rules", () => {
    renderPage(
      payload("sponsors.index", {
        totalCount: 1,
        content: {
          title: "感谢支持",
          description: "支持 GooseForum 的朋友们。",
        },
        contact: {
          title: "联系我们",
          description: "欢迎支持。",
          buttonText: "发送邮件",
          buttonLink: "mailto:test@example.com",
        },
        rules: [{ content: "内容公开透明。" }],
        sections: [
          {
            key: "gold",
            label: "Gold",
            tone: "gold",
            sponsors: [
              {
                name: "Alice",
                message: "",
                link: "https://example.com/alice",
                avatarUrl: "/avatar.webp",
              },
            ],
          },
        ],
      }),
    );

    expect(
      screen.getByRole("heading", { level: 1, name: "感谢支持" }),
    ).toBeTruthy();
    const sponsorHeader = screen
      .getByRole("heading", { level: 1, name: "感谢支持" })
      .closest("header");
    expect(sponsorHeader?.classList.contains("border-b")).toBe(false);
    expect(sponsorHeader?.classList.contains("lg:pb-2")).toBe(true);
    expect(screen.getByText("感谢支持 GooseForum。")).toBeTruthy();
    const sponsor = screen.getByRole("link", { name: /Alice/ });
    expect(sponsor.getAttribute("rel")).toBe("noopener noreferrer");
    expect(
      screen.getByRole("link", { name: "发送邮件" }).getAttribute("href"),
    ).toBe("mailto:test@example.com");
    expect(screen.getByText("内容公开透明。")).toBeTruthy();
  });

  it("uses official empty states when payload collections are empty", () => {
    renderPage(payload("links.index", { totalCount: 0, groups: [] }));
    expect(screen.getByText("暂无链接")).toBeTruthy();
    expect(screen.getByText("站点还没有配置友情链接。")).toBeTruthy();
  });

  it("preserves the authenticated shell actions and permission-gated admin links", async () => {
    const page = payload("links.index", { totalCount: 0, groups: [] });
    page.layout = {
      ...page.layout,
      viewer: {
        ...page.layout.viewer,
        id: 7,
        username: "alice",
        avatarUrl: "/alice.webp",
        isAuthenticated: true,
        canAccessAdmin: true,
        isModerator: true,
      },
      unread: { notifications: true, messages: true, moderationReports: false },
    };
    const { user } = renderPage(page);

    const userMenuButton = screen.getByRole("button", { name: "alice" });
    expect(userMenuButton.classList.contains("size-10")).toBe(true);
    expect(userMenuButton.classList.contains("grid")).toBe(true);
    expect(userMenuButton.classList.contains("rounded-full")).toBe(true);
    expect(userMenuButton.parentElement?.classList.contains("size-10")).toBe(
      true,
    );
    expect(
      userMenuButton.parentElement?.classList.contains("rounded-full"),
    ).toBe(true);
    expect(
      userMenuButton
        .querySelector('[data-slot="avatar"]')
        ?.classList.contains("size-9"),
    ).toBe(true);
    expect(
      userMenuButton
        .querySelector('[data-slot="avatar"]')
        ?.classList.contains("after:border-border/80"),
    ).toBe(true);
    expect(
      userMenuButton
        .querySelector('[data-slot="avatar"]')
        ?.classList.contains("ring-1"),
    ).toBe(false);
    const sidebar = document.querySelector('aside[aria-label="Sidebar"]') as HTMLElement;
    const more = within(sidebar).getByRole('button', { name: '更多' });
    expect(more.querySelector('.lucide-chevron-down')).toBeTruthy();
    expect(more.getAttribute('aria-expanded')).toBe('false');
    expect(within(sidebar).queryByRole('link', { name: '版主管理' })).toBeNull();
    more.focus();
    await user.keyboard('{Enter}');
    expect(await within(sidebar).findByRole('button', { name: '收起' })).toBe(more);
    expect(more.getAttribute('aria-expanded')).toBe('true');
    const moderationLink = within(sidebar).getByRole('link', { name: '版主管理' });
    expect(moderationLink.querySelector('.lucide-scale')).toBeTruthy();
    expect(moderationLink.closest('ul')).toBe(
      within(sidebar).getByRole('link', { name: '主题' }).closest('ul'),
    );
    expect(within(sidebar).getByRole('link', { name: '访问组' }).querySelector('.lucide-key-round')).toBeTruthy();
    expect(within(sidebar).getByRole('link', { name: '主题预览' })).toBeTruthy();
    await user.click(more);
    expect(more.getAttribute('aria-expanded')).toBe('false');
    expect(within(sidebar).queryByRole('link', { name: '版主管理' })).toBeNull();

    await user.hover(screen.getByRole("button", { name: "切换语言" }));
    expect(
      await screen.findByRole("menuitemradio", { name: "English" }),
    ).toBeTruthy();

    await user.hover(screen.getByRole("button", { name: "alice" }));
    await waitFor(() => expect(screen.getByRole('menu')).toBeTruthy());
    expect(within(screen.getByRole('menu')).queryByRole('menuitem', { name: '访问组' })).toBeNull();
    expect(within(screen.getByRole('menu')).queryByRole('menuitem', { name: '主题预览' })).toBeNull();

    expect(await screen.findByRole("menuitem", { name: /发布/ })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /设置/ })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "个人主页" }).getAttribute("href")).toBe("/u/7");
    expect(screen.getByRole("menuitem", { name: /管理后台/ })).toBeTruthy();
  });

  it.each([
    ['hot', '主题', '/'],
    ['popular', '主题', '/'],
    ['access-groups', '访问组', '/access-groups'],
  ])('keeps the selected %s item visible when the sidebar is collapsed', async (key, label, href) => {
    const current = payload('links.index', { totalCount: 0, groups: [] });
    current.layout = { ...current.layout, viewer: { ...current.layout.viewer, isAuthenticated: true }, sidebar: { ...current.layout.sidebar, activeKey: key } };
    const { user } = renderPage(current);
    const sidebar = document.querySelector('aside[aria-label="Sidebar"]') as HTMLElement;
    const selected = within(sidebar).getByRole('link', { name: label });
    expect(selected.getAttribute('href')).toBe(href);
    expect(selected.getAttribute('aria-current')).toBe('page');
    expect(within(sidebar).queryByRole('button', { name: '主题' })).toBeNull();
    const more = within(sidebar).getByRole('button', { name: '更多' });
    await user.click(more);
    const links = within(document.getElementById(more.getAttribute('aria-controls')!)!);
    expect(links.getAllByRole('link', { name: label })).toEqual([selected]);
    expect(links.queryByRole('link', { name: '最新' })).toBeNull();
    expect(links.queryByRole('link', { name: '热门' })).toBeNull();
    expect(links.queryByRole('link', { name: '流行' })).toBeNull();
    expect(within(sidebar).getByRole('link', { name: '私信' })).toBeTruthy();
    expect(within(sidebar).getByRole('link', { name: '通知' })).toBeTruthy();
    expect(links.getAllByRole('link', { name: '私信' })).toHaveLength(1);
    expect(links.getAllByRole('link', { name: '通知' })).toHaveLength(1);
    await user.click(more);
    expect(links.getByRole('link', { name: label })).toBe(selected);
  });

  it("renders category identity, fallback copy, and compact topic counts", () => {
    renderPage(
      payload("categories.index", {
        total: 2,
        categories: [
          {
            id: 1,
            name: "Coding",
            description: "Development topics",
            icon: "💻",
            color: "#8241d6",
            url: "/c/Coding/1",
            topicCount: 1_250,
          },
          {
            id: 2,
            name: "General",
            description: "",
            icon: "/general.webp",
            color: "#22c55e",
            url: "/c/General/2",
            topicCount: 3,
          },
        ],
      }),
    );

    expect(
      screen.getByRole("heading", { level: 1, name: "全部分类" }),
    ).toBeTruthy();
    expect(screen.getByText("2 个分类")).toBeTruthy();
    expect(screen.getByText("1.3k 个主题")).toBeTruthy();
    expect(screen.getByText("这个分类还没有介绍。")).toBeTruthy();
    expect(document.querySelector('a[href="/c/Coding/1"]')).toBeTruthy();
    expect(document.querySelector('img[src="/general.webp"]')).toBeTruthy();
  });

  it("renders member identity, stats, fallbacks, and pagination semantics", () => {
    renderPage(
      payload("members.index", {
        members: [
          {
            id: 7,
            username: "alice",
            nickname: "Alice",
            avatarUrl: "/alice.webp",
            wornBadge: {
              code: "helper",
              type: "system",
              grantMode: "manual",
              name: "Helper",
              description: "Helpful member",
              iconType: "image",
              iconKey: "helper",
              iconUrl: "/helper.svg",
              color: "blue",
              level: "special",
              isEnabled: true,
              isWearable: true,
              sortOrder: 1,
              source: "manual",
              reason: "",
              grantedAt: "2026-01-01 00:00:00",
            },
            bio: "",
            prestige: 1_250,
            topicCount: 12,
            replyCount: 34,
            joinedAt: "2026-01-02",
            url: "/u/7",
          },
        ],
        previousUrl: "/members?page=1",
        pagination: {
          page: 2,
          nextPage: 3,
          hasNext: true,
          nextUrl: "/members?page=3",
        },
      }),
    );

    expect(
      screen.getByRole("heading", { level: 1, name: "所有成员" }),
    ).toBeTruthy();
    expect(screen.getByText("@alice")).toBeTruthy();
    expect(screen.getByText("这位成员还没有填写个人简介。")).toBeTruthy();
    expect(screen.getByText("1.3k")).toBeTruthy();
    const wornBadge = document.querySelector('img[src="/helper.svg"]');
    const memberAvatar = wornBadge?.parentElement?.parentElement?.querySelector(
      '[data-slot="avatar"]',
    );
    expect(wornBadge?.parentElement?.parentElement?.classList.contains("isolate")).toBe(true);
    expect(wornBadge?.parentElement?.classList.contains("-right-1")).toBe(true);
    expect(wornBadge?.parentElement?.classList.contains("-left-1")).toBe(false);
    expect(wornBadge?.parentElement?.classList.contains("z-30")).toBe(true);
    expect(memberAvatar?.classList.contains("border-2")).toBe(false);
    expect(memberAvatar?.classList.contains("shadow-sm")).toBe(false);
    expect(memberAvatar?.classList.contains("after:hidden")).toBe(false);
    expect(memberAvatar?.classList.contains("group-hover:ring-1")).toBe(true);
    expect(
      screen.getByRole("link", { name: /Alice/ }).getAttribute("href"),
    ).toBe("/u/7");
    expect(
      screen.getByRole("link", { name: "上一页" }).getAttribute("rel"),
    ).toBe("prev");
    expect(
      screen.getByRole("link", { name: "下一页" }).getAttribute("rel"),
    ).toBe("next");
  });
});

it("checks interaction preference reactivation", async () => {
  window.history.replaceState(null,"","/settings?tab=notifications")
  const props=settingsProps()
  props.tabs.push({key:"notifications",url:"/settings?tab=notifications",active:false})
  const interactionMail=vi.fn().mockResolvedValue({enabled:false,types:["comment"],allowed:["mention"],available:true,revision:2,address:"***@example.invalid",daily:3,hours:2,pending:false})
  const {user}=renderPage(payload("settings.index",props),{users:{interactionMail} as unknown as GooseSiteApi["users"]})
  await user.click(await screen.findByRole("checkbox",{name:/互动邮件/}))
  await user.click(screen.getByRole("checkbox",{name:"提及"}))
  await user.click(screen.getByRole("button",{name:"保存邮件偏好"}))
  expect(interactionMail).toHaveBeenLastCalledWith({enabled:true,types:["mention"],revision:2})
});

it("keeps privacy saves locked across tab switches and preserves successful values after a failure", async () => {
  const originalURL = window.location.href;
  window.history.replaceState(null, "", "/settings?tab=privacy");
  let resolveSave!: () => void;
  const savePrivacy = vi.fn()
    .mockImplementationOnce(() => new Promise<void>((resolve) => { resolveSave = resolve; }))
    .mockRejectedValueOnce(new Error("save failed"));
  try {
    const { user } = renderPage(payload("settings.index", settingsProps()), {
      users: { savePrivacy, trustLevel: vi.fn().mockResolvedValue({ level: 100, locked: false, next: null, visitDays: 2, topicsVisited: 5 }) } as unknown as GooseSiteApi["users"],
    });
    await user.click(screen.getByRole("checkbox", { name: "展示我的主题" }));
    await user.click(screen.getByRole("tab", { name: "账号" }));
    await user.click(screen.getByRole("tab", { name: "隐私" }));
    const following = screen.getByRole("checkbox", { name: "展示关注关系" });
    expect(following.hasAttribute("disabled")).toBe(true);
    await user.click(following);
    expect(savePrivacy).toHaveBeenCalledOnce();
    resolveSave();
    await waitFor(() => expect(following.hasAttribute("disabled")).toBe(false));
    expect(screen.getByRole("checkbox", { name: "展示我的主题" }).getAttribute("aria-checked")).toBe("false");
    await user.click(following);
    await waitFor(() => expect(following.hasAttribute("disabled")).toBe(false));
    expect(savePrivacy).toHaveBeenNthCalledWith(2, { showActivity: true, showTopics: false, showFollowing: false });
    expect(following.getAttribute("aria-checked")).toBe("true");
  } finally {
    window.history.replaceState(null, "", originalURL);
  }
});

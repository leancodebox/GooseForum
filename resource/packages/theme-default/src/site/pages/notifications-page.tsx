import { trustLevelLabel } from "@gooseforum/i18n";
import type { TFunction } from "i18next";
import { useCallback, useEffect, useRef, useState } from "react";
import type {
  NotificationFilter,
  NotificationPayload,
  NotificationsPageProps,
} from "@gooseforum/client";
import { formatDate } from "../date-format";
import {
  Award,
  Bell,
  Check,
  CheckCheck,
  Info,
  MessageCircle,
  UserPlus,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@gooseforum/ui/components/badge";
import { Button } from "@gooseforum/ui/components/button";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@gooseforum/ui/components/empty";
import { Tabs, TabsList, TabsTrigger } from "@gooseforum/ui/components/tabs";
import { ListFilter, ListFilterItem } from "@gooseforum/ui/components/list-filter";
import { cn } from "@gooseforum/ui/lib/utils";
import { GooseLink, useGooseRuntime, useLatestRequest } from "@gooseforum/runtime";
import { announceUnreadStatus } from "@gooseforum/runtime/unread-status";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
import { PageHeader } from "../layout/page-header";
import { SiteListPanel } from "../layout/site-panel";
import { UserCardPopover } from "../users/user-card-popover";
import { useIntersectionSentinel } from "../use-intersection-sentinel";

const desktopNotificationColumns = "lg:grid-cols-[34px_minmax(0,1fr)_12rem_2rem]";

type ListState = {
  items: NotificationPayload[];
  nextCursor: number;
  hasNext: boolean;
  loading: boolean;
  loaded: boolean;
};

export function NotificationsPageView({
  page,
}: {
  page: NotificationsPageProps;
}) {
  const { t } = useTranslation("site.notifications");
  const runtime = useGooseRuntime();
  const serverError = useServerErrorMessage();
  const [filter, setFilter] = useState<NotificationFilter>("all");
  const [unreadCount, setUnreadCount] = useState(page.unreadCount);
  const [markingAll, setMarkingAll] = useState(false);
  const [error, setError] = useState("");
  const [lists, setLists] = useState<Record<NotificationFilter, ListState>>(
    () => ({
      all: {
        items: page.notifications.map(copy),
        nextCursor: initialCursor(page),
        hasNext: page.pagination.hasNext,
        loading: false,
        loaded: true,
      },
      unread: {
        items: [],
        nextCursor: 0,
        hasNext: true,
        loading: false,
        loaded: false,
      },
    }),
  );
  const sentinel = useRef<HTMLDivElement>(null);
  const listsRef = useRef(lists);
  const loadingFilters = useRef(new Set<NotificationFilter>());
  const beginMutationRequest = useLatestRequest();
  const readMutationVersions = useRef(new Map<number, number>());
  const markAllReadEpoch = useRef(0);
  useEffect(() => {
    listsRef.current = lists;
  }, [lists]);
  const active = lists[filter];

  const load = useCallback(
    async (target: NotificationFilter, reset = false) => {
      if (loadingFilters.current.has(target)) return;
      const current = listsRef.current[target];
      if (!reset && !current.hasNext) return;
      loadingFilters.current.add(target);
      const isCurrent = beginMutationRequest();
      setError("");
      setLists((state) => ({
        ...state,
        [target]: { ...state[target], loading: true },
      }));
      try {
        const response = await runtime.api.notifications.list(
          target,
          reset ? 0 : current.nextCursor,
          20,
        );
        if (!isCurrent()) return;
        setUnreadCount(response.unreadCount);
        announceUnreadStatus({ notifications: response.unreadCount > 0 });
        setLists((state) => ({
          ...state,
          [target]: {
            items: reset
              ? response.items.map(copy)
              : merge(state[target].items, response.items),
            nextCursor: response.nextCursor,
            hasNext: response.hasNext,
            loading: false,
            loaded: true,
          },
        }));
      } catch (reason) {
        if (!isCurrent()) return;
        setError(serverError(reason, t("loadFailed")));
        setLists((state) => ({
          ...state,
          [target]: { ...state[target], loading: false },
        }));
      } finally {
        loadingFilters.current.delete(target);
        setLists((state) =>
          state[target].loading
            ? { ...state, [target]: { ...state[target], loading: false } }
            : state,
        );
      }
    },
    [beginMutationRequest, runtime.api.notifications, serverError, t],
  );

  useEffect(() => {
    if (filter === "unread" && !lists.unread.loaded) void load("unread", true);
  }, [filter, lists.unread.loaded, load]);

  useIntersectionSentinel(
    sentinel,
    () => void load(filter),
    active.hasNext,
    "160px 0px",
  );

  async function markAllRead() {
    if (!unreadCount || markingAll) return;
    const previous = lists;
    const previousCount = unreadCount;
    const isCurrent = beginMutationRequest();
    markAllReadEpoch.current++;
    setMarkingAll(true);
    setError("");
    setUnreadCount(0);
    announceUnreadStatus({ notifications: false });
    setLists((state) => ({
      all: {
        ...state.all,
        items: state.all.items.map((item) => ({ ...item, isRead: true })),
      },
      unread: { ...state.unread, items: [], hasNext: false, loaded: true },
    }));
    try {
      await runtime.api.notifications.markAllRead();
    } catch (reason) {
      if (isCurrent()) {
        setLists(previous);
        setUnreadCount(previousCount);
        announceUnreadStatus({ notifications: previousCount > 0 });
        setError(
          serverError(reason, t("markAllReadFailed")),
        );
      }
    } finally {
      setMarkingAll(false);
    }
  }

  function markRead(item: NotificationPayload) {
    if (item.isRead) return;
    beginMutationRequest();
    const itemMutationVersion = (readMutationVersions.current.get(item.id) ?? 0) + 1;
    readMutationVersions.current.set(item.id, itemMutationVersion);
    const markAllEpoch = markAllReadEpoch.current;
    const previousCount = unreadCount;
    setUnreadCount((count) => Math.max(0, count - 1));
    announceUnreadStatus({ notifications: previousCount - 1 > 0 });
    setLists((state) => ({
      all: {
        ...state.all,
        items: state.all.items.map((entry) =>
          entry.id === item.id ? { ...entry, isRead: true } : entry,
        ),
      },
      unread: {
        ...state.unread,
        items: state.unread.items.filter((entry) => entry.id !== item.id),
      },
    }));
    void runtime.api.notifications.markRead(item.id).catch(() => {
      if (
        readMutationVersions.current.get(item.id) === itemMutationVersion &&
        markAllReadEpoch.current === markAllEpoch
      ) {
        setLists((state) => ({
          ...state,
          all: {
            ...state.all,
            items: state.all.items.map((entry) =>
              entry.id === item.id ? { ...entry, isRead: false } : entry,
            ),
          },
          unread: state.unread.items.some((entry) => entry.id === item.id)
            ? state.unread
            : { ...state.unread, items: [copy({ ...item, isRead: false }), ...state.unread.items] },
        }));
        setUnreadCount((count) => count + 1);
        announceUnreadStatus({ notifications: true });
      }
    });
  }

  return (
    <main className="min-w-0 pb-8">
      <PageHeader
        compact
        title={t("title")}
        description={t("summary", { total: active.items.length })}
        badge={
          unreadCount ? (
            <Badge>{t("unread", { count: unreadCount })}</Badge>
          ) : null
        }
        actions={
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!unreadCount || markingAll}
            onClick={() => void markAllRead()}
          >
            <CheckCheck data-icon="inline-start" />
            {markingAll ? t("loadingMore") : t("markAllRead")}
          </Button>
        }
      />
      {error ? (
        <p className="px-4 py-2 text-sm text-destructive lg:px-0">{error}</p>
      ) : null}
      <SiteListPanel>
        <Tabs
          value={filter}
          onValueChange={(value) => setFilter(value as NotificationFilter)}
          className="gap-0"
        >
          <div className="border-b px-3 py-3">
            <ListFilter asChild>
              <TabsList>
                <ListFilterItem asChild>
                  <TabsTrigger value="all">{t("tabs.all")}</TabsTrigger>
                </ListFilterItem>
                <ListFilterItem asChild>
                  <TabsTrigger value="unread">
                    {t("tabs.unread")}
                    {unreadCount ? (
                      <Badge className="h-4 px-1 text-[10px]">{unreadCount}</Badge>
                    ) : null}
                  </TabsTrigger>
                </ListFilterItem>
              </TabsList>
            </ListFilter>
          </div>
        </Tabs>
        <div className={cn("hidden gap-3 border-b bg-muted/50 px-3 py-2 text-[11px] font-bold uppercase text-muted-foreground lg:grid", desktopNotificationColumns)}>
          <span />
          <span>{t("notification")}</span>
          <span className="text-right">{t("time")}</span>
        </div>
        {active.items.length ? (
          <div className="divide-y">
            {active.items.map((item) => (
              <NotificationRow
                key={item.id}
                item={item}
                locale={runtime.locale}
                t={t}
                onRead={() => markRead(item)}
              />
            ))}
          </div>
        ) : active.loading ? (
          <NotificationEmpty loading title={t("loadingMore")} description="" />
        ) : (
          <NotificationEmpty
            title={t(filter === "unread" ? "unreadEmptyTitle" : "emptyTitle")}
            description={t(
              filter === "unread"
                ? "unreadEmptyDescription"
                : "emptyDescription",
            )}
          />
        )}
        <div
          ref={sentinel}
          className="border-t px-4 py-3 text-center text-xs font-semibold text-muted-foreground"
        >
          {active.hasNext ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={active.loading}
              onClick={() => void load(filter)}
            >
              {active.loading ? t("loadingMore") : t("loadMore")}
            </Button>
          ) : active.items.length ? (
            t("noMore")
          ) : null}
        </div>
      </SiteListPanel>
    </main>
  );
}

function NotificationRow({
  item,
  locale,
  t,
  onRead,
}: {
  item: NotificationPayload;
  locale: string;
  t: TFunction<"site.notifications">;
  onRead(): void;
}) {
  const Icon =
    item.eventType === "follow"
      ? UserPlus
      : item.eventType === "badge"
        ? Award
        : item.eventType === "system"
          ? Info
          : MessageCircle;
  const { t: sharedText } = useTranslation("shared.shell");
  const actor = actorName(item, t, sharedText);
  const actorUrl = item.actor.id ? `/u/${item.actor.id}` : "";
  const target = targetUrl(item, actorUrl);
  const timestamp = formatDate(item.createdAt, locale);
  return (
    <article
      data-read={item.isRead || undefined}
      className={cn(
        "relative grid grid-cols-[34px_minmax(0,1fr)] items-center gap-3 px-3 py-1.5",
        !item.isRead && "grid-cols-[34px_minmax(0,1fr)_2rem]",
        desktopNotificationColumns,
        item.isRead
          ? "hover:bg-muted/40"
          : "bg-primary/5 before:absolute before:inset-y-0 before:left-0 before:w-0.5 before:bg-primary hover:bg-primary/10",
      )}
    >
      <span aria-hidden="true" className="flex size-8 items-center justify-center text-muted-foreground">
        <Icon className="size-4" />
      </span>
      <div className="min-w-0">
        <div className="flex min-w-0 items-center gap-1.5 text-sm leading-5">
          {actorUrl && item.eventType !== "badge" ? (
            <UserCardPopover
              user={{
                id: item.actor.id,
                username: actor,
                avatarUrl: item.actor.avatarUrl,
              }}
            >
              <GooseLink
                href={actorUrl}
                className="max-w-[42%] shrink-0 truncate font-semibold hover:text-primary"
                onClick={onRead}
              >
                {actor}
              </GooseLink>
            </UserCardPopover>
          ) : (
            <span className="max-w-[42%] shrink-0 truncate font-semibold">
              {item.eventType === "follow" ? actor : titleText(item, t)}
            </span>
          )}
          {item.actor.id || item.eventType === "follow" ? (
            <span className="shrink-0 text-muted-foreground">
              {verb(item, t, sharedText)}
            </span>
          ) : null}
          {target ? (
            <GooseLink
              href={target}
              className="min-w-0 truncate font-semibold text-primary"
              onClick={onRead}
            >
              {notificationText(item, t, sharedText)}
            </GooseLink>
          ) : (
            <span className="min-w-0 truncate font-medium">
              {notificationText(item, t, sharedText)}
            </span>
          )}
          {!item.isRead ? (
            <span className="size-1.5 rounded-full bg-primary" />
          ) : null}
        </div>
        {item.content && item.content !== notificationText(item, t, sharedText) ? (
          <p className="line-clamp-1 text-xs text-muted-foreground">
            {item.content}
          </p>
        ) : null}
        <time dateTime={item.createdAt} className="mt-1 block text-xs text-muted-foreground lg:hidden">
          {timestamp}
        </time>
      </div>
      <time dateTime={item.createdAt} className="hidden whitespace-nowrap text-right text-xs tabular-nums text-muted-foreground lg:block">
        {timestamp}
      </time>
      {!item.isRead ? (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          title={t("markRead")}
          aria-label={t("markRead")}
          onClick={onRead}
        >
          <Check />
        </Button>
      ) : null}
    </article>
  );
}

function NotificationEmpty({
  title,
  description,
  loading = false,
}: {
  title: string;
  description: string;
  loading?: boolean;
}) {
  return (
    <Empty className="min-h-52 border-0">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <Bell className={loading ? "animate-pulse" : ""} />
        </EmptyMedia>
        <EmptyTitle>{title}</EmptyTitle>
        {description ? (
          <EmptyDescription>{description}</EmptyDescription>
        ) : null}
      </EmptyHeader>
    </Empty>
  );
}

function copy(item: NotificationPayload) {
  return { ...item };
}
function merge(
  current: NotificationPayload[],
  incoming: NotificationPayload[],
) {
  const ids = new Set(current.map((item) => item.id));
  return [
    ...current,
    ...incoming.filter((item) => {
      if (ids.has(item.id)) return false;
      ids.add(item.id);
      return true;
    }),
  ];
}
function initialCursor(page: NotificationsPageProps) {
  if (!page.pagination.hasNext) return 0;
  try {
    return (
      Number(
        new URL(
          page.pagination.nextUrl,
          "http://gooseforum.local",
        ).searchParams.get("cursor"),
      ) ||
      page.notifications.at(-1)?.id ||
      0
    );
  } catch {
    return page.notifications.at(-1)?.id || 0;
  }
}
function template(
  item: NotificationPayload,
  t: TFunction<"site.notifications">,
  sharedText: TFunction<"shared.shell">,
) {
  const key = item.payload.templateKey?.replace("notifications.templates.", "");
  switch (key) {
    case "badge":
      return t("templates.badge", {
        badge: item.payload.templateParams?.badgeName || item.payload.metadata?.badgeName || "",
      });
    case "trustPromotion":
      return t("templates.trustPromotion", {
        level: trustLevelLabel(item.payload.templateParams?.trustLevel ?? 0, sharedText),
      });
    case "comment": return t("templates.comment");
    case "follow": return t("templates.follow");
    case "mention": return t("templates.mention");
    case "postReply": return t("templates.postReply");
    case "topicPost": return t("templates.topicPost");
    default: return "";
  }
}
function actorName(
  item: NotificationPayload,
  t: TFunction<"site.notifications">,
  sharedText: TFunction<"shared.shell">,
) {
  return item.eventType === "badge"
    ? template(item, t, sharedText) || item.title || t("actorFallback")
    : item.actor.username ||
        item.payload.actorName ||
        item.payload.metadata?.followerName ||
        t("actorFallback");
}
function titleText(
  item: NotificationPayload,
  t: TFunction<"site.notifications">,
) {
  if (item.payload.templateKey === 'notifications.templates.trustPromotion') return t('trustLevel');
  return item.title || t("fallback");
}
function notificationText(
  item: NotificationPayload,
  t: TFunction<"site.notifications">,
  sharedText: TFunction<"shared.shell">,
) {
  const translated = template(item, t, sharedText);
  if (item.eventType === "badge")
    return (
      translated ||
      (item.payload.metadata?.badgeName
        ? t("badgeEarned", { badge: item.payload.metadata.badgeName })
        : item.content || item.payload.content || t("fallback"))
    );
  if (item.eventType === "follow")
    return (
      translated ||
      item.content ||
      item.payload.content ||
      t("followDescription", { actor: actorName(item, t, sharedText) })
    );
  return (
    item.topic?.title ||
    translated ||
    item.content ||
    item.payload.content ||
    t("fallback")
  );
}
function verb(
  item: NotificationPayload,
  t: TFunction<"site.notifications">,
  sharedText: TFunction<"shared.shell">,
) {
  const translated = template(item, t, sharedText);
  if (translated && item.eventType !== "badge") return translated;
  if (item.eventType === "follow") return t("verb.follow");
  if (item.eventType === "post_reply") return t("verb.reply");
  if (item.eventType === "comment" || item.eventType === "topic_post")
    return t("verb.comment");
  return titleText(item, t);
}
function targetUrl(item: NotificationPayload, actorUrl: string) {
  if (item.payload.templateKey === 'notifications.templates.trustPromotion') return '/settings?tab=account';
  if (item.topic) return item.topic.url;
  if (item.eventType === "badge")
    return item.payload.metadata?.profileUrl || actorUrl;
  if (item.eventType === "follow") return actorUrl;
  return "";
}

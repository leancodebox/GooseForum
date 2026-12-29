import { avatarInitial } from "@gooseforum/ui/lib/avatar-initial";
import { memo, useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import type { PagePayload, TopicPayload } from "@gooseforum/client";
import type { TFunction } from "i18next";
import {
  ChevronLeft,
  ChevronRight,
  Pin,
  RefreshCw,
  Sparkles,
  SquareCheck,
} from "lucide-react";
import {
  Avatar,
  AvatarFallback,
  AvatarImage,
} from "@gooseforum/ui/components/avatar";
import { Button } from "@gooseforum/ui/components/button";
import { useTranslation } from "react-i18next";
import { toast } from "@gooseforum/ui/components/sonner";
import { GooseLink, useGooseRuntime, useGoosePageFetcher, useLatestRequest } from "@gooseforum/runtime";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
import { UserCardPopover } from "../users/user-card-popover";
import { userDisplayName } from "../users/display-name";
import { appendUniqueById } from "../collection-utils";
import { formatTopicActivityTime } from "../date-format";
import { useIntersectionSentinel } from "../use-intersection-sentinel";
import { TopicCategoryLink } from "./topic-category";
import { readMode, type TopicListMode } from "./topic-list-mode";

type TopicPagination = {
  page: number;
  nextPage: number;
  hasNext: boolean;
  nextUrl: string;
};

type TopicPage = {
  topics: TopicPayload[];
  pagination: TopicPagination;
};

export function TopicListToolbar({
  children,
  action,
}: {
  children: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div
      data-slot="topic-list-toolbar"
      className="flex flex-col gap-3 border-b px-4 py-3 lg:flex-row lg:items-center lg:justify-between"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-2">{children}</div>
      {action}
    </div>
  );
}

export function useTopicList<T extends TopicPage>(page: T, pageUrl: string) {
  const fetchPage = useGoosePageFetcher();
  const serverError = useServerErrorMessage();
  const [topics, setTopics] = useState(page.topics);
  const [pagination, setPagination] = useState(page.pagination);
  const [mode, setMode] = useState<TopicListMode>(readMode);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const sentinel = useRef<HTMLDivElement>(null);
  const beginRequest = useLatestRequest();
  const loadingRef = useRef(loading);
  const currentPageUrl = useRef(pageUrl);
  const currentTopics = useRef(page.topics);
  const currentPagination = useRef(page.pagination);
  const paginationRef = useRef(pagination);

  useEffect(() => {
    loadingRef.current = loading;
  }, [loading]);

  useEffect(() => {
    const nextMode = readMode();
    if (
      mode === nextMode &&
      currentPageUrl.current === pageUrl &&
      currentTopics.current === page.topics &&
      currentPagination.current === page.pagination
    )
      return;
    setMode(nextMode);
    currentPageUrl.current = pageUrl;
    currentTopics.current = page.topics;
    currentPagination.current = page.pagination;
    beginRequest();
    setTopics(page.topics);
    setPagination(page.pagination);
    setLoading(false);
    setError("");
  }, [beginRequest, mode, page, pageUrl]);

  useEffect(() => {
    paginationRef.current = pagination;
  }, [pagination]);

  const loadMore = useCallback(async () => {
    const currentPaginationValue = paginationRef.current;
    if (
      mode !== "waterfall" ||
      loadingRef.current ||
      !currentPaginationValue.hasNext ||
      !currentPaginationValue.nextUrl ||
      !fetchPage
    ) {
      return;
    }
    const isCurrent = beginRequest();
    loadingRef.current = true;
    setLoading(true);
    setError("");
    try {
      const next = (await fetchPage(
        currentPaginationValue.nextUrl,
      )) as PagePayload<T>;
      if (!isCurrent()) return;
      setTopics((existing) => appendUniqueById(existing, next.props.topics));
      setPagination(next.props.pagination);
    } catch (reason) {
      if (isCurrent()) {
        setError(serverError(reason, "load failed"));
      }
    } finally {
      loadingRef.current = false;
      if (isCurrent()) setLoading(false);
    }
  }, [beginRequest, mode, fetchPage, serverError]);

  useIntersectionSentinel(sentinel, () => void loadMore(), mode === "waterfall");

  return {
    topics,
    pagination,
    mode,
    loading,
    error,
    sentinel,
    loadMore,
  };
}

export function TopicListRefresh({
  pageUrl,
  hasNewTopics = false,
}: {
  pageUrl: string;
  hasNewTopics?: boolean;
}) {
  const { t } = useTranslation("site.home");
  const runtime = useGooseRuntime();
  const serverError = useServerErrorMessage();
  const [refreshing, setRefreshing] = useState(false);
  const label = hasNewTopics ? t("newTopicsAvailable") : t("refreshTopics");

  async function refresh() {
    const url = new URL(pageUrl, window.location.origin);
    url.searchParams.delete("page");
    url.searchParams.delete("cursor");
    setRefreshing(true);
    try {
      await runtime.navigate(url.pathname + url.search, {
        replace: true,
        onError: (reason) => toast.error(serverError(reason, t("retryLoad"))),
      });
    } finally {
      setRefreshing(false);
    }
  }

  return (
    <span className="shrink-0 border-l pl-2">
      <Button
        variant="ghost"
        size="icon-sm"
        className="relative"
        title={label}
        aria-label={label}
        disabled={refreshing || runtime.isNavigating}
        onClick={refresh}
      >
        <RefreshCw className={refreshing ? "motion-safe:animate-spin" : undefined} />
        {hasNewTopics && (
          <span aria-hidden="true" className="absolute top-0.5 right-0.5 size-1.5 rounded-full bg-destructive ring-1 ring-background" />
        )}
      </Button>
      <span role="status" className="sr-only">{hasNewTopics ? label : ""}</span>
    </span>
  );
}

export const TopicTable = memo(function TopicTable({
  topics,
  showPinned = false,
  showCategories = true,
  showHot = true,
  renderDescription,
  t,
}: {
  topics: TopicPayload[];
  showPinned?: boolean;
  showCategories?: boolean;
  showHot?: boolean;
  renderDescription?: (topic: TopicPayload) => ReactNode;
  t: TFunction<"site.home">;
}) {
  return (
    <div role="table" aria-label={t("topic")}>
      <div
        role="row"
        className="hidden grid-cols-[minmax(0,1fr)_112px_72px_72px_96px] gap-3 border-b px-4 py-1.5 text-[13px] text-muted-foreground lg:grid"
      >
        <span role="columnheader">{t("topic")}</span>
        <span role="columnheader" className="whitespace-nowrap text-center">{t("users")}</span>
        <span role="columnheader" className="whitespace-nowrap text-center">{t("replies")}</span>
        <span role="columnheader" className="whitespace-nowrap text-center">{t("views")}</span>
        <span role="columnheader" className="whitespace-nowrap text-right">{t("activity")}</span>
      </div>
      {topics.map((topic) => (
        <TopicRow
          key={topic.id}
          topic={topic}
          showPinned={showPinned}
          showCategories={showCategories}
          showHot={showHot}
          renderDescription={renderDescription}
          t={t}
        />
      ))}
    </div>
  );
});

const TopicRow = memo(function TopicRow({
  topic,
  showPinned,
  showCategories,
  showHot,
  renderDescription,
  t,
}: {
  topic: TopicPayload;
  showPinned: boolean;
  showCategories: boolean;
  showHot: boolean;
  renderDescription?: (topic: TopicPayload) => ReactNode;
  t: TFunction<"site.home">;
}) {
  const isHot = showHot && topic.viewCount > 500;
  const hasMobileLabels =
    (showCategories && topic.categories.length > 0) || isHot;

  return (
    <div
      role="row"
      data-slot="topic-row"
      className="group relative grid grid-cols-[40px_minmax(0,1fr)_auto] grid-rows-[auto_auto] gap-x-2.5 gap-y-1 px-3 py-2 after:absolute after:inset-x-3 after:bottom-0 after:h-px after:bg-border hover:bg-muted/50 last:after:hidden sm:grid-cols-[44px_minmax(0,1fr)_auto] sm:px-4 sm:after:inset-x-4 lg:min-h-16 lg:grid-cols-[minmax(0,1fr)_112px_72px_72px_96px] lg:grid-rows-1 lg:items-center lg:gap-3 lg:py-2.5"
    >
      <div
        role="cell"
        data-slot="topic-row-mobile-avatar"
        className="row-span-2 self-start lg:hidden"
      >
        <UserCardPopover user={topic.author}>
          <GooseLink
            href={`/u/${topic.author.id}`}
            title={userDisplayName(topic.author)}
            className="block size-10 rounded-full sm:size-11"
          >
            <Avatar className="size-full after:hidden">
              <AvatarImage
                src={topic.author.avatarUrl}
                alt={userDisplayName(topic.author)}
              />
              <AvatarFallback userId={topic.author.id} animateFrame>
                {avatarInitial(topic.author.nickname, topic.author.username)}
              </AvatarFallback>
            </Avatar>
          </GooseLink>
        </UserCardPopover>
      </div>
      <div role="cell" className="min-w-0 lg:col-start-1">
        <div className="flex min-h-6 flex-wrap items-center gap-x-2 gap-y-1">
          <h2 className="flex w-full min-w-0 max-w-full items-start gap-2 lg:w-auto lg:items-center">
            <GooseLink
              href={topic.url}
              data-slot="topic-row-title"
              className="line-clamp-2 min-w-0 text-base font-medium leading-[1.35] group-hover:text-primary sm:text-[17px] lg:flex lg:items-center lg:text-base lg:leading-6"
            >
              {showPinned && topic.pinWeight > 0 ? (
                <Pin
                  data-slot="topic-row-pin"
                  aria-hidden="true"
                  className="mr-2 inline size-[1em] shrink-0 rotate-45 align-[-0.125em] text-destructive"
                />
              ) : null}
              {topic.isQuestion && topic.solved && (
                <SquareCheck
                  role="img"
                  aria-label={t("qaSolved")}
                  className="mr-1 inline size-[1.125em] shrink-0 align-[-0.15em] text-success"
                />
              )}
              <span className="lg:truncate">{topic.title}</span>
            </GooseLink>
            {topic.unseen ? (
              <span className="mt-1.5 size-2 shrink-0 rounded-full bg-primary lg:mt-0" />
            ) : null}
          </h2>
          {showCategories
            ? topic.categories.map((category) => (
                <TopicCategoryLink
                  key={category.id}
                  category={category}
                />
              ))
            : null}
          {isHot ? (
            <span className="hidden items-center gap-1 text-[11px] font-semibold text-warning lg:flex">
              <Sparkles className="size-3" />
              hot
            </span>
          ) : null}
        </div>
        {renderDescription ? renderDescription(topic) : (
          <p className="mt-1 hidden min-h-5 truncate text-[13px] text-muted-foreground lg:block">
            {topicDescription(topic)}
          </p>
        )}
      </div>
      <div
        role="cell"
        data-slot="topic-row-mobile-replies"
        className="self-start text-right text-base font-semibold tabular-nums lg:hidden"
        aria-label={`${t("replies")}: ${topic.replyCount}`}
      >
        {compactNumber(topic.replyCount)}
      </div>
      <div
        role="cell"
        data-slot="topic-row-mobile-meta"
        className="col-start-2 flex min-w-0 items-center gap-1 overflow-hidden text-xs text-muted-foreground lg:hidden"
      >
        {hasMobileLabels ? (
          <span className="flex min-w-0 items-center gap-1 overflow-hidden">
            {showCategories
              ? topic.categories.map((category) => (
                  <TopicCategoryLink
                    key={category.id}
                    category={category}
                    variant="compact"
                  />
                ))
              : null}
            {isHot ? (
              <span className="inline-flex shrink-0 items-center gap-1 text-[11px] font-semibold text-warning">
                <Sparkles className="size-3" />
                hot
              </span>
            ) : null}
          </span>
        ) : null}
      </div>
      <time
        role="cell"
        className="col-start-3 whitespace-nowrap self-end text-right text-[11px] text-muted-foreground lg:hidden"
        dateTime={topic.lastUpdateTime}
      >
        {formatTopicActivityTime(topic.lastUpdateTime, t)}
      </time>
      <div role="cell" className="hidden text-xs text-muted-foreground lg:flex lg:justify-center">
        <AvatarStack users={topic.participants} />
      </div>
      <div role="cell" className="hidden text-center font-semibold lg:block">
        {compactNumber(topic.replyCount)}
      </div>
      <div
        role="cell"
        className="hidden text-center text-muted-foreground lg:block"
      >
        {compactNumber(topic.viewCount)}
      </div>
      <div
        role="cell"
        className="hidden text-right text-[13px] text-muted-foreground lg:block"
      >
        {formatTopicActivityTime(topic.lastUpdateTime, t)}
      </div>
    </div>
  );
});

function AvatarStack({
  users,
}: {
  users: TopicPayload["participants"];
}) {
  return (
    <div
      data-slot="avatar-stack"
      className="relative h-[var(--avatar-size)] shrink-0 [--avatar-size:24px] [--avatar-step:16px] lg:[--avatar-size:32px] lg:[--avatar-step:20px]"
      style={{ width: `calc(var(--avatar-size) + ${Math.max(0, users.length - 1)} * var(--avatar-step))` }}
    >
      {users.map((user, index) => (
        <UserCardPopover key={user.id} user={user}>
          <GooseLink
            href={`/u/${user.id}`}
            title={userDisplayName(user)}
            style={{ left: `calc(${index} * var(--avatar-step))` }}
            className="absolute inset-y-0 isolate size-[var(--avatar-size)] rounded-full ring-2 ring-background transition-transform duration-150 hover:z-10 hover:scale-110 data-[state=open]:z-10 data-[state=open]:scale-110"
          >
            <Avatar className="size-full after:hidden">
              <AvatarImage src={user.avatarUrl} alt={userDisplayName(user)} />
              <AvatarFallback userId={user.id} animateFrame>
                {avatarInitial(user.nickname, user.username)}
              </AvatarFallback>
            </Avatar>
          </GooseLink>
        </UserCardPopover>
      ))}
    </div>
  );
}

export function TopicListFooter({
  mode,
  pagination,
  loading,
  error,
  t,
  onLoad,
  previousUrl,
  pageUrl,
}: {
  mode: TopicListMode;
  pagination: TopicPagination;
  loading: boolean;
  error: string;
  t: TFunction<"site.home">;
  onLoad(): Promise<void>;
  previousUrl?: string;
  pageUrl?: string;
}) {
  const previous =
    previousUrl ??
    (pageUrl
      ? previousTopicPageUrl(pageUrl, pagination.page)
      : pagination.page > 1
        ? `?page=${pagination.page - 1}`
        : "");
  return (
    <nav className="border-t bg-muted/50 p-3 text-center">
      {mode === "pagination" ? (
        <div className="flex justify-center gap-2">
          {previous ? (
            <Button asChild variant="outline" size="sm">
              <GooseLink href={previous} rel="prev">
                <ChevronLeft />
                {t("previous")}
              </GooseLink>
            </Button>
          ) : null}
          <span className="px-2 py-1.5 text-xs font-semibold">
            {t("currentPage", { page: pagination.page })}
          </span>
          {pagination.hasNext ? (
            <Button asChild variant="outline" size="sm">
              <GooseLink href={pagination.nextUrl} rel="next">
                {t("next")}
                <ChevronRight />
              </GooseLink>
            </Button>
          ) : null}
        </div>
      ) : pagination.hasNext ? (
        <Button
          variant="ghost"
          size="sm"
          disabled={loading}
          onClick={() => void onLoad()}
        >
          {loading ? t("loading") : error ? t("retryLoad") : t("loadMore")}
        </Button>
      ) : (
        <p className="text-xs text-muted-foreground">{t("allShown")}</p>
      )}
      {error ? (
        <p className="mt-2 text-xs text-destructive">{t("autoLoadFailed")}</p>
      ) : null}
    </nav>
  );
}

function previousTopicPageUrl(pageUrl: string, page: number) {
  if (page <= 1) return "";
  try {
    const url = new URL(pageUrl, "http://gooseforum.local");
    url.searchParams.set("page", String(page - 1));
    return `${url.pathname}${url.search}${url.hash}`;
  } catch {
    return `?page=${page - 1}`;
  }
}

export function compactNumber(value: number) {
  return value >= 1e6
    ? `${(value / 1e6).toFixed(value >= 1e7 ? 0 : 1)}m`
    : value >= 1e3
      ? `${(value / 1e3).toFixed(value >= 1e4 ? 0 : 1)}k`
      : String(value);
}

function topicDescription(topic: TopicPayload) {
  return (
    topic.description?.trim() ||
    [
      "(｀・ω・´)",
      "( ´ ▽ ` )ﾉ",
      "(ง •̀_•́)ง",
      "(｡･ω･｡)",
      "(￣▽￣)ノ",
      "(っ´ω`)っ",
    ][Math.abs(topic.id) % 6]
  );
}

import { QuestionFilter } from "../topics/question-filter";
import type { HomeProps, LayoutPayload } from "@gooseforum/client";
import { Mail, Plus, UsersRound, RefreshCw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@gooseforum/ui/components/button";
import { ListFilter, ListFilterItem } from "@gooseforum/ui/components/list-filter";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@gooseforum/ui/components/empty";
import { GooseLink, useGooseRuntime, usePublicTopicMax } from "@gooseforum/runtime";
import { AnnouncementPanel } from "../content/announcement-panel";
import { SiteListPanel } from "../layout/site-panel";
import {
  TopicListFooter,
  TopicListToolbar,
  TopicListModeSwitch,
  TopicTable,
  useTopicList,
} from "../topics/topic-list";

export function HomePageView({
  layout,
  page,
  pageUrl,
}: {
  layout: LayoutPayload;
  page: HomeProps;
  pageUrl: string;
}) {
  const { t } = useTranslation("site.home");
  const { mode, switchMode, topics, pagination, loading, error, loadMore, sentinel } = useTopicList(page, pageUrl);
  const runtime = useGooseRuntime();
  const latestPublicID = usePublicTopicMax();
  const hasNewTopics = page.publicMaxTopicId !== undefined && latestPublicID !== undefined && latestPublicID > page.publicMaxTopicId;
  const refreshTopics = () => {
    const url = new URL(pageUrl, window.location.origin);
    url.searchParams.delete("page");
    url.searchParams.delete("cursor");
    void runtime.navigate(`${url.pathname}${url.search}`, { replace: true });
  };
  return (
    <div className="pb-12">
      {layout.viewer.requiresEmailVerification ? (
        <aside className="border-y border-warning/30 bg-warning/10 lg:-mt-3 lg:mb-3 lg:rounded-b-lg lg:border-x lg:border-t-0">
          <div className="flex items-center gap-2 px-3 py-2 text-[13px] text-warning lg:px-4 lg:text-sm">
            <Mail className="size-4" />
            <div className="flex-1">
              <strong>{t("emailTitle")}</strong> · {t("emailDescription")}
            </div>
            <GooseLink href="/settings" className="font-semibold">
              {t("emailAction")}
            </GooseLink>
          </div>
        </aside>
      ) : null}
      <AnnouncementPanel announcement={page.announcement} />
      <SiteListPanel>
        <TopicListToolbar
          action={
            <Button asChild className="shrink-0">
              <GooseLink href="/publish">
                <Plus data-icon="inline-start" />
                {t("newTopic")}
              </GooseLink>
            </Button>
          }
        >
            <ListFilter asChild>
            <nav>
              {page.tabs.map((tab) => (
                <ListFilterItem
                  key={tab.key}
                  asChild
                >
                  <GooseLink
                    href={tab.url}
                    aria-current={tab.active ? "page" : undefined}
                  >
                    {tab.key === "latest"
                      ? t("latest")
                      : tab.key === "hot"
                        ? t("hot")
                        : tab.key === "popular"
                          ? t("popular")
                          : tab.label || tab.key}
                  </GooseLink>
                </ListFilterItem>
              ))}
            </nav>
            </ListFilter>
            <QuestionFilter pageUrl={pageUrl} />
            <TopicListModeSwitch
              mode={mode}
              t={t}
              onClick={switchMode}
            />
        </TopicListToolbar>
        {hasNewTopics ? (
          <div className="border-b px-4 py-2" role="status">
            <Button variant="outline" className="w-full" disabled={runtime.isNavigating} onClick={refreshTopics}>
              <RefreshCw data-icon="inline-start" />{t("newTopicsAvailable")}
            </Button>
          </div>
        ) : null}
        <TopicTable
          topics={topics}
          showPinned={page.sort === "" || page.sort === "latest"}
          t={t}
        />
        {!topics.length ? (
          <Empty className="min-h-48 border-0">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <UsersRound />
              </EmptyMedia>
              <EmptyTitle>{t("emptyTitle")}</EmptyTitle>
              <EmptyDescription>{t("emptyDescription")}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : null}
        <TopicListFooter
          mode={mode}
          pagination={pagination}
          loading={loading}
          error={error}
          t={t}
          onLoad={loadMore}
          pageUrl={pageUrl}
        />
        <div ref={sentinel} />
      </SiteListPanel>
    </div>
  );
}

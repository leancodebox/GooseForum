import { QuestionFilter } from "../topics/question-filter";
import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import type { SearchPageProps } from "@gooseforum/client";
import { Search, UsersRound } from "lucide-react";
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
import { Input } from "@gooseforum/ui/components/input";
import { ListFilter, ListFilterItem } from "@gooseforum/ui/components/list-filter";
import { GooseLink, useGooseRuntime } from "@gooseforum/runtime";
import { PageHeader } from "../layout/page-header";
import { SiteListPanel } from "../layout/site-panel";
import { searchUrl } from "@gooseforum/runtime/search-url";
import { compactNumber, TopicListToolbar, TopicTable } from "../topics/topic-list";

export function SearchPageView({ page }: { page: SearchPageProps }) {
  const queryInputId = useId();
  const { t: searchT } = useTranslation("site.search");
  const { t: topicT } = useTranslation("site.home");
  const runtime = useGooseRuntime();
  const [query, setQuery] = useState(page.query);
  const payloadQuery = useRef(page.query);
  const hasQuery = Boolean(page.query.trim());
  const sort = page.sort;
  const qa = page.questionFilter ?? "all";

  useEffect(() => {
    if (payloadQuery.current === page.query) return;
    payloadQuery.current = page.query;
    setQuery(page.query);
  }, [page.query]);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void runtime.navigate(searchUrl(query, sort, 1, qa));
  }

  const description = hasQuery
    ? `${page.query} · ${searchT("resultCount", { total: compactNumber(page.total) })}`
    : searchT("emptyPrompt");

  return (
    <main className="min-w-0 pb-8">
      <PageHeader
        compact
        title={searchT("title")}
        description={description}
        badge={
          <Badge variant="secondary" className="h-5 text-[11px] uppercase">
            {searchT("label")}
          </Badge>
        }
        actions={
          <form
            action="/search"
            method="get"
            className="w-full lg:w-96"
            onSubmit={submit}
          >
            {qa !== "all" && <input type="hidden" name="qa" value={qa} />}
            <input type="hidden" name="sort" value={sort} />
            <div className="flex h-10 items-center gap-2 rounded-md border bg-background px-3 text-sm text-muted-foreground transition focus-within:border-primary focus-within:ring-4 focus-within:ring-primary/20">
              <Search className="size-4 shrink-0" />
              <label htmlFor={queryInputId} className="sr-only">
                {searchT("inputPlaceholder")}
              </label>
              <Input
                id={queryInputId}
                name="q"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                className="h-auto min-w-0 flex-1 rounded-none border-0 bg-transparent px-0 py-0 text-foreground shadow-none placeholder:text-muted-foreground focus-visible:ring-0"
                placeholder={searchT("inputPlaceholder")}
              />
              <Button
                type="submit"
                variant="secondary"
                size="sm"
                className="shrink-0"
              >
                {searchT("action")}
              </Button>
            </div>
          </form>
        }
      />
      <SiteListPanel>
        <TopicListToolbar>
          <ListFilter asChild>
            <nav aria-label={searchT("sort")}>
              {(["relevance", "new", "updated"] as const).map((key) => (
                <ListFilterItem key={key} asChild>
                  <GooseLink
                    href={searchUrl(page.query, key, 1, qa)}
                    aria-current={sort === key ? "page" : undefined}
                  >
                    {searchT(key)}
                  </GooseLink>
                </ListFilterItem>
              ))}
            </nav>
          </ListFilter>
          <Button asChild size="sm" variant="outline"><GooseLink href={query.trim() ? "/members?" + new URLSearchParams({q: query.trim()}) : "/members"}><UsersRound />{searchT("findMembers")}</GooseLink></Button>
          <QuestionFilter pageUrl={searchUrl(page.query, sort, page.pagination.page, qa)} />
        </TopicListToolbar>
        {page.topics.length ? (
          <>
            <TopicTable
              topics={page.topics}
              t={topicT}
              renderDescription={(topic) => {
                const match = page.matches[topic.id];
                if (!match) return null;
                return (
                  <GooseLink
                    href={topic.url}
                    className="mt-1 block text-[13px] leading-5 text-muted-foreground hover:text-foreground"
                  >
                    <span className="mr-2 text-xs font-medium">
                      {searchT(match.postNo > 1 ? "matchedReply" : "matchedTopic", { no: match.postNo })}
                    </span>
                    <span className="line-clamp-3 break-words lg:line-clamp-2">
                      {match.excerpt.map((part, index) => part.matched ? (
                        <mark key={index} className="bg-accent text-accent-foreground font-medium">
                          {part.text}
                        </mark>
                      ) : part.text)}
                    </span>
                  </GooseLink>
                );
              }}
            />
            {page.totalPages > 1 ? (
              <footer className="flex flex-col gap-3 border-t bg-muted/50 px-4 py-3 lg:flex-row lg:items-center lg:justify-between">
                <div className="text-sm text-muted-foreground">
                  {searchT("page", {
                    page: page.pagination.page,
                    total: page.totalPages,
                  })}
                </div>
                <div className="flex items-center gap-2">
                  {page.pagination.page > 1 ? (
                    <Button asChild variant="outline" size="sm">
                      <GooseLink
                        href={searchUrl(page.query, sort, page.pagination.page - 1, qa)}
                        rel="prev"
                      >
                        {topicT("previous")}
                      </GooseLink>
                    </Button>
                  ) : null}
                  {page.pagination.hasNext ? (
                    <Button asChild variant="outline" size="sm">
                      <GooseLink href={page.pagination.nextUrl} rel="next">
                        {topicT("next")}
                      </GooseLink>
                    </Button>
                  ) : null}
                </div>
              </footer>
            ) : null}
          </>
        ) : (
          <Empty className="min-h-56 border-0">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                {hasQuery ? <UsersRound /> : <Search />}
              </EmptyMedia>
              <EmptyTitle>
                {searchT(hasQuery ? "noResultsTitle" : "startTitle")}
              </EmptyTitle>
              <EmptyDescription>
                {searchT(
                  hasQuery ? "noResultsDescription" : "startDescription",
                )}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        )}
      </SiteListPanel>
    </main>
  );
}

import { Activity } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  AnyPagePayload,
  GooseSiteApi,
  HomeProps,
  SearchPageProps,
  TopicPayload,
} from "@gooseforum/client";
import { GooseI18nProvider } from "@gooseforum/runtime/i18n";
import {
  GooseRuntimeProvider,
  type GooseRuntime,
} from "@gooseforum/runtime";
import { BrowsingPreferences } from "../src/site/settings/settings-page";
import { SearchPageView } from "../src/site/pages/search-page";
import { TopicListFooter, useTopicList } from "../src/site/topics/topic-list";
import { Calendar } from "@gooseforum/ui/components/calendar";

afterEach(() => {
  cleanup();
  localStorage.removeItem("goose:topic-list-mode");
});

describe("topic list keep-alive state", () => {
  it("uses unique search input IDs across cached page instances", () => {
    const page: SearchPageProps = {
      query: "", sort: "relevance", matches: {}, topics: [], total: 0, totalPages: 0,
      pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
    };
    render(<GooseI18nProvider locale="zh"><GooseRuntimeProvider runtime={createRuntime()}>
      <SearchPageView page={page} /><SearchPageView page={page} />
    </GooseRuntimeProvider></GooseI18nProvider>);
    const inputs = screen.getAllByRole<HTMLInputElement>("textbox");
    expect(inputs[0].id).not.toBe(inputs[1].id);
    for (const input of inputs) {
      expect(input.labels?.[0].control).toBe(input);
    }
  });

  it("keeps the calendar root DOM stable on parent updates", () => {
    const renderCalendar = (className: string) => <Calendar mode="single" month={new Date(2026, 8)} className={className} />;
    const view = render(renderCalendar("first"));
    const root = document.querySelector('[data-slot="calendar"]');
    view.rerender(renderCalendar("second"));
    expect(document.querySelector('[data-slot="calendar"]')).toBe(root);
  });
  it("does not recreate the list observer for unrelated runtime updates", () => {
    const observe = vi.fn();
    const disconnect = vi.fn();
    vi.stubGlobal("IntersectionObserver", class {
      observe = observe;
      disconnect = disconnect;
    });
    try {
      const page = topicPage([topic(1, "First")], {
        page: 1, nextPage: 2, hasNext: true, nextUrl: "/?page=2",
      });
      const runtime = createRuntime();
      const view = (value: GooseRuntime) => (
        <GooseRuntimeProvider runtime={value}><TopicListState page={page} /></GooseRuntimeProvider>
      );
      const rendered = render(view(runtime));
      const before = observe.mock.calls.length;
      expect(before).toBeGreaterThan(0);
      rendered.rerender(view({ ...runtime, isNavigating: true }));
      expect(observe).toHaveBeenCalledTimes(before);
      rendered.unmount();
    } finally {
      vi.unstubAllGlobals();
    }
  });
  it("does not automatically retry a failed waterfall load", async () => {
    let notify: IntersectionObserverCallback | undefined;
    vi.stubGlobal("IntersectionObserver", class {
      constructor(callback: IntersectionObserverCallback) {
        notify = callback;
      }
      observe() {
        notify?.([{ isIntersecting: true } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
      }
      disconnect() {}
    });
    const fetchPage = vi.fn().mockRejectedValue(new Error("temporary topic failure"));
    const page = topicPage([topic(1, "First")], {
      page: 1, nextPage: 2, hasNext: true, nextUrl: "/?page=2",
    });
    try {
      render(<GooseRuntimeProvider runtime={createRuntime(fetchPage)}><TopicListState page={page} /></GooseRuntimeProvider>);
      await waitFor(() => expect(fetchPage).toHaveBeenCalledTimes(1));
      await new Promise((resolve) => setTimeout(resolve, 50));
      expect(fetchPage).toHaveBeenCalledTimes(1);
      fireEvent.click(screen.getByRole("button", { name: "load more" }));
      await waitFor(() => expect(fetchPage).toHaveBeenCalledTimes(2));
    } finally {
      vi.unstubAllGlobals();
    }
  });
  it("labels the waterfall action as retry after a load error", () => {
    render(<TopicListFooter
      mode="waterfall"
      pagination={{ page: 1, nextPage: 2, hasNext: true, nextUrl: "/?page=2" }}
      loading={false}
      error="load failed"
      t={((key: string) => key) as any}
      onLoad={async () => {}}
    />);
    expect(screen.getByRole("button", { name: "retryLoad" })).toBeDefined();
  });
  it("preserves the category path and filters for the previous page", () => {
    render(<GooseRuntimeProvider runtime={createRuntime()}><TopicListFooter
      mode="pagination"
      pagination={{ page: 2, nextPage: 3, hasNext: true, nextUrl: "/c/Coding/1?sort=latest&page=3" }}
      loading={false}
      error=""
      pageUrl="/c/Coding/1?sort=latest&page=2"
      t={((key: string) => key) as any}
      onLoad={async () => {}}
    /></GooseRuntimeProvider>);
    expect(screen.getByRole("link", { name: /previous/i }).getAttribute("href")).toBe("/c/Coding/1?sort=latest&page=1");
  });
  it("keeps appended topics when an Activity is hidden and shown again", async () => {
    const firstPage = topicPage([topic(1, "First")], {
      page: 1,
      nextPage: 2,
      hasNext: true,
      nextUrl: "/?page=2",
    });
    const secondPage = topicPage([topic(2, "Second")], {
      page: 2,
      nextPage: 3,
      hasNext: false,
      nextUrl: "",
    });
    const runtime = createRuntime(async () => payload(secondPage, "/?page=2"));
    const view = (mode: "visible" | "hidden", page: HomeProps) => (
      <GooseRuntimeProvider runtime={runtime}>
        <Activity mode={mode}>
          <TopicListState page={page} />
        </Activity>
      </GooseRuntimeProvider>
    );
    const rendered = render(view("visible", firstPage));

    fireEvent.click(screen.getByRole("button", { name: "load more" }));
    await waitFor(() => expect(screen.getByTestId("topics").textContent).toBe("1,2"));

    rendered.rerender(view("hidden", { ...firstPage }));
    rendered.rerender(view("visible", { ...firstPage }));

    await waitFor(() => expect(screen.getByTestId("topics").textContent).toBe("1,2"));
  });

  it("drops an in-flight waterfall response after switching to pagination", async () => {
    let resolvePage!: (value: AnyPagePayload) => void;
    const firstPage = topicPage([topic(1, "First")], {
      page: 1,
      nextPage: 2,
      hasNext: true,
      nextUrl: "/?page=2",
    });
    const nextPage = topicPage([topic(2, "Second")], {
      page: 2,
      nextPage: 3,
      hasNext: false,
      nextUrl: "",
    });
    const fetchPage = vi.fn(() => new Promise<AnyPagePayload>((resolve) => { resolvePage = resolve; }));
    const runtime = createRuntime(fetchPage);
    const view = (visible: boolean) => (
      <GooseI18nProvider locale="zh">
        <GooseRuntimeProvider runtime={runtime}>
          <Activity mode={visible ? "visible" : "hidden"}>
            <TopicListState page={firstPage} />
          </Activity>
          {!visible && <BrowsingPreferences />}
        </GooseRuntimeProvider>
      </GooseI18nProvider>
    );
    const rendered = render(view(true));
    fireEvent.click(screen.getByRole("button", { name: "load more" }));
    rendered.rerender(view(false));
    fireEvent.click(screen.getByRole("radio", { name: "分页" }));
    expect(localStorage.getItem("goose:topic-list-mode")).toBe("pagination");
    rendered.rerender(view(true));
    await waitFor(() => expect(screen.getByTestId("mode").textContent).toBe("pagination"));
    resolvePage(payload(nextPage, "/?page=2"));
    await waitFor(() => expect(screen.getByTestId("topics").textContent).toBe("1"));
  });

  it("replaces a cached list when the same URL receives a fresh payload", async () => {
    const initialPage = topicPage([topic(1, "Before publish")], {
      page: 1,
      nextPage: 2,
      hasNext: false,
      nextUrl: "",
    });
    const refreshedPage = topicPage(
      [topic(2, "Published topic"), topic(1, "Before publish")],
      {
        page: 1,
        nextPage: 2,
        hasNext: false,
        nextUrl: "",
      },
    );
    const runtime = createRuntime();
    const view = (page: HomeProps) => (
      <GooseRuntimeProvider runtime={runtime}>
        <TopicListState page={page} />
      </GooseRuntimeProvider>
    );
    const rendered = render(view(initialPage));
    expect(screen.getByTestId("topics").textContent).toBe("1");

    rendered.rerender(view(refreshedPage));

    await waitFor(() =>
      expect(screen.getByTestId("topics").textContent).toBe("2,1"),
    );
  });

  it("keeps an unfinished search query when an Activity is shown again", async () => {
    const page: SearchPageProps = {
      query: "initial",
      sort: "relevance",
      matches: {},
      topics: [],
      total: 0,
      totalPages: 0,
      pagination: { page: 1, nextPage: 2, hasNext: false, nextUrl: "" },
    };
    const runtime = createRuntime();
    const view = (mode: "visible" | "hidden") => (
      <GooseI18nProvider locale="zh">
        <GooseRuntimeProvider runtime={runtime}>
          <Activity mode={mode}>
            <SearchPageView page={{ ...page }} />
          </Activity>
        </GooseRuntimeProvider>
      </GooseI18nProvider>
    );
    const rendered = render(view("visible"));
    const input = screen.getByRole("textbox");

    await userEvent.clear(input);
    await userEvent.type(input, "unfinished");
    rendered.rerender(view("hidden"));
    rendered.rerender(view("visible"));

    expect(screen.getByRole<HTMLInputElement>("textbox").value).toBe("unfinished");
  });
});

function TopicListState({ page }: { page: HomeProps }) {
  const list = useTopicList(page, "/");
  return (
    <div>
      <div ref={list.sentinel} />
      <output data-testid="topics">{list.topics.map((item) => item.id).join(",")}</output>
      <button type="button" onClick={() => void list.loadMore()}>
        load more
      </button>
      <output data-testid="mode">{list.mode}</output>
    </div>
  );
}

function createRuntime(
  fetchPage: NonNullable<GooseRuntime["fetchPage"]> = vi.fn(),
): GooseRuntime {
  return {
    api: {} as GooseSiteApi,
    currentUrl: "/",
    isNavigating: false,
    theme: "gf-light",
    locale: "zh",
    navigate: vi.fn(async () => {}),
    fetchPage,
    queueFlash: vi.fn(),
    redirect: vi.fn(),
    refresh: vi.fn(async () => {}),
    setLocale: vi.fn(),
    toggleTheme: vi.fn(),
  };
}

function payload(page: HomeProps, url: string): AnyPagePayload {
  return {
    component: "home.index",
    props: page,
    layout: {} as AnyPagePayload["layout"],
    meta: { title: "Test" },
    url,
    version: "1",
  };
}

function topicPage(
  topics: TopicPayload[],
  pagination: HomeProps["pagination"],
): HomeProps {
  return {
    sort: "latest",
    tabs: [],
    topics,
    pagination,
    announcement: { enabled: false, html: "" },
  };
}

function topic(id: number, title: string): TopicPayload {
  return {
    id,
    title,
    description: "",
    url: `/t/${id}`,
    author: { id, username: title, avatarUrl: "" },
    participants: [],
    categories: [],
    replyCount: 0,
    viewCount: 0,
    pinWeight: 0,
    processStatus: 0,
    activityText: "",
    lastUpdateTime: "2026-09-14 00:00:00",
  };
}

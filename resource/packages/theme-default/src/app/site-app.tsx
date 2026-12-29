"use client";

import {
  Activity,
  lazy,
  Suspense,
  startTransition,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { flushSync } from "react-dom";
import { NavigationProgress } from "../site/layout/navigation-progress";
import type { AnyPagePayload } from "@gooseforum/client";
import type { Locale } from "@gooseforum/client/i18n/locale";
import type { Resource } from "i18next";
import { GoosePage, isStandalonePage } from "./root";
import { AppShell } from "../site/layout/app-shell";
import { PublishDock } from "../site/editor/publish-dock";
import { categoryIconName } from "@gooseforum/ui/components/category-icon";
import { PageNavigationIcons, preloadNavigationIcons } from "@gooseforum/ui/components/navigation-icon";
import { BootstrapError, BootstrapLoading } from "@gooseforum/ui/bootstrap";
import { prepareGoosePage } from "@gooseforum/runtime/prepared-page";
import {
  GooseRuntimeProvider,
  isSiteSpaPath,
  useLatestRequest,
  commitHistory, historyIndex, listenToHistory, rememberScroll, restoreScroll,
  type AreaNavigation,
  type GooseNavigateOptions,
  type GooseRuntime,
} from "@gooseforum/runtime";
import {
  applyBrowserLocale,
  readLocalePreference,
  createThemeTransition,
  applyBrowserTheme,
  detectBrowserTheme,
  detectBrowserThemePreference,
  resolveBrowserTheme,
  saveBrowserThemePreference,
  type BrowserThemePreference,
  detectBrowserLocale,
  prepareBrowserDocument as prepareDocument,
  queueBrowserFlash,
} from "@gooseforum/runtime/browser-host";
import type { PageSource } from "@gooseforum/runtime/page-source";
import { GooseI18nProvider, prepareGooseTranslations, goosePageNamespaces } from "@gooseforum/runtime/i18n";

const Toaster = lazy(() => import("@gooseforum/ui/components/sonner").then(module => ({ default: module.Toaster })));

export function preloadPageIcons(page: AnyPagePayload) {
  if (page.layout.icons || isStandalonePage(page)) return;
  const { header, sidebar } = page.layout;
  const names = [
    ...(header || []).filter(item => item.key !== "links" && item.key !== "sponsors").map(item => item.icon),
    ...(sidebar.main || []).filter(item => item.key === sidebar.activeKey).map(item => item.icon),
    ...(sidebar.resources || []).filter(item => item.key === sidebar.activeKey).map(item => item.icon),
    ...(sidebar.groups || []).flatMap(group => group.items.map(item => item.icon)),
    ...(sidebar.categories || []).map(category => categoryIconName(category.icon)),
  ];
  if (page.component === "categories.index") {
    names.push(...page.props.categories.map(category => categoryIconName(category.icon)));
  } else if (page.component === "category.index") {
    names.push(categoryIconName(page.props.category.icon));
  }
  return preloadNavigationIcons(names);
}

export interface SiteAppProps {
  pageSource: PageSource<AnyPagePayload>;
  initialPage?: AnyPagePayload;
  navigateArea?: AreaNavigation;
  initialLocale?: Locale;
  initialTheme?: AnyPagePayload["layout"]["theme"]["current"];
  initialResources?: Resource;
  errorDescription?: string;
  onInitialContentReady?: () => void;
}

interface CachedPage {
  key: string;
  page: AnyPagePayload;
}

type ScrollAction = "preserve" | "reset" | "restore";

interface PendingScroll {
  page: AnyPagePayload;
  action: Exclude<ScrollAction, "preserve">;
  index: number;
  hash: string;
}

const keepAliveComponents = new Set([
  "home.index",
  "category.index",
  "search.index",
]);
const maxCachedPages = 10;

export function SiteApp({
  pageSource,
  navigateArea,
  initialPage,
  initialLocale,
  initialTheme,
  initialResources,
  errorDescription,
  onInitialContentReady,
}: SiteAppProps) {
  const [page, setPage] = useState<AnyPagePayload | undefined>(initialPage);
  const [cachedPages, setCachedPages] = useState<CachedPage[]>(() =>
    initialPage && keepAliveComponents.has(initialPage.component)
      ? [{ key: routeCacheKey(new URL(initialPage.url, browserHref())), page: initialPage }]
      : [],
  );
  const [error, setError] = useState<unknown>();
  const [pageLoad, setPageLoad] = useState<"navigation" | "refresh" | null>(null);
  const isNavigating = pageLoad !== null;
  const [locale, setLocaleState] = useState<Locale>(() =>
    initialLocale ?? detectBrowserLocale(),
  );
  const localeRef = useRef(locale);
  const activeComponent = useRef(initialPage?.component);
  const [localePreference, setLocalePreference] = useState(readLocalePreference);
  const beginLocaleRequest = useLatestRequest();
  const [theme, setTheme] = useState(() =>
    initialTheme ?? detectBrowserTheme(),
  );
  const themeRef = useRef(theme);
  const [themeTransition] = useState(createThemeTransition);
  useEffect(() => () => themeTransition.cancel(), [themeTransition]);
  const lastVisit = useRef(0);
  useEffect(() => {
    if (!page?.layout.viewer?.interactionMail) return;
    function visit() {
      if (document.visibilityState !== "visible" || Date.now() - lastVisit.current < 60000) return;
      lastVisit.current = Date.now();
      void pageSource.api.users.interactionVisit().catch(() => undefined);
    }
    visit();
    document.addEventListener("visibilitychange",visit);
    return () => document.removeEventListener("visibilitychange",visit);
  },[page?.url,page?.layout.viewer?.interactionMail,pageSource]);
  const [themePreference, setThemePreferenceState] = useState(detectBrowserThemePreference);
  const themePreferenceRef = useRef(themePreference);
  const activeRequest = useRef<AbortController | null>(null);
  const navigationBlocker = useRef<
    ((href: string) => boolean | Promise<boolean>) | null
  >(null);
  const cachedPageRef = useRef(new Map(cachedPages.map(entry => [entry.key, entry.page])));
  const pendingScroll = useRef<PendingScroll | null>(null);
  const activeHistoryIndex = useRef(0);
  const suppressNextPop = useRef(false);

  const rememberPage = useCallback((nextPage: AnyPagePayload) => {
    if (!keepAliveComponents.has(nextPage.component)) return;
    const key = routeCacheKey(new URL(nextPage.url, window.location.href));
    setCachedPages((current) => {
      const next = [
        ...current.filter((entry) => entry.key !== key),
        { key, page: nextPage },
      ].slice(-maxCachedPages);
      cachedPageRef.current = new Map(
        next.map((entry) => [entry.key, entry.page]),
      );
      return next;
    });
  }, []);

  const handleContentReady = useCallback((committedPage: AnyPagePayload) => {
    onInitialContentReady?.();
    const target = pendingScroll.current;
    if (!target || target.page !== committedPage) return;
    pendingScroll.current = null;
    const anchor = committedPage.component === "topic.detail" ? committedPage.props.postStream.anchorPostId : undefined;
    restoreScroll(target.action === "restore" ? target.index : undefined, target.hash, anchor);
  }, [onInitialContentReady]);

  const loadPage = useCallback(
    async (
      url: URL,
      historyAction: "push" | "replace" | "none",
      scrollAction: ScrollAction = "preserve",
      targetHistoryIndex?: number,
      onError?: GooseNavigateOptions["onError"],
    ) => {
      activeRequest.current?.abort();
      const request = new AbortController();
      activeRequest.current = request;
      setPageLoad(scrollAction === "preserve" ? "refresh" : "navigation");

      try {
        const nextPage = await pageSource.load(url, request.signal);
        if (request.signal.aborted) return;
        const nextUrl = browserUrlForPage(nextPage.url, url);
        const targetLanguage = () => initialLocale ? localeRef.current : detectBrowserLocale(
          readLocalePreference(nextUrl), nextPage.layout.site.defaultLocale,
        );
        let language = targetLanguage();
        await Promise.all([
          preloadPageIcons(nextPage),
          prepareGoosePage(nextPage.component),
          prepareGooseTranslations(language, goosePageNamespaces(nextPage.component)),
        ]);
        while (!request.signal.aborted && language !== targetLanguage()) {
          language = targetLanguage();
          await prepareGooseTranslations(language, goosePageNamespaces(nextPage.component));
        }
        if (request.signal.aborted) return;

        let nextHistoryIndex = targetHistoryIndex ?? activeHistoryIndex.current;
        if (historyAction === "push") {
          rememberScroll(activeHistoryIndex.current);
          nextHistoryIndex = commitHistory(nextUrl, "push", nextHistoryIndex);
        } else if (historyAction === "replace" || nextUrl.href !== window.location.href) {
          commitHistory(nextUrl, "replace", nextHistoryIndex);
        }
        activeHistoryIndex.current = nextHistoryIndex;

        activeComponent.current = nextPage.component;
        prepareDocument(nextPage, themeRef.current);
        setError(undefined);
        pendingScroll.current = scrollAction === "preserve"
          ? null
          : {
              page: nextPage,
              action: scrollAction,
              index: nextHistoryIndex,
              hash: url.hash,
            };
        startTransition(() => {
          localeRef.current = language;
          setLocaleState(language);
          setLocalePreference(readLocalePreference(nextUrl));
          rememberPage(nextPage);
          setPage(nextPage);
        });
      } catch (nextError) {
        if (request.signal.aborted) return;
        if (onError) onError(nextError);
        else setError(nextError);
      } finally {
        if (activeRequest.current === request) {
          activeRequest.current = null;
          setPageLoad(null);
        }
      }
    },
    [pageSource, rememberPage, initialLocale],
  );

  const navigate = useCallback(
    async (href: string, options: GooseNavigateOptions = {}) => {
      if (
        navigationBlocker.current &&
        !(await navigationBlocker.current(href))
      ) {
        return;
      }
      const url = new URL(href, window.location.href);
      activeRequest.current?.abort();
      if (navigateArea?.(url, options.replace ? "replace" : "push", activeHistoryIndex.current)) return;
      if (url.origin !== window.location.origin || !isSiteSpaPath(url.pathname)) {
        window.location.assign(url);
        return;
      }
      await loadPage(url, options.replace ? "replace" : "push", "reset", undefined, options.onError);
    },
    [loadPage, navigateArea],
  );

  const refresh = useCallback(async () => {
    await loadPage(new URL(window.location.href), "none");
  }, [loadPage]);

  const registerNavigationBlocker = useCallback(
    (blocker: (href: string) => boolean | Promise<boolean>) => {
      navigationBlocker.current = blocker;
      return () => {
        if (navigationBlocker.current === blocker)
          navigationBlocker.current = null;
      };
    },
    [],
  );

  const setLocale = useCallback(async (preference: Locale | "browser", persist = true) => {
    const nextLocale = detectBrowserLocale(preference);
    const isCurrent = beginLocaleRequest();
    try {
      let component;
      do {
        component = activeComponent.current;
        await prepareGooseTranslations(nextLocale, goosePageNamespaces(component ?? ""));
      } while (isCurrent() && component !== activeComponent.current);
      if (!isCurrent()) return;
      localeRef.current = nextLocale;
      if (persist) applyBrowserLocale(nextLocale, preference);
      setLocalePreference(preference);
      setLocaleState(nextLocale);
    } catch (reason) {
      if (isCurrent()) queueBrowserFlash(reason instanceof Error ? reason.message : String(reason), "error");
    }
  }, [beginLocaleRequest]);

  useEffect(() => {
    const update = () => {
      const preference = readLocalePreference();
      if (preference !== localePreference || detectBrowserLocale(preference) !== localeRef.current) {
        void setLocale(preference, false);
      }
    };
    if (!initialLocale) update();
    window.addEventListener("languagechange", update);
    return () => window.removeEventListener("languagechange", update);
  }, [localePreference, setLocale, initialLocale, page?.url, page?.layout.site?.defaultLocale]);

  const setThemePreference = useCallback((preference: BrowserThemePreference) => {
    saveBrowserThemePreference(preference);
    themePreferenceRef.current = preference;
    const next = resolveBrowserTheme(preference);
    const changed = next !== themeRef.current;
    // Record the intent immediately, even while the browser is capturing a snapshot.
    themeRef.current = next;
    themeTransition.apply(() => {
      // Apply first: committing "system" may flush an effect with a newer color.
      applyBrowserTheme(next, page?.layout.theme.colors, false);
      // Commit React's theme consumers in the same snapshot as the root attributes.
      flushSync(() => {
        setThemePreferenceState(preference);
        setTheme(next);
      });
    }, changed);
  }, [page?.layout.theme.colors, themeTransition]);

  const toggleTheme = useCallback(() => {
    setThemePreference(themeRef.current === "gf-dark" ? "gf-light" : "gf-dark");
  }, [setThemePreference]);

  useEffect(() => {
    if (themePreference !== "system" || !window.matchMedia) return;
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const update = () => {
      // A manual choice already owns the theme, even before its snapshot callback.
      if (themePreferenceRef.current !== "system") return;
      const next = media.matches ? "gf-dark" : "gf-light";
      if (next === themeRef.current) {
        applyBrowserTheme(next, page?.layout.theme.colors, false);
        return;
      }
      themeRef.current = next;
      // System changes apply immediately, without a full-page decorative animation.
      themeTransition.apply(() => {
        setTheme(next);
        applyBrowserTheme(next, page?.layout.theme.colors, false);
      }, false);
    };
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, [themePreference, page?.layout.theme.colors, themeTransition]);

  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);

  useEffect(() => {
    activeHistoryIndex.current = historyIndex();
    if (initialPage) prepareDocument(initialPage, themeRef.current);
    else void loadPage(new URL(window.location.href), "none");

    async function handlePopState(event: PopStateEvent) {
      if (suppressNextPop.current) {
        suppressNextPop.current = false;
        return;
      }
      const targetIndex = historyIndex(event.state);
      const previousIndex = activeHistoryIndex.current;
      const url = new URL(window.location.href);
      if (
        navigationBlocker.current &&
        !(await navigationBlocker.current(url.href))
      ) {
        const delta = previousIndex - targetIndex;
        if (delta) {
          suppressNextPop.current = true;
          window.history.go(delta);
        }
        return;
      }
      activeRequest.current?.abort();
      if (navigateArea?.(url, "pop", previousIndex)) return;
      rememberScroll(previousIndex);
      activeHistoryIndex.current = targetIndex;
      const cached = cachedPageRef.current.get(routeCacheKey(url));
      if (cached) {
        activeRequest.current = null;
        setPageLoad(null);
        setError(undefined);
        activeComponent.current = cached.component;
        prepareDocument(cached, themeRef.current);
        pendingScroll.current = {
          page: cached,
          action: "restore",
          index: targetIndex,
          hash: url.hash,
        };
        startTransition(() => {
          rememberPage(cached);
          setPage(cached);
        });
        return;
      }
      void loadPage(url, "none", "restore", targetIndex);
    }

    const handlePopStateEvent = (event: PopStateEvent) => {
      void handlePopState(event);
    };
    const stopListening = listenToHistory(handlePopStateEvent);
    return () => {
      stopListening();
      activeRequest.current?.abort();
    };
  }, [loadPage, initialPage, rememberPage, navigateArea]);

  const fetchPage = useCallback(
    (href: string, signal?: AbortSignal) =>
      pageSource.load(new URL(href, window.location.href), signal),
    [pageSource],
  );

  const runtime = useMemo<GooseRuntime>(
    () => ({
      api: pageSource.api,
      get currentUrl() {
        const { pathname, search, hash } = window.location;
        return pathname + search + hash;
      },
      isNavigating,
      theme,
      themePreference,
      setThemePreference,
      locale,
      navigate,
      registerNavigationBlocker,
      fetchPage,
      queueFlash: queueBrowserFlash,
      redirect: (href) => window.location.assign(href),
      refresh,
      setLocale,
      toggleTheme,
    }),
    [
      fetchPage,
      isNavigating,
      locale,
      navigate,
      registerNavigationBlocker,
      page?.url,
      pageSource,
      refresh,
      setLocale,
      theme,
      themePreference,
      setThemePreference,
      toggleTheme,
    ],
  );

  const activeCacheKey =
    page && keepAliveComponents.has(page.component)
      ? routeCacheKey(new URL(page.url, browserHref()))
      : "";

  const pageContent = page ? (
    <>
      {cachedPages.map((entry) => (
        <Activity
          key={entry.key}
          mode={!error && entry.key === activeCacheKey ? "visible" : "hidden"}
        >
          <PageNavigationIcons value={entry.page.layout.icons}>
            <GoosePage page={entry.page} onContentReady={handleContentReady} />
          </PageNavigationIcons>
        </Activity>
      ))}
      {error ? <BootstrapError onReady={onInitialContentReady} error={error} description={errorDescription} onRetry={() => void refresh()} retrying={isNavigating} /> : !activeCacheKey ? <GoosePage page={page} onContentReady={handleContentReady} /> : null}
    </>
  ) : null;

  return (
    <GooseI18nProvider component={page?.component} locale={locale} initialResources={initialResources}>
      <GooseRuntimeProvider runtime={runtime}>
        {pageLoad === "navigation" && <NavigationProgress />}
        {!page && error ? (
          <BootstrapError
            onReady={onInitialContentReady}
            error={error}
            description={errorDescription}
            onRetry={() => void refresh()}
            retrying={isNavigating}
          />
        ) : page ? (
          <PageNavigationIcons value={page.layout.icons}>
            <PublishDock page={page}>
              <AppShell layout={page.layout} standalone={isStandalonePage(page)}>
                {pageContent}
              </AppShell>
            </PublishDock>
          </PageNavigationIcons>
        ) : (
          <BootstrapLoading />
        )}
        <Suspense fallback={null}>
          <Toaster position="bottom-right" theme={theme === "gf-dark" ? "dark" : "light"} />
        </Suspense>
      </GooseRuntimeProvider>
    </GooseI18nProvider>
  );
}


function browserHref() {
  return typeof window === "undefined"
    ? "http://gooseforum.local/"
    : window.location.href;
}

function browserUrlForPage(pageUrl: string, requestedUrl: URL) {
  const payloadUrl = new URL(pageUrl, requestedUrl);
  const browserUrl = new URL(
    `${payloadUrl.pathname}${payloadUrl.search}`,
    window.location.origin,
  );
  browserUrl.hash = payloadUrl.hash || requestedUrl.hash;
  return browserUrl;
}

function routeCacheKey(url: URL) {
  return `${url.pathname}${url.search}`;
}

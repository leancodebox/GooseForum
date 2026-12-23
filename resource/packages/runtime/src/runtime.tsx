"use client";

import {
  createContext,
  useContext,
  type AnchorHTMLAttributes,
  type MouseEvent,
  type ReactNode,
} from "react";
import type { AnyPagePayload, GooseSiteApi } from "@gooseforum/client";
import type { ThemePayload } from "@gooseforum/client";
import type { Locale as AuthLocale } from "@gooseforum/client/i18n/locale";

export interface GooseNavigateOptions {
  replace?: boolean;
  onError?(reason: unknown): void;
}

export interface GooseRuntime {
  api: GooseSiteApi;
  currentUrl: string;
  isNavigating: boolean;
  theme: ThemePayload["current"];
  locale: AuthLocale;
  navigate(href: string, options?: GooseNavigateOptions): Promise<void>;
  registerNavigationBlocker?(
    blocker: (href: string) => boolean | Promise<boolean>,
  ): () => void;
  fetchPage?(href: string, signal?: AbortSignal): Promise<AnyPagePayload>;
  queueFlash(message: string, type?: GooseFlashType): void;
  redirect(href: string): void;
  refresh(): Promise<void>;
  setLocale(locale: AuthLocale): Promise<void>;
  themePreference?: ThemePayload["current"] | "system";
  setThemePreference?(preference: ThemePayload["current"] | "system"): void;
  toggleTheme(): void;
}

export type GooseFlashType = "success" | "info" | "warning" | "error";

const GooseRuntimeContext = createContext<GooseRuntime | null>(null);
const GooseNavigationContext = createContext<GooseRuntime["navigate"] | null>(null);
export const GooseNavigationProvider = GooseNavigationContext.Provider;
const GooseApiContext = createContext<GooseSiteApi | null>(null);
const GooseLocaleContext = createContext<AuthLocale>("zh");
const GoosePageFetcherContext = createContext<GooseRuntime["fetchPage"]>(undefined);

export function GooseRuntimeProvider({
  runtime,
  children,
}: {
  runtime: GooseRuntime;
  children: ReactNode;
}) {
  return (
    <GooseRuntimeContext.Provider value={runtime}>
      <GooseNavigationContext.Provider value={runtime.navigate}>
        <GooseApiContext.Provider value={runtime.api}>
          <GooseLocaleContext.Provider value={runtime.locale}>
            <GoosePageFetcherContext.Provider value={runtime.fetchPage}>
              {children}
            </GoosePageFetcherContext.Provider>
          </GooseLocaleContext.Provider>
        </GooseApiContext.Provider>
      </GooseNavigationContext.Provider>
    </GooseRuntimeContext.Provider>
  );
}

export function useGooseApi() {
  const api = useContext(GooseApiContext);
  if (!api) throw new Error("useGooseApi must be used inside GooseRuntimeProvider");
  return api;
}

export function useGooseLocale() {
  return useContext(GooseLocaleContext);
}

export function useGoosePageFetcher() {
  return useContext(GoosePageFetcherContext);
}

export function useGooseRuntime() {
  const runtime = useContext(GooseRuntimeContext);
  if (!runtime) {
    throw new Error("useGooseRuntime must be used inside GooseRuntimeProvider");
  }
  return runtime;
}

export interface GooseLinkProps
  extends AnchorHTMLAttributes<HTMLAnchorElement> {
  href: string;
  replace?: boolean;
}

export function GooseLink({
  href,
  replace,
  onClick,
  ...props
}: GooseLinkProps) {
  const navigate = useContext(GooseNavigationContext);
  if (!navigate) throw new Error("GooseLink must be used inside GooseRuntimeProvider");

  function handleClick(event: MouseEvent<HTMLAnchorElement>) {
    onClick?.(event);
    if (!shouldNavigateInApp(event, href)) return;

    event.preventDefault();
    void navigate!(href, { replace });
  }

  return <a {...props} href={href} onClick={handleClick} />;
}

function shouldNavigateInApp(
  event: MouseEvent<HTMLAnchorElement>,
  href: string,
) {
  if (
    event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey ||
    (event.currentTarget.target && event.currentTarget.target !== "_self") ||
    event.currentTarget.hasAttribute("download") ||
    href.startsWith("#")
  ) {
    return false;
  }

  const document = event.currentTarget.ownerDocument;
  const target = new URL(href, document.baseURI);
  return target.origin === document.location.origin && (isAdminPath(target.pathname) || isSiteSpaPath(target.pathname));
}

export function isAdminPath(pathname: string) {
  return pathname === "/admin" || pathname.startsWith("/admin/");
}

export type AreaNavigation = (url: URL, mode: "push" | "replace" | "pop", leavingIndex: number) => boolean;

export function isSiteSpaPath(pathname: string) {
  if (/^\/(terms|privacy)\/?$/.test(pathname)) return false;
  if (pathname.startsWith("/api/") || pathname.startsWith("/file/")) return false;
  if (pathname.startsWith("/oauth2/") && pathname !== "/oauth2/consent") return false;
  return !isAdminPath(pathname) &&
    pathname !== "/rss.xml" &&
    pathname !== "/sitemap.xml";
}

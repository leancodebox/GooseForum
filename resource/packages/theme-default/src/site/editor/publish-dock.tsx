import { createContext, lazy, Suspense, useContext, useEffect, useLayoutEffect, useState, type MouseEvent, type ReactNode } from "react";
import type { AnyPagePayload, PublishPageProps } from "@gooseforum/client";
import { useGooseRuntime } from "@gooseforum/runtime";
import { goosePageNamespaces, prepareGooseTranslations } from "@gooseforum/runtime/i18n";
import { Spinner } from "@gooseforum/ui/components/spinner";

const PublishPage = lazy(() => import("../pages/publish-page").then(module => ({ default: module.PublishPageView })));
const OpenPublish = createContext<((categoryId?: number) => void) | null>(null);
const ReplyVisibility = createContext<((open: boolean) => void) | null>(null);

export function usePublishLink(categoryId?: number) {
  const open = useContext(OpenPublish);
  return (event: MouseEvent<HTMLAnchorElement>) => {
    if (!open || event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    open(categoryId);
  };
}

export function useReplyVisibility(open: boolean) {
  const report = useContext(ReplyVisibility);
  useLayoutEffect(() => {
    if (!open || !report) return;
    report(true);
    return () => report(false);
  }, [open, report]);
}

type Session = { owner: number; categoryId?: number; page?: PublishPageProps };

export function PublishDock({ page, children }: { page: AnyPagePayload; children: ReactNode }) {
  const { fetchPage, navigate, locale } = useGooseRuntime();
  const [session, setSession] = useState<Session>();
  const [minimized, setMinimized] = useState(false);
  const [replyOpen, setReplyOpen] = useState(false);
  const viewer = page.layout.viewer;
  // The standalone form owns its own draft writer.
  if (session && (session.owner !== viewer.id || page.component === "publish.index")) {
    setSession(undefined);
  }

  useEffect(() => {
    if (!session || !fetchPage) return;
    const controller = new AbortController();
    const { signal } = controller;
    const translations = prepareGooseTranslations(locale, goosePageNamespaces("publish.index"));
    if (session.page) {
      void translations.catch(() => undefined);
      return;
    }
    function fallback() {
      if (signal.aborted) return;
      setSession(undefined);
      void navigate("/publish");
    }
    void Promise.all([fetchPage("/publish", signal), translations]).then(([result]) => {
      if (signal.aborted) return;
      if (result.component !== "publish.index" || result.props.isEditing || result.layout.viewer.id !== session.owner) {
        fallback();
        return;
      }
      const { categories, topic } = result.props;
      const current = categories.find(category => category.id === session.categoryId && category.canCreate);
      const props = current ? { ...result.props, topic: { ...topic, categoryIds: [current.id] } } : result.props;
      setSession({ ...session, page: props });
    }, fallback);
    return () => controller.abort();
  }, [session, fetchPage, navigate, locale]);

  function open(categoryId?: number) {
    setSession(current => current ?? { owner: viewer.id, categoryId });
    setMinimized(false);
  }

  const loading = <div className="fixed inset-x-0 bottom-5 z-40 mx-auto w-fit rounded-full border bg-background p-3 shadow"><Spinner /></div>;
  return (
    <OpenPublish.Provider value={fetchPage && viewer.isAuthenticated ? open : null}>
      <ReplyVisibility.Provider value={setReplyOpen}>{children}</ReplyVisibility.Provider>
      {session && (session.page ? (
        <Suspense fallback={loading}>
          <PublishPage
            page={session.page}
            layout={page.layout}
            dock={{
              hidden: replyOpen,
              minimized,
              onMinimize: () => setMinimized(value => !value),
              onClose: () => setSession(undefined),
            }}
          />
        </Suspense>
      ) : loading)}
    </OpenPublish.Provider>
  );
}

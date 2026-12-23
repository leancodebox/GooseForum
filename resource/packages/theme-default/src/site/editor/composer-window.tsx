import { avatarInitial } from "@gooseforum/ui/lib/avatar-initial";
import { Maximize2, Minimize2, Minus, X } from "lucide-react";
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { ViewerPayload } from "@gooseforum/client";
import {
  Avatar,
  AvatarFallback,
  AvatarImage,
} from "@gooseforum/ui/components/avatar";
import { Button } from "@gooseforum/ui/components/button";
import { cn } from "@gooseforum/ui/lib/utils";

function ComposerSurface({ present, className, children, keepMounted }: {
  present: boolean;
  keepMounted?: boolean;
  className: string;
  children: ReactNode;
}) {
  const [retained, setRetained] = useState(present);
  const surface = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const node = surface.current;
    if (!node) return;
    if (present) setRetained(true);
    const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)");
    if (reduced?.matches || typeof node.animate !== "function") {
      if (!present) setRetained(false);
      return;
    }
    let disposed = false;
    const animation = node.animate(
      [
        { opacity: 0, transform: "translateY(16px)" },
        { opacity: 1, transform: "translateY(0)" },
      ],
      {
        duration: present ? 220 : 140,
        direction: present ? "normal" : "reverse",
        easing: "cubic-bezier(0.22, 1, 0.36, 1)",
        fill: "both",
      },
    );
    const finish = () => {
      if (disposed) return;
      disposed = true;
      animation.cancel();
      if (!present) setRetained(false);
    };
    void animation.finished.then(finish, finish);
    const onReduce = () => { if (reduced?.matches) finish(); };
    reduced?.addEventListener("change", onReduce);
    return () => {
      disposed = true;
      animation.cancel();
      reduced?.removeEventListener("change", onReduce);
    };
  }, [present]);
  if (!present && !retained && !keepMounted) return null;
  return (
    <div
      ref={surface}
      inert={!present}
      aria-hidden={!present || undefined}
      data-state={present ? "open" : "closed"}
      className={cn("goose-composer-surface", className, !present && !retained && "hidden")}
    >
      {children}
    </div>
  );
}

export function ComposerWindow({
  open, minimized, expanded, viewer, title, subtitle, draftPanel, busy,
  onClose, onMinimize, onExpand, children, publishing = false, heading, mobileAction,
}: {
  open: boolean;
  minimized: boolean;
  expanded: boolean;
  viewer: ViewerPayload;
  title: string;
  subtitle?: string;
  draftPanel?: ReactNode;
  busy: boolean;
  onClose(): void;
  onMinimize(): void;
  onExpand(): void;
  children: ReactNode;
  publishing?: boolean;
  heading?: ReactNode;
  mobileAction?: ReactNode;
}) {
  const { t } = useTranslation("site.publish");
  const close = t("close", { ns: "site.topic" });
  const restore = t("restoreWindow");
  const resize = expanded ? restore : t("maximize");
  const panel = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const viewport = window.visualViewport;
    const node = panel.current;
    if (!viewport || !node || !open || minimized) return;
    // Mobile keyboards can shrink only the visual viewport, leaving 100dvh unchanged.
    const fit = () => {
      const inset = window.innerHeight - viewport.offsetTop - viewport.height;
      const keyboard = viewport.scale === 1 && window.innerHeight - viewport.height > 100;
      node.style.marginBottom = keyboard ? Math.max(0, inset) + "px" : "";
      node.style.maxHeight = keyboard ? viewport.height + "px" : "";
    };
    fit();
    viewport.addEventListener("resize", fit);
    viewport.addEventListener("scroll", fit);
    return () => {
      viewport.removeEventListener("resize", fit);
      viewport.removeEventListener("scroll", fit);
      node.style.marginBottom = node.style.maxHeight = "";
    };
  }, [open, minimized]);
  return (
    <>
      <ComposerSurface present={open && minimized} className="pointer-events-none fixed inset-x-0 bottom-3 z-40 flex justify-center px-3">
        <div className="pointer-events-auto flex w-full max-w-lg items-center gap-3 rounded-xl border bg-background p-2 shadow-xl">
          <Avatar className="size-8">
            <AvatarImage src={viewer.avatarUrl} />
            <AvatarFallback userId={viewer.id}>
              {avatarInitial(viewer.nickname, viewer.username)}
            </AvatarFallback>
          </Avatar>
          <button
            type="button"
            className="min-w-0 flex-1 text-left"
            onClick={onMinimize}
          >
            <span className="block truncate text-sm font-semibold">
              {title}
            </span>
            <span className="block truncate text-xs text-muted-foreground">
              {subtitle}
            </span>
          </button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={restore}
            title={restore}
            onClick={onMinimize}
          >
            <Maximize2 />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={close} title={close}
            disabled={busy}
            onClick={onClose}
          >
            <X />
          </Button>
        </div>
      </ComposerSurface>
      <ComposerSurface keepMounted={publishing} present={open && !minimized} className="pointer-events-none fixed inset-x-0 bottom-0 z-40 flex justify-center px-0 sm:px-8">
        <section
          ref={panel}
          className={cn(
            "pointer-events-auto flex w-full max-w-4xl flex-col overflow-hidden rounded-t-xl border bg-background shadow-2xl",
            expanded ? "h-[calc(100dvh-1rem)]" : publishing ? "h-[min(38rem,80dvh)]" : "h-[min(31rem,70dvh)]",
            publishing && "max-sm:h-dvh max-sm:rounded-none",
          )}
          aria-label={title}
        >
          <header className="flex shrink-0 items-center gap-1 border-b px-2 py-2 sm:gap-2 sm:px-5">
            <Avatar className={cn("size-8", publishing && "max-sm:hidden")}>
              <AvatarImage src={viewer.avatarUrl} />
              <AvatarFallback userId={viewer.id}>
                {avatarInitial(viewer.nickname, viewer.username)}
              </AvatarFallback>
            </Avatar>
            <div className="min-w-0 flex-1">
              {heading ?? <>
                <h2 className="truncate text-sm font-semibold">{title}</h2>
                {subtitle && <p className="truncate text-xs text-muted-foreground">{subtitle}</p>}
              </>}
            </div>
            {draftPanel}
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("minimize")}
              title={t("minimize")}
              disabled={busy}
              onClick={onMinimize}
            >
              <Minus />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              className={publishing ? "max-sm:hidden" : undefined}
              aria-label={resize}
              title={resize}
              onClick={onExpand}
            >
              {expanded ? <Minimize2 /> : <Maximize2 />}
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              className={publishing ? "max-sm:order-first" : undefined}
              aria-label={close} title={close}
              disabled={busy}
              onClick={onClose}
            >
              <X />
            </Button>
            {mobileAction}
          </header>
          {children}
        </section>
      </ComposerSurface>
    </>
  );
}

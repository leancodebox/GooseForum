import { lazy, Suspense, useEffect, useId, useMemo, useState } from "react";
import type { HomeProps } from "@gooseforum/client";
import { Bell, ChevronDown, ImageIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@gooseforum/ui/components/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@gooseforum/ui/components/collapsible";
import { useAnnouncementDisclosure } from "../pages/use-announcement-disclosure";
const RenderedContent = lazy(() => import("./rendered-content").then(module => ({ default: module.RenderedContent })));

const readKey = "goose:announcement:last-read-published-at";

function isUnread(publishedAt?: number | string) {
  const time = typeof publishedAt === "number" ? publishedAt : Date.parse((publishedAt || "").replace(" ", "T"));
  const age = Date.now() - time;
  if (!Number.isFinite(time) || age < 0 || age > 604800000) return false;
  try {
    const saved = localStorage.getItem(readKey);
    if (!saved) return true;
    if (typeof publishedAt === "number") {
      const readTime = /^\d+$/.test(saved) ? Number(saved) : Date.parse(saved.replace(" ", "T"));
      return !Number.isFinite(readTime) || readTime < time;
    }
    // Compatibility with payloads and read markers from earlier versions.
    return /^\d+$/.test(saved) ? Number(saved) < time : saved !== publishedAt;
  } catch { return true; }
}

function announcementPreview(html: string, title: string) {
  // An inert template keeps images and embeds from loading in the collapsed bar.
  const template = document.createElement("template");
  template.innerHTML = html;
  const root = template.content;
  root.querySelectorAll("script,style,template,[hidden]").forEach(node => node.remove());
  root.querySelectorAll("p,br,li,blockquote,div,h1,h2,h3,h4,h5,h6,td,th,pre").forEach(node => node.after(" "));
  const body = root.textContent?.replace(/\s+/g, " ").trim() || "";
  const image = root.querySelector("img");
  const text = body || image?.alt.trim() || "";
  const rest = text.slice(title.length);
  const summary = title && text.startsWith(title) && (!rest || /^[\s:：·-]/.test(rest))
    ? rest.replace(/^[\s:：·-]+/, "")
    : text;
  return { summary, imageOnly: !!image && !body };
}

export function AnnouncementPanel({ announcement }: { announcement: HomeProps["announcement"] }) {
  const { t } = useTranslation("site.home");
  const items = useMemo(() => announcement.items ?? (announcement.html.trim()
    ? [{ id: "legacy", title: "", html: announcement.html }] : []), [announcement.items, announcement.html]);
  const version = `${announcement.enabled}:${announcement.publishedAt || ""}`;
  const multiple = items.length > 1;
  const disclosure = useAnnouncementDisclosure(version, !multiple);
  const [selection, setSelection] = useState({ version, index: 0, manual: false, animate: false });
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const previewId = useId();
  const [read, setRead] = useState(() => ({ version, unread: isUnread(announcement.publishedAt) }));
  if (selection.version !== version) setSelection({ version, index: 0, manual: false, animate: false });
  if (read.version !== version) setRead({ version, unread: isUnread(announcement.publishedAt) });
  const index = Math.min(selection.index, Math.max(0, items.length - 1));
  const active = items[index];
  const folded = multiple && !disclosure.open;
  const previews = useMemo(() => multiple && announcement.enabled
    ? items.map(item => announcementPreview(item.html, item.title.trim()))
    : [], [items, multiple, announcement.enabled]);
  const preview = previews[index];
  const rotate = announcement.enabled && folded && !selection.manual && !hovered && !focused;
  useEffect(() => {
    if (!rotate) return;
    const motion = window.matchMedia?.("(prefers-reduced-motion: reduce)");
    let timer: number | undefined;
    function sync() {
      window.clearInterval(timer);
      if (document.visibilityState !== "visible" || motion?.matches) return;
      timer = window.setInterval(() => {
        setSelection(previous => ({ version, index: (previous.index + 1) % items.length, manual: false, animate: true }));
      }, 6000);
    }
    sync();
    document.addEventListener("visibilitychange", sync);
    motion?.addEventListener("change", sync);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", sync);
      motion?.removeEventListener("change", sync);
    };
  }, [rotate, items.length, version]);
  if (!announcement.enabled || !active) return null;
  function select(next: number) { setSelection({ version, index: next, manual: true, animate: false }); }
  function markRead() {
    setFocused(false);
    setRead({ version, unread: false });
    if (announcement.publishedAt) {
      try { localStorage.setItem(readKey, String(announcement.publishedAt)); } catch {}
    }
  }
  return <aside aria-label={t("announcement")}
    onPointerEnter={event => { if (event.pointerType !== "touch") setHovered(true); }}
    onPointerLeave={() => setHovered(false)}
    onFocus={() => setFocused(true)}
    onBlur={() => setFocused(false)}
    onClickCapture={event => { if (event.detail > 0) setFocused(false); }}
    className="goose-announcement mb-0 rounded-none border-y border-l-2 border-transparent px-3 py-1 lg:mb-3 lg:rounded-xl lg:border lg:border-l-2 lg:px-4 lg:py-1.5">
    <Collapsible open={disclosure.open} onOpenChange={disclosure.setOpen}>
      <div className="relative flex items-center gap-2 lg:gap-2.5">
        {read.unread ? <Button variant="ghost" size="icon-sm" className="-mx-1 shrink-0 text-primary hover:bg-primary/10 hover:text-primary"
          title={t("markRead")} aria-label={t("markRead")} onClick={markRead}><Bell className="announcement-unread-bell size-4" /></Button>
          : <span className="-mx-1 flex size-7 shrink-0 items-center justify-center text-primary"><Bell aria-hidden="true" className="size-4" /></span>}
        <CollapsibleTrigger asChild>
          <button type="button" className={`flex min-w-0 flex-1 items-center gap-2 rounded-sm py-1 text-left text-sm focus-visible:outline-2 focus-visible:outline-ring ${multiple && disclosure.open ? "" : "pr-6"}`}
            aria-describedby={folded ? previewId : undefined}
            aria-label={disclosure.open ? t("collapseAnnouncement") : t("expandAnnouncement")}>
            <span className="shrink-0 font-medium">{t("announcement")}</span>
            {folded ? <>
              <span id={previewId} className="h-5 min-w-0 flex-1 overflow-hidden">
                <span key={active.id} className="block truncate text-sm leading-5 text-muted-foreground"
                  data-rotate={selection.animate || undefined}>
                  {active.title && <span className="font-medium text-foreground">{active.title}</span>}
                  {active.title && preview.summary && " · "}
                  {preview.imageOnly && !active.title && <ImageIcon aria-hidden className="mr-1 inline size-3.5 align-middle" />}
                  {preview.summary || (!active.title && t(preview.imageOnly ? "imageAnnouncement" : "expandAnnouncement"))}
                </span>
              </span>
              <span className="shrink-0 text-right text-xs tabular-nums text-muted-foreground"
                style={{ minWidth: `${String(items.length).length * 2 + 1}ch` }}>{index + 1}/{items.length}</span>
            </> : active.title ? <span className="truncate text-xs text-muted-foreground">{active.title}</span> : null}
            <ChevronDown className={`absolute right-0 top-1/2 size-4 -translate-y-1/2 ${disclosure.animate ? "transition-transform duration-180 motion-reduce:transition-none" : ""}`}
              style={{ transform: disclosure.open ? "rotate(180deg)" : undefined }} />
          </button>
        </CollapsibleTrigger>
        {multiple && disclosure.open ? <div className="mr-6 flex max-w-24 shrink-0 gap-0.5 overflow-x-auto sm:max-w-40" aria-label={t("announcementSelect")}>
            {items.map((item, i) => <button type="button" key={item.id} aria-label={t("announcementItem", { index: i + 1, title: item.title || t("announcement") })}
              aria-pressed={i === index} onClick={() => select(i)} className="flex size-6 shrink-0 items-center justify-center rounded-sm focus-visible:outline-2 focus-visible:outline-ring">
              <span className={`h-1.5 rounded-full ${i === index ? "w-4 bg-primary" : "w-1.5 bg-muted-foreground/40"}`} />
            </button>)}
          </div> : null}
      </div>
      <CollapsibleContent className="goose-announcement-content overflow-hidden" data-animate={disclosure.animate ? "true" : undefined}
        onAnimationEnd={event => { if (event.target === event.currentTarget) disclosure.finishAnimation(); }}>
        <div key={active.id}>
          <Suspense fallback={<div data-content-variant="announcement" className="typeset gf-prose typeset-announcement gf-prose-announcement min-w-0 pt-1" dangerouslySetInnerHTML={{ __html: active.html }} />}>
            <RenderedContent html={active.html} variant="announcement" className="min-w-0 pt-1" />
          </Suspense>
        </div>
      </CollapsibleContent>
    </Collapsible>
  </aside>;
}

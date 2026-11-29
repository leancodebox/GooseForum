import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ImageIcon, Maximize2, ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { cn } from "@gooseforum/ui/lib/utils";
import { enhanceContentTables } from "./content-tables";
import { enhanceCodeBlocks } from "./enhance-code-blocks";
import { readImageMetadata } from "./image-metadata";
import { watchMermaidTheme } from "./mermaid-theme";
import { renderMermaid } from "./render-mermaid";
import { enhanceMath } from "./render-math";

const ImagePreviewDialog = lazy(() => import("./image-preview-dialog"));

type MermaidLabels = { diagram: string; code: string };

export function RenderedContent({
  html,
  className,
  variant = "post",
  previewImages = false,
  copyCode = false,
  mermaidLabels,
}: {
  html: string;
  className?: string;
  variant?: "post" | "announcement";
  previewImages?: boolean;
  copyCode?: boolean;
  mermaidLabels?: MermaidLabels;
}) {
  const { t } = useTranslation("site.topic");
  const diagramLabel = mermaidLabels?.diagram;
  const codeLabel = mermaidLabels?.code;
  const [lightbox, setLightbox] = useState<{ images: Array<{ src: string; alt: string }>; index: number } | null>(null);
  const root = useRef<HTMLDivElement>(null);
  const [galleries, setGalleries] = useState<Array<{ gallery: HTMLElement; target: HTMLElement }>>([]);
  const [images, setImages] = useState<Array<{ image: HTMLImageElement; target: HTMLElement }>>([]);
  useEffect(() => {
    if (root.current) return enhanceContentTables(root.current);
  }, [html, variant]);
  useEffect(() => {
    if (root.current) return enhanceCodeBlocks(root.current);
  }, [html, variant]);
  useEffect(() => {
    if (!copyCode || !root.current) return;
    const controls = Array.from(root.current.querySelectorAll("pre > code"), code => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "gf-code-copy not-typeset";
      button.textContent = t("copyCode");
      button.setAttribute("aria-live", "polite");
      const overlay = document.createElement("span");
      overlay.className = "gf-code-copy-overlay";
      overlay.append(button);
      code.before(overlay);
      let timer: ReturnType<typeof setTimeout>;
      button.onclick = async () => {
        try {
          await navigator.clipboard.writeText(code.textContent ?? "");
          button.textContent = t("codeCopied");
        } catch {
          button.textContent = t("codeCopyFailed");
        }
        if (!button.isConnected) return;
        clearTimeout(timer);
        timer = setTimeout(() => { button.textContent = t("copyCode"); }, 2400);
      };
      return () => {
        clearTimeout(timer);
        overlay.remove();
      };
    });
    return () => controls.forEach(remove => remove());
  }, [copyCode, html, variant, t]);
  useEffect(() => {
    if (root.current) enhanceMath(root.current);
  }, [html, variant]);
  useEffect(() => {
    if (!root.current) return;
    return enhanceMermaid(root.current, diagramLabel && codeLabel ? { diagram: diagramLabel, code: codeLabel } : undefined);
  }, [html, variant, diagramLabel, codeLabel]);
  useEffect(() => {
    if (!root.current || variant !== "post") {
      setImages([]);
      return;
    }
    setImages(Array.from(root.current.querySelectorAll("img")).flatMap((image) => {
      const existing = image.closest<HTMLElement>(".gf-content-image");
      const existingTarget = existing?.querySelector<HTMLElement>(".gf-content-image-overlay");
      if (existingTarget) return [{ image, target: existingTarget }];
      const link = image.closest("a");
      if (link && (link.textContent?.trim() || link.querySelectorAll("img").length !== 1 || !root.current?.contains(link))) return [];
      const wrapper = document.createElement("span");
      wrapper.className = "gf-content-image";
      const content = link || image;
      content.before(wrapper);
      wrapper.append(content);
      const target = document.createElement("span");
      target.className = "gf-content-image-overlay not-typeset";
      wrapper.append(target);
      return [{ image, target }];
    }));
  }, [html, variant]);
  useEffect(() => {
    if (!root.current) return;
    const entries = Array.from(root.current.querySelectorAll<HTMLElement>('[data-gallery="carousel"]')).map((gallery) => {
      const target = document.createElement("div");
      target.className = "not-typeset";
      gallery.after(target);
      return { gallery, target };
    });
    setGalleries(entries);
    return () => entries.forEach(({ target }) => target.remove());
  }, [html, variant]);
  return (
    <>
      <div
        key={variant}
        ref={root}
        data-content-variant={variant}
        onClick={previewImages ? (event) => {
          if (!(event.target instanceof HTMLImageElement) || !root.current) return;
          event.preventDefault();
          event.stopPropagation();
          const elements = Array.from(root.current.querySelectorAll("img"));
          const index = elements.indexOf(event.target);
          if (index >= 0) setLightbox({ images: elements.map(image => ({ src: image.currentSrc || image.src, alt: image.alt })), index });
        } : undefined}
        className={cn(
          "typeset gf-prose",
          variant === "announcement"
            ? "typeset-announcement gf-prose-announcement"
            : "typeset-forum gf-prose-post",
          className,
        )}
        dangerouslySetInnerHTML={{ __html: html }}
      />
      {previewImages && lightbox ? <Suspense fallback={null}>
        <ImagePreviewDialog images={lightbox.images} index={lightbox.index}
          onIndexChange={index => setLightbox(current => current ? { ...current, index } : null)}
          onClose={() => setLightbox(null)} />
      </Suspense> : null}
      {galleries.map(({ gallery, target }, index) => createPortal(<GalleryControls gallery={gallery} />, target, `gallery-${index}`))}
      {images.map(({ image, target }, index) => createPortal(<ImageInfo image={image} />, target, String(index)))}
    </>
  );
}

function GalleryControls({ gallery }: { gallery: HTMLElement }) {
  const { t } = useTranslation("site.topic");
  const [index, setIndex] = useState(0);
  const items = Array.from(gallery.children) as HTMLElement[];
  useEffect(() => {
    const update = () => {
      // Each carousel slide has width: 100%, so its index needs no per-item
      // layout reads during touch scrolling.
      setIndex(Math.max(0, Math.min(gallery.children.length - 1, Math.round(gallery.scrollLeft / (gallery.clientWidth || 1)))));
    };
    update();
    gallery.addEventListener("scroll", update, { passive: true });
    return () => gallery.removeEventListener("scroll", update);
  }, [gallery]);
  const move = (next: number) => {
    const item = items[next];
    if (item) gallery.scrollBy({ left: item.getBoundingClientRect().left - gallery.getBoundingClientRect().left, behavior: "auto" });
  };
  if (items.length < 2) return null;
  return <div className="flex items-center justify-center gap-3 py-1 text-sm text-muted-foreground">
    <button type="button" className="rounded-md p-2 hover:bg-muted disabled:opacity-40" aria-label={t("previousImage")} disabled={index === 0} onClick={() => move(index - 1)}><ChevronLeft className="size-4" /></button>
    <span className="tabular-nums" aria-live="polite">{index + 1} / {items.length}</span>
    <button type="button" className="rounded-md p-2 hover:bg-muted disabled:opacity-40" aria-label={t("nextImage")} disabled={index === items.length - 1} onClick={() => move(index + 1)}><ChevronRight className="size-4" /></button>
  </div>;
}

function ImageInfo({ image }: { image: HTMLImageElement }) {
  const { t } = useTranslation("site.topic");
  const [info, setInfo] = useState(() => readImageMetadata(image));
  useEffect(() => {
    const update = () => setInfo(readImageMetadata(image));
    update();
    image.addEventListener("load", update);
    return () => image.removeEventListener("load", update);
  }, [image]);
  return (
    <button
      type="button"
      className="gf-content-image-info"
      aria-label={t("imageViewer")}
      title={t("imageViewer")}
      onClick={(event) => {
        event.stopPropagation();
        image.click();
      }}
    >
      <ImageIcon className="size-4 shrink-0" aria-hidden="true" />
      <span className="min-w-0 flex-1 truncate text-left" title={info.name}>{info.name || image.alt || t("imageViewer")}</span>
      <span className="shrink-0 text-white/75 tabular-nums">{[info.dimensions, info.size].filter(Boolean).join(" · ")}</span>
      <Maximize2 className="size-4 shrink-0" aria-hidden="true" />
    </button>
  );
}

function mountMermaidViews(source: HTMLElement, diagram: HTMLElement, labels: MermaidLabels) {
  const wrapper = document.createElement("div");
  wrapper.className = "mermaid-topic-block";
  const toolbar = document.createElement("div");
  toolbar.className = "mermaid-topic-toolbar not-typeset";

  const diagramButton = document.createElement("button");
  const codeButton = document.createElement("button");
  diagramButton.type = codeButton.type = "button";
  diagramButton.textContent = labels.diagram;
  codeButton.textContent = labels.code;
  function showCode(selected: boolean) {
    source.hidden = !selected;
    diagram.hidden = selected;
    diagramButton.setAttribute("aria-pressed", String(!selected));
    codeButton.setAttribute("aria-pressed", String(selected));
  }
  diagramButton.addEventListener("click", () => showCode(false));
  codeButton.addEventListener("click", () => showCode(true));
  showCode(false);
  toolbar.append(diagramButton, codeButton);
  source.replaceWith(wrapper);
  wrapper.append(toolbar, diagram, source);
  return wrapper;
}

function enhanceMermaid(root: HTMLElement, labels?: MermaidLabels) {
  const blocks = Array.from(root.querySelectorAll<HTMLElement>("pre > code.language-mermaid"));
  if (!blocks.length) return;

  let revision = 0;
  const renderBlocks = blocks.map(block => {
    const pre = block.parentElement!;
    const source = block.textContent || "";
    const diagram = document.createElement("div");
    diagram.className = "gf-content-diagram gf-content-diagram-mermaid";
    diagram.dataset.gfEnhanced = "mermaid";
    let display = diagram;
    const isMounted = () => root.contains(display);
    const render = async (current: number) => {
      if (!root.contains(pre) && !isMounted()) return;
      try {
        const { svg, bindFunctions } = await renderMermaid(source);
        if (current !== revision || (!root.contains(pre) && !isMounted())) return;
        diagram.innerHTML = svg;
        bindFunctions?.(diagram);
        if (isMounted()) return;
        delete pre.dataset.gfEnhancement;
        if (labels) display = mountMermaidViews(pre, diagram, labels);
        else pre.replaceWith(diagram);
      } catch (error) {
        if (current !== revision || isMounted() || !root.contains(pre)) return;
        pre.dataset.gfEnhancement = "mermaid-error";
        console.warn("Unable to render Mermaid diagram; preserving its source code.", error);
      }
    };
    return {
      render,
      restore() {
        if (!isMounted()) return;
        pre.hidden = false;
        display.replaceWith(pre);
      },
    };
  });
  const render = async () => {
    const current = ++revision;
    for (const block of renderBlocks) {
      if (current !== revision) return;
      await block.render(current);
    }
  };
  void render();
  const stopWatching = watchMermaidTheme(() => { void render(); });
  return () => {
    revision++;
    stopWatching();
    renderBlocks.forEach(block => block.restore());
  };
}

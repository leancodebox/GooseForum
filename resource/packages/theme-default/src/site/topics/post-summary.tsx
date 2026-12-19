import { useEffect, useMemo, useState } from "react";
import { Sparkles } from "lucide-react";

function prefersReducedMotion() {
  return (
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}

function splitGraphemes(value: string) {
  const Segmenter = typeof Intl !== "undefined" ? Intl.Segmenter : undefined;
  if (Segmenter) {
    const segmenter = new Segmenter(undefined, { granularity: "grapheme" });
    return Array.from(segmenter.segment(value), (part) => part.segment);
  }
  return Array.from(value);
}

/**
 * AI summaries arrive complete from the server. Reveal them with a typewriter
 * effect while keeping the final height reserved so the topic never shifts
 * while the text is appearing. Reduced-motion readers get the full text at once.
 */
export function PostSummary({ summary, label }: { summary: string; label: string }) {
  const parts = useMemo(() => splitGraphemes(summary), [summary]);
  const [visible, setVisible] = useState(() => (prefersReducedMotion() ? summary : ""));
  const [typing, setTyping] = useState(() => !prefersReducedMotion());

  useEffect(() => {
    if (prefersReducedMotion()) {
      setVisible(summary);
      setTyping(false);
      return;
    }

    setVisible("");
    setTyping(true);
    let index = 0;
    let timer: number | undefined;
    const delay = Math.max(7, Math.min(22, Math.round(1400 / Math.max(1, parts.length))));

    const tick = () => {
      index += 1;
      setVisible(parts.slice(0, index).join(""));
      if (index < parts.length) {
        timer = window.setTimeout(tick, delay);
      } else {
        setTyping(false);
      }
    };

    timer = window.setTimeout(tick, 260);
    return () => {
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [parts, summary]);

  return (
    <aside
      data-slot="post-summary"
      data-typing={typing ? "true" : undefined}
      aria-busy={typing || undefined}
      className="mb-3 rounded-lg border border-l-2 border-l-primary bg-muted/40 px-3 py-2.5"
    >
      <div className="mb-1 flex items-center gap-1.5 text-xs font-semibold text-muted-foreground">
        <Sparkles className="size-3.5 text-primary" aria-hidden="true" />
        <span>{label}</span>
      </div>
      <p className="relative whitespace-pre-wrap break-words text-sm leading-6 text-foreground/90">
        <span className="invisible whitespace-pre-wrap break-words" aria-hidden="true">
          {summary}
        </span>
        <span
          data-slot="post-summary-typed"
          className="absolute inset-0 whitespace-pre-wrap break-words"
          aria-hidden="true"
        >
          {visible}
          {typing ? (
            <span
              data-slot="post-summary-cursor"
              className="ml-0.5 inline-block h-4 w-1 animate-pulse bg-primary align-[-2px]"
            />
          ) : null}
        </span>
        <span className="sr-only">{summary}</span>
      </p>
    </aside>
  );
}

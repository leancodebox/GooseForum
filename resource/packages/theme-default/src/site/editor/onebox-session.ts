import { analyzeVisualMarkdown } from "@gooseforum/markdown";

export type OneboxEditBase = {
  postId?: number;
  content: string;
  oneboxHtml?: string;
};

// Keep only server-rendered links in memory. Never copy the surrounding post
// into the editor or persist preview HTML in local drafts.
export function oneboxSession(original: string, html: string, version: 0 | 1) {
  const previous = new Set(analyzeVisualMarkdown(original, version).oneboxKey.split("\n"));
  const entries = new Map<string, string>();
  let limit = 10;

  function remember(markup: string) {
    if (!markup) return;
    const template = document.createElement("template");
    template.innerHTML = markup;
    for (const anchor of template.content.querySelectorAll<HTMLAnchorElement>("a.onebox, a.onebox-inline")) {
      const source = anchor.dataset.oneboxSource || anchor.parentElement?.dataset.oneboxSource;
      if (!source) continue;
      const url = source;
      const wrap = document.createElement("p");
      wrap.dataset.oneboxSource = source;
      wrap.appendChild(anchor);
      const card = anchor.classList.contains("onebox");
      limit = Number(anchor.dataset.oneboxLimit) || limit;
      entries.set((card ? "card:" : "inline:") + url, wrap.outerHTML);
      if (card && anchor.dataset.oneboxInline === "1") {
        anchor.textContent = anchor.querySelector(".onebox-title")?.textContent || source;
        anchor.classList.replace("onebox", "onebox-inline");
        entries.set("inline:" + url, wrap.outerHTML);
      }
    }
    while (entries.size > 64) entries.delete(entries.keys().next().value!);
  }

  remember(html);
  return {
    remember,
    lookup(key: string) {
      const seen = new Set<string>();
      let missing = false;
      const cards: string[] = [];
      for (const item of key.split("\n")) {
        if (!item || cards.length >= limit) break;
        const url = item.slice(item.indexOf(":") + 1);
        if (seen.has(url)) continue;
        const cached = entries.get(item);
        if (cached) {
          cards.push(cached);
          seen.add(url);
        } else if (!previous.has(item) && !(item.startsWith("inline:") && previous.has("card:" + url))) {
          missing = true;
        }
      }
      return { missing, html: cards.join("") };
    },
  };
}

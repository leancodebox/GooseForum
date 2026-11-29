import type { CodeBlockHighlighter, CodeToken } from "./code-block-highlighting";
import { loadCodeHighlight } from "./enhance-code-blocks";

export const editorCodeHighlighter: CodeBlockHighlighter = (source, language) => loadCodeHighlight(source, language)?.then(html => {
  const template = document.createElement("template");
  template.innerHTML = html;
  if (template.content.textContent !== source) return [];
  const walker = document.createTreeWalker(template.content, NodeFilter.SHOW_TEXT);
  const tokens: CodeToken[] = [];
  let from = 0;
  for (let text = walker.nextNode(); text; text = walker.nextNode()) {
    const to = from + (text.nodeValue?.length ?? 0);
    const classes = new Set<string>();
    for (let parent = text.parentElement; parent; parent = parent.parentElement) {
      for (const className of parent.classList) classes.add(className);
    }
    if (to > from && classes.size) tokens.push({ from, to, className: [...classes].join(" ") });
    from = to;
  }
  return tokens;
});

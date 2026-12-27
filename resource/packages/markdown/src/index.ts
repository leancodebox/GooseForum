import MarkdownIt from "markdown-it";
export { compactMarkdownTableColumns, createMarkdownTableFrame } from "./tables";
import anchor from "markdown-it-anchor";
// The plugin does not publish TypeScript declarations.
// @ts-expect-error markdown-it-task-lists is an untyped MarkdownIt plugin.
import taskLists from "markdown-it-task-lists";
import TurndownService from "turndown";
import { forumExtensions, mentionMarkdown, mentionQuery } from "./extensions";
import { mathExtension } from "./math";
export { forumExtensions, mentionMarkdown, mentionQuery, parseExtensionHeader } from "./extensions";
export { isMathMarkdownSource, mathExtension, mathMarkdown } from "./math";

export function taskListMarkdown(md: MarkdownIt, { renderCheckboxes = false } = {}) {
  md.core.ruler.before("inline", "goose-task-list", ({ tokens, env }) => {
    const render = renderCheckboxes && !(env as { visualRestriction?: boolean }).visualRestriction;
    for (let index = 0; index < tokens.length - 2; index++) {
      const [item, paragraph, inline] = [tokens[index], tokens[index + 1], tokens[index + 2]];
      if (item.type !== "list_item_open" || paragraph.type !== "paragraph_open" || inline.type !== "inline") continue;
      // Match Goldmark, including markers without a space or description after them.
      const marker = /^\[([\t\r\n\f xX])\]\s*/.exec(inline.content);
      if (!marker) continue;
      const checked = marker[1].toLowerCase() === "x";
      const label = inline.content.slice(marker[0].length);
      if (render) {
        // The preview plugin only recognizes markers followed by a space.
        inline.content = `${checked ? "[x]" : "[ ]"} ${label}`;
      } else {
        item.attrSet("data-task-checked", String(checked));
        inline.content = label;
      }
    }
  });
}

const renderer = new MarkdownIt({
  html: false,
  linkify: true,
  typographer: true,
})
  .use(anchor, {
    slugify: (value: string) => value.trim().toLowerCase().replace(/\s+/g, "-"),
  })
  .use(taskLists, { enabled: true });
renderer.use(forumExtensions);
renderer.use(mathExtension);
renderer.use(taskListMarkdown, { renderCheckboxes: true });
renderer.renderer.rules.s_open = () => "<del>";
renderer.renderer.rules.s_close = () => "</del>";
const turndown = new TurndownService({
  headingStyle: "atx",
  bulletListMarker: "-",
  codeBlockStyle: "fenced",
});
export const renderMarkdown = (source: string, sourceVersion: 0 | 1 = 1) => renderer.render(source || "", { sourceVersion });
export function markdownFirstLine(source: string, sourceVersion: 0 | 1 = 1) {
  const line = source.trimStart().split(/\r?\n/, 1)[0];
  const tokens = renderer.parse(line, { sourceVersion, visualRestriction: true });
  return tokens.flatMap(token => token.children ?? [])
    .map(child => child.content)
    .join("").trim();
}

export const markdownFromClipboard = (data: DataTransfer | null) => {
  const html = data?.getData("text/html") || "";
  return html.trim() ? turndown.turndown(html).trim() : "";
};
// Ask the same Markdown parser that will render the mention whether this source
// position accepts one. Code, link destinations and escaped text stay literal.
export function sourceMentionQuery(source: string, end: number) {
  const match = mentionQuery(source.slice(0, end));
  if (!match) return null;
  let label = "@mentionProbe";
  while (source.includes(label)) label += "_";
  const probe = mentionMarkdown("1", label.slice(1));
  const marked = source.slice(0, end - match.length) + probe + source.slice(end);
  const tokens = renderer.parse(marked, { sourceVersion: 1 });
  return tokens.some(token => token.children?.some(child => child.type === "mention" && child.content === label)) ? match : null;
}

export function analyzeVisualMarkdown(value: string, sourceVersion: 0 | 1 = 1) {
  const tokens = renderer.parse(value, { sourceVersion, visualRestriction: true });
  const hasUnsupportedSyntax = tokens.some((token) => token.type === "forum_opaque" || token.children?.some((child) => child.type === "text" && /\[\/?[a-z][a-z0-9-]*(?:\s|\])/.test(child.content)));
  const links: string[] = [];
  // Use the existing parse to ignore code, quotes, named links and <url>.
  // The server still makes the final eligibility and outbound policy decisions.
  for (const [index, token] of tokens.entries()) {
    if (token.type !== "inline" || token.level !== 1 || tokens[index - 1]?.type !== "paragraph_open" || !token.children) continue;
    const lines = token.content.split("\n");
    let line = 0;
    for (const child of token.children) {
      if (child.type === "softbreak" || child.type === "hardbreak") line++;
      if (child.type !== "link_open" || child.markup !== "linkify" || child.level !== 0) continue;
      const url = child.attrGet("href");
      const raw = lines[line]?.trim() ?? "";
      if (!url || !/^https?:\/\//.test(url) || !raw.includes("://")) continue;
      const card = /^https?:\/\/\S+$/.test(raw) && renderer.normalizeLink(raw) === url;
      links.push((card ? "card:" : "inline:") + url);
    }
  }
  return { restriction: hasUnsupportedSyntax ? "unsupported-syntax" as const : null, oneboxKey: links.join("\n") };
}

export function visualMarkdownRestriction(value: string, sourceVersion: 0 | 1 = 1) {
  return analyzeVisualMarkdown(value, sourceVersion).restriction;
}

export function markdownFence(source: string, info: string, markup = "```") {
  let length = markup.length;
  for (const match of source.matchAll(markup[0] === "~" ? /~+/g : /`+/g))
    length = Math.max(length, match[0].length + 1);
  const fence = markup[0].repeat(length);
  return `${fence}${info}\n${source}\n${fence}`;
}

export function selectedMarkdownFence(
  value: string,
  start: number,
  end: number,
  language: string,
  sourceVersion: 0 | 1,
) {
  const lineStarts = [0, ...Array.from(value.matchAll(/\n/g), (match) => match.index + 1)];
  const tokens = renderer.parse(value, { sourceVersion });
  for (const [index, token] of tokens.entries()) {
    if (token.type !== "fence" || !token.map || renderer.utils.unescapeAll(token.info).trim().split(/\s+/, 1)[0] !== language)
      continue;
    const [firstLine, nextLine] = token.map;
    const from = lineStarts[firstLine];
    const next = lineStarts[nextLine];
    const to = next === undefined ? value.length : next - 1;
    if (start < from || end > to) continue;

    const opening = value.slice(from, lineStarts[firstLine + 1] ?? to);
    const prefix = opening.slice(0, opening.indexOf(token.markup));
    // List markers occur only on the opening line. Subsequent lines keep the indentation and quote markers.
    const continuation = prefix.replace(/[-+*]|\d+[.)]/g, (marker) => " ".repeat(marker.length));
    return {
      source: token.content.replace(/\n$/, ""),
      replace(source: string) {
        const block = prefix + markdownFence(source, token.info, token.markup).replaceAll("\n", `\n${continuation}`);
        return { value: value.slice(0, from) + block + value.slice(to), start: from, end: from + block.length };
      },
      remove() {
        let marker = "";
        let after = next ?? value.length;
        if (prefix !== continuation) {
          const following = tokens.slice(index + 1).find((item) => item.map)?.map;
          if (following) {
            const survivingItems = tokens.slice(0, index).filter((item) =>
              item.type === "list_item_open" && item.map?.[0] === firstLine && following[0] < item.map[1]);
            // Keep the list markers still needed by blocks that follow the fence.
            const lastMarker = Array.from(prefix.matchAll(/[-+*]|\d+[.)]/g))[survivingItems.length - 1];
            if (lastMarker) {
              marker = `${prefix.slice(0, lastMarker.index + lastMarker[0].length)}\n`;
              after = lineStarts[following[0]];
            }
          }
        }
        const left = value.slice(0, from);
        const right = value.slice(after);
        const remainder = !marker && (!left || left.endsWith("\n\n")) && right.startsWith("\n") ? right.slice(1) : right;
        const previousLine = left.slice(left.lastIndexOf("\n", left.length - 2) + 1, -1);
        const followingLine = right.split("\n", 1)[0];
        // A fence can separate blocks without blank lines. Keep that boundary after deleting it.
        const quotePrefix = continuation.trimEnd();
        const withinQuote = quotePrefix.includes(">") && previousLine.startsWith(quotePrefix) && followingLine.startsWith(quotePrefix);
        const separator = !marker && !/^[\t >]*$/.test(previousLine) && !/^[\t >]*$/.test(followingLine)
          ? `${withinQuote ? quotePrefix : ""}\n` : "";
        const cursor = from + marker.length;
        return { value: left + marker + separator + remainder, start: cursor, end: cursor };
      },
    };
  }
  return null;
}

export function insertInline(
  source: string,
  start: number,
  end: number,
  before: string,
  after: string,
  placeholder: string,
) {
  const selected = source.slice(start, end) || placeholder;
  return {
    value: `${source.slice(0, start)}${before}${selected}${after}${source.slice(end)}`,
    start: start + before.length,
    end: start + before.length + selected.length,
  };
}
export function insertBlock(
  source: string,
  start: number,
  end: number,
  block: string,
) {
  const left = source.slice(0, start);
  const right = source.slice(end);
  const prefix =
    left && !left.endsWith("\n\n") ? (left.endsWith("\n") ? "\n" : "\n\n") : "";
  const suffix =
    right && !right.startsWith("\n\n")
      ? right.startsWith("\n")
        ? "\n"
        : "\n\n"
      : "";
  return {
    value: `${left}${prefix}${block}${suffix}${right}`,
    start: left.length + prefix.length,
    end: left.length + prefix.length + block.length,
  };
}

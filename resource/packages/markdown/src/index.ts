import MarkdownIt from "markdown-it";
export { compactMarkdownTableColumns, createMarkdownTableFrame } from "./tables";
import anchor from "markdown-it-anchor";
// The plugin does not publish TypeScript declarations.
// @ts-expect-error markdown-it-task-lists is an untyped MarkdownIt plugin.
import taskLists from "markdown-it-task-lists";
import TurndownService from "turndown";
import { forumExtensions } from "./extensions";
import { mathExtension } from "./math";
export { forumExtensions, mentionMarkdown, mentionQuery, parseExtensionHeader } from "./extensions";
export { isMathMarkdownSource, mathExtension, mathMarkdown } from "./math";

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
renderer.renderer.rules.s_open = () => "<del>";
renderer.renderer.rules.s_close = () => "</del>";
const turndown = new TurndownService({
  headingStyle: "atx",
  bulletListMarker: "-",
  codeBlockStyle: "fenced",
});
export const renderMarkdown = (source: string, sourceVersion: 0 | 1 = 1) => renderer.render(source || "", { sourceVersion });
export const markdownFromClipboard = (data: DataTransfer | null) => {
  const html = data?.getData("text/html") || "";
  return html.trim() ? turndown.turndown(html).trim() : "";
};
export function visualMarkdownRestriction(value: string, sourceVersion: 0 | 1 = 1): "task-list" | "unsupported-syntax" | null {
  const tokens = renderer.parse(value, { sourceVersion });
  const hasTaskList = tokens.some((token, index) => {
    if (token.type !== "list_item_open") return false;
    if (token.attrGet("class")?.split(" ").includes("task-list-item")) return true;
    // The server also recognizes markers without a following space.
    const inline = tokens[index + 2];
    return tokens[index + 1]?.type === "paragraph_open" && inline?.type === "inline" && /^\[[\t\r\n\f xX]\]/.test(inline.content);
  });
  if (hasTaskList) return "task-list";
  const hasUnsupportedSyntax = tokens.some((token) => token.type === "forum_opaque" || token.children?.some((child) => child.type === "text" && /\[\/?[a-z][a-z0-9-]*(?:\s|\])/.test(child.content)));
  return hasUnsupportedSyntax ? "unsupported-syntax" : null;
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

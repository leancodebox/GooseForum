import MarkdownIt from "markdown-it";
import type Token from "markdown-it/lib/token.mjs";
import { forumExtensions, mathExtension, mathMarkdown, taskListMarkdown } from "@gooseforum/markdown";
import {
  Fragment,
  Schema,
  type Node as ProseMirrorNode,
  type NodeSpec,
} from "prosemirror-model";
import {
  defaultMarkdownParser,
  defaultMarkdownSerializer,
  MarkdownParser,
  MarkdownSerializer,
  schema as baseSchema,
} from "prosemirror-markdown";
import { tableNodes } from "prosemirror-tables";

function markdownCellAlignment(token: Token) {
  const align = /^text-align:\s*(left|center|right);?$/.exec(token.attrGet("style") ?? "")?.[1];
  return { align: align ?? null };
}

function mathNode(display: boolean): NodeSpec {
  const kind = display ? "block" : "inline";
  const tag = display ? "div" : "span";
  return {
    inline: !display,
    group: kind,
    atom: true,
    attrs: { source: {} },
    leafText: (node) => mathMarkdown(node.attrs.source as string, display),
    toDOM: (node) => [tag, { "data-math": kind, "data-math-source": node.attrs.source as string }, mathMarkdown(node.attrs.source as string, display)],
    parseDOM: [{ tag: `${tag}[data-math="${kind}"][data-math-source]`, getAttrs: (element) => ({ source: element.getAttribute("data-math-source") }) }],
  };
}

// Keep paragraph first: ProseMirror uses the first block type to fill empty documents.
const nodes = baseSchema.spec.nodes.update("heading", {
  ...baseSchema.spec.nodes.get("heading"), content: "(text | image | math_inline)*",
}).update("horizontal_rule", {
  ...baseSchema.spec.nodes.get("horizontal_rule"),
  toDOM: () => ["hr"],
}).update("list_item", {
  ...baseSchema.spec.nodes.get("list_item"),
  attrs: { checked: { default: null } },
  toDOM: (node) => ["li", { "data-task-checked": node.attrs.checked === null ? null : String(node.attrs.checked) }, 0],
  parseDOM: [{ tag: "li", getAttrs: (element) => ({ checked: taskChecked(element.getAttribute("data-task-checked")) }) }],
}).addBefore("text", "math_inline", mathNode(false))
  .addBefore("text", "math_block", mathNode(true))
  .addBefore("text", "gallery", {
  group: "block", content: "paragraph*", isolating: true,
  attrs: { mode: { default: "grid" } },
  toDOM: (node) => ["div", { class: `image-gallery image-gallery--${node.attrs.mode}`, "data-gallery": node.attrs.mode as string, tabindex: "0" }, 0],
  parseDOM: [{ tag: "div[data-gallery]", getAttrs: (element) => ({ mode: element.getAttribute("data-gallery") === "carousel" ? "carousel" : "grid" }) }],
}).addBefore("text", "mention", {
  inline: true, group: "inline", atom: true,
  attrs: { user: {}, label: {} },
  toDOM: (node) => ["span", { "data-mention-user": node.attrs.user as string, class: "mention text-primary" }, node.attrs.label as string],
  parseDOM: [{ tag: "span[data-mention-user]", getAttrs: (element) => ({ user: element.getAttribute("data-mention-user"), label: element.textContent }) }],
}).append(
  tableNodes({
    tableGroup: "block",
    cellContent: "inline*",
    cellAttributes: {
      align: {
        default: null,
        getFromDOM: (element) => element.style.textAlign || element.getAttribute("align") || null,
        setDOMAttr: (value, attrs) => {
          if (typeof value === "string" && value) {
            attrs.style = `text-align: ${value}`;
          }
        },
      },
    },
  }),
);
const marks = baseSchema.spec.marks.addBefore("code", "strike", {
  parseDOM: [{ tag: "del" }, { tag: "s" }],
  toDOM: () => ["del", 0],
});
export const visualMarkdownSchema = new Schema({ nodes, marks });
const boundaryTypes = new Set(["code_block", "math_block", "horizontal_rule", "table", "gallery"]);
export const isBoundaryBlock = (node: ProseMirrorNode) =>
  boundaryTypes.has(node.type.name);
const tokenizer = new MarkdownIt({
  html: false,
  linkify: false,
  typographer: false,
});
function taskChecked(attribute: string | null) {
  return attribute === null ? null : attribute === "true";
}
tokenizer.use(forumExtensions);
tokenizer.use(mathExtension);
tokenizer.use(taskListMarkdown);
// Markdown's default softbreak becomes a space in ProseMirror. Preserve
// line boundaries next to standalone URLs when opening an existing draft.
tokenizer.core.ruler.after("inline", "onebox_lines", state => {
  for (const token of state.tokens) {
    if (token.type !== "inline" || token.level !== 1 || !token.children || !token.content.includes("://")) continue;
    const lines = token.content.split("\n");
    const standalone = (line: string) => /^https?:\/\/\S+$/.test(line.trim());
    let line = 0;
    for (const child of token.children) {
      if (child.type === "softbreak" && (standalone(lines[line] ?? "") || standalone(lines[line + 1] ?? ""))) child.type = "hardbreak";
      if (child.type === "softbreak" || child.type === "hardbreak") line++;
    }
  }
});
export const visualMarkdownParser = new MarkdownParser(
  visualMarkdownSchema,
  tokenizer,
  {
    ...defaultMarkdownParser.tokens,
    list_item: { block: "list_item", getAttrs: (token) => ({ checked: taskChecked(token.attrGet("data-task-checked")) }) },
    math_inline: { node: "math_inline", getAttrs: (token) => ({ source: token.content }) },
    math_block: { node: "math_block", getAttrs: (token) => ({ source: token.content }) },
    gallery: { block: "gallery", getAttrs: (token) => ({ mode: token.attrGet("data-gallery") }) },
    mention: { node: "mention", getAttrs: (token) => ({ user: (token.meta as { id: string }).id, label: token.content }) },
    s: { mark: "strike" },
    table: { block: "table" },
    thead: { ignore: true },
    tbody: { ignore: true },
    tr: { block: "table_row" },
    th: { block: "table_header", getAttrs: markdownCellAlignment },
    td: { block: "table_cell", getAttrs: markdownCellAlignment },
  },
);
function renderCell(cell: ProseMirrorNode) {
  const paragraph = visualMarkdownSchema.nodes.paragraph.create(
    null,
    cell.content,
  );
  const document = visualMarkdownSchema.nodes.doc.create(null, paragraph);
  return (
    visualMarkdownSerializer
      .serialize(document)
      .replace(/\\?\n/g, " ")
      .replace(/\|/g, "\\|") || " "
  );
}
// Inline images can land in the same paragraph after a native drop or paste.
// Gallery items must remain separate blocks, including after source-mode edits.
export function normalizeGalleryItems(node: ProseMirrorNode) {
  const paragraphs: ProseMirrorNode[] = [];
  let changed = false;
  node.forEach(paragraph => {
    let imageCount = 0;
    paragraph.forEach(child => { if (child.type.name === "image") imageCount++; });
    if (imageCount < 2) { paragraphs.push(paragraph); return; }
    changed = true;
    let children: ProseMirrorNode[] = [];
    let hasImage = false;
    const flush = () => {
      while (children.at(-1)?.type.name === "hard_break" || (children.at(-1)?.isText && !children.at(-1)?.text?.trim())) children.pop();
      const last = children.at(-1);
      if (last?.isText) children[children.length - 1] = last.cut(0, last.text!.trimEnd().length);
      if (children.length) paragraphs.push(paragraph.copy(Fragment.fromArray(children)));
      children = [];
    };
    paragraph.forEach(child => {
      if (child.type.name === "image") {
        if (hasImage) flush();
        hasImage = true;
      }
      children.push(child);
    });
    flush();
  });
  return changed ? node.copy(Fragment.fromArray(paragraphs)) : node;
}

function normalizeGalleries(node: ProseMirrorNode): ProseMirrorNode {
  if (node.type.name === "gallery") return normalizeGalleryItems(node);
  if (node.isLeaf) return node;
  const children: ProseMirrorNode[] = [];
  node.forEach(child => children.push(normalizeGalleries(child)));
  return node.copy(Fragment.fromArray(children));
}

export const visualMarkdownSerializer = new MarkdownSerializer(
  {
    ...defaultMarkdownSerializer.nodes,
    hard_break(state, node, parent, index) {
      const previous = index > 0 ? parent.child(index - 1) : null;
      const next = parent.maybeChild(index + 1);
      // A trailing Markdown backslash can become part of a bare URL.
      if ([previous, next].some(child => child?.text && !child.marks.length && /^https?:\/\/\S+$/.test(child.text.trim()))) {
        state.write("\n");
        return;
      }
      defaultMarkdownSerializer.nodes.hard_break(state, node, parent, index);
    },
    math_inline(state, node, parent, index) {
      const previous = index > 0 ? parent.child(index - 1) : null;
      const next = parent.maybeChild(index + 1);
      if (previous?.type === node.type || previous?.text?.endsWith("$")) state.write(" ");
      state.write(mathMarkdown(node.attrs.source as string, false));
      if (next?.text && /^[\d$]/.test(next.text)) state.write(" ");
    },
    math_block(state, node) {
      state.text(mathMarkdown(node.attrs.source as string, true), false);
      state.closeBlock(node);
    },
    gallery(state, node) {
      state.write(`[gallery mode="${node.attrs.mode}"]\n`);
      state.renderContent(normalizeGalleryItems(node));
      state.write("[/gallery]");
      state.closeBlock(node);
    },
    mention(state, node) { state.write(`[mention user="${node.attrs.user}"]${node.attrs.label}[/mention]`); },
    list_item(state, node) {
      if (node.attrs.checked !== null) {
        const first = node.firstChild;
        const hasLabel = first?.type.name === "paragraph" && first.content.size > 0;
        state.write(`${node.attrs.checked ? "[x]" : "[ ]"}${hasLabel ? " " : ""}`);
        if (!hasLabel && (node.childCount > 1 || first?.type.name !== "paragraph")) state.closeBlock(node);
      }
      state.renderContent(node);
    },
    paragraph(state, node, parent, index) {
      if (!node.content.size) {
        (state as typeof state & { flushClose(): void }).flushClose();
        return;
      }
      defaultMarkdownSerializer.nodes.paragraph(state, node, parent, index);
    },
    bullet_list(state, node) {
      state.renderList(node, "  ", () => "- ");
    },
    table(state, node) {
      const rows = Array.from({ length: node.childCount }, (_, index) =>
        node.child(index),
      );
      if (!rows.length) return;
      const line = (row: ProseMirrorNode) =>
        `| ${Array.from({ length: row.childCount }, (_, index) => renderCell(row.child(index))).join(" | ")} |`;
      const separators = rows[0].children.map(cell => {
        switch (cell.attrs.align) {
          case "left": return ":---";
          case "center": return ":---:";
          case "right": return "---:";
          default: return "---";
        }
      });
      state.write(
        [
          line(rows[0]),
          `| ${separators.join(" | ")} |`,
          ...rows.slice(1).map(line),
        ].join("\n"),
      );
      state.closeBlock(node);
    },
    table_row() {},
    table_header() {},
    table_cell() {},
  },
  {
    ...defaultMarkdownSerializer.marks,
    strike: {
      open: "~~",
      close: "~~",
      mixable: true,
      expelEnclosingWhitespace: true,
    },
  },
  { escapeExtraCharacters: /\$/g },
);
export function parseVisualMarkdown(markdown: string, sourceVersion: 0 | 1 = 1) {
  return normalizeGalleries(visualMarkdownParser.parse(markdown || "", { sourceVersion }));
}
export function parseEditableVisualMarkdown(markdown: string, sourceVersion: 0 | 1 = 1) {
  const doc = parseVisualMarkdown(markdown,sourceVersion);
  const blocks: ProseMirrorNode[] = [];
  let previousBoundary = false;
  doc.forEach((node) => {
    const boundary = isBoundaryBlock(node);
    if (previousBoundary && boundary)
      blocks.push(visualMarkdownSchema.nodes.paragraph.create());
    blocks.push(node);
    previousBoundary = boundary;
  });
  if (blocks[0] && isBoundaryBlock(blocks[0]))
    blocks.unshift(visualMarkdownSchema.nodes.paragraph.create());
  if (blocks.at(-1) && isBoundaryBlock(blocks.at(-1)!))
    blocks.push(visualMarkdownSchema.nodes.paragraph.create());
  return doc.copy(Fragment.fromArray(blocks));
}
export function serializeVisualMarkdown(doc: ProseMirrorNode) {
  let content = doc.content;
  const emptyParagraph = (node: ProseMirrorNode) =>
    node.type.name === "paragraph" && node.content.size === 0;
  if (
    doc.childCount > 1 &&
    emptyParagraph(doc.firstChild!) &&
    isBoundaryBlock(doc.child(1))
  ) {
    content = content.cut(doc.firstChild!.nodeSize);
  }
  const normalized = doc.copy(content);
  if (
    normalized.childCount > 1 &&
    emptyParagraph(normalized.lastChild!) &&
    isBoundaryBlock(normalized.child(normalized.childCount - 2))
  ) {
    content = content.cut(0, content.size - normalized.lastChild!.nodeSize);
  }
  return visualMarkdownSerializer.serialize(doc.copy(content));
}

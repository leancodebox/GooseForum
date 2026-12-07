import { Mark } from "prosemirror-model";
import { diffChars, type ChangeObject } from "diff";
import { Selection, TextSelection, type EditorState } from "prosemirror-state";
import { serializeVisualMarkdown } from "./visual-markdown-schema";

export type MarkdownSelection = { anchor: number; head: number };

// The serializer can normalize list markers, whitespace and emphasis delimiters.
// Translate UTF-16 offsets back into the exact source still shown in the textarea.
function sourceOffset(changes: ChangeObject<string>[], offset: number) {
  let from = 0;
  let to = 0;
  for (const part of changes) {
    const length = part.value.length;
    if (part.added) {
      to += length;
    } else {
      if (offset < from + length) return part.removed ? to : to + offset - from;
      from += length;
      if (!part.removed) to += length;
    }
  }
  return to;
}

function positionMapper(state: EditorState, source: string) {
  // Insert into an undispatched transaction, preserving the schema and marks.
  // The real serializer then accounts for prefixes, links and escaped text.
  let marker = "\uE000";
  while (source.includes(marker) || state.doc.textContent.includes(marker)) marker += "\uE000";
  const canonical = serializeVisualMarkdown(state.doc);
  const changes = canonical === source ? [] : diffChars(canonical, source);
  const cache = new Map<number, { left: number; right: number }>();
  return (position: number) => {
    const cached = cache.get(position);
    if (cached) return cached;
    const at = state.doc.resolve(position);
    function offset(marks: readonly Mark[]) {
      const probe = state.schema.text(marker, marks);
      const marked = serializeVisualMarkdown(state.tr.insert(position, probe).doc);
      const index = marked.indexOf(marker);
      if (index < 0) return 0;
      const plain = marked.slice(0, index) + marked.slice(index + marker.length);
      if (plain === source) return index;
      return sourceOffset(plain === canonical ? changes : diffChars(plain, source), index);
    }
    // A single visual boundary can span a closing link URL or formatting
    // delimiters. Probe with each neighbour's marks to retain both edges.
    const before = at.nodeBefore?.marks ?? Mark.none;
    const after = at.nodeAfter?.marks ?? Mark.none;
    const left = offset(before);
    const right = Mark.sameSet(before, after) ? left : offset(after);
    const edges = { left: Math.min(left, right), right: Math.max(left, right) };
    cache.set(position, edges);
    return edges;
  };
}

export function readMarkdownSelection(state: EditorState, source: string): MarkdownSelection {
  const map = positionMapper(state, source);
  const { anchor, head } = state.selection;
  const editable = (pos: number, bias: number) => Selection.near(state.doc.resolve(pos), bias).head;
  const start = map(editable(Math.min(anchor, head), 1)).right;
  if (anchor === head) return { anchor: start, head: start };
  const end = map(editable(Math.max(anchor, head), -1)).left;
  return anchor < head ? { anchor: start, head: end } : { anchor: end, head: start };
}

export function visualSelection(state: EditorState, source: string, selection: MarkdownSelection) {
  const map = positionMapper(state, source);
  // Search only legal inline cursor positions, including empty paragraphs.
  const blocks: { start: number; end: number }[] = [];
  state.doc.descendants((node, pos) => {
    if (!node.isTextblock) return true;
    blocks.push({ start: pos + 1, end: pos + 1 + node.content.size });
    return false;
  });
  if (!blocks.length) return Selection.atStart(state.doc);

  function nearest(offset: number) {
    let low = 0;
    let high = blocks.length - 1;
    while (low < high) {
      const mid = (low + high) >>> 1;
      if (map(blocks[mid].end).right < offset) low = mid + 1;
      else high = mid;
    }
    const block = blocks[low];
    const previous = blocks[low - 1];
    if (previous && offset <= map(block.start).left) {
      return offset - map(previous.end).right <= map(block.start).left - offset ? previous.end : block.start;
    }
    low = block.start;
    high = block.end;
    while (low < high) {
      const mid = (low + high) >>> 1;
      if (map(mid).right < offset) low = mid + 1;
      else high = mid;
    }
    const left = map(low).left;
    if (offset >= left || low === block.start) return low;
    return offset - map(low - 1).right < left - offset ? low - 1 : low;
  }
  return TextSelection.create(state.doc, nearest(selection.anchor), nearest(selection.head));
}

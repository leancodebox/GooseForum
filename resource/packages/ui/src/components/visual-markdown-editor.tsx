import { X } from "lucide-react";
import { oneboxDecorations } from "../lib/onebox-decorations";
import { readMarkdownSelection, visualSelection, type MarkdownSelection } from "../lib/markdown-selection";
import { markdownPresentationClasses } from "../lib/markdown-presentation";
import { galleryDragPlugin, galleryNodeView, groupAdjacentImages, type GalleryLabels } from "../lib/gallery-editor";
import { codeBlockHighlighting, type CodeBlockHighlighter } from "../lib/code-block-highlighting";
import { forwardRef, useCallback, useEffect, useImperativeHandle, useLayoutEffect, useRef } from "react";
import { compactMarkdownTableColumns, createMarkdownTableFrame, mentionQuery } from "@gooseforum/markdown";
import {
  baseKeymap,
  chainCommands,
  lift,
  setBlockType,
  toggleMark,
  wrapIn,
} from "prosemirror-commands";
import { closeHistory, history, redo, undo } from "prosemirror-history";
import {
  InputRule,
  inputRules,
  textblockTypeInputRule,
  wrappingInputRule,
} from "prosemirror-inputrules";
import { keymap } from "prosemirror-keymap";
import { DOMSerializer, type Node as ProseMirrorNode } from "prosemirror-model";
import {
  liftListItem,
  sinkListItem,
  splitListItem,
  wrapInList,
} from "prosemirror-schema-list";
import {
  EditorState,
  NodeSelection,
  Plugin,
  TextSelection,
  type Command,
  type Transaction,
} from "prosemirror-state";
import { goToNextCell, tableEditing } from "prosemirror-tables";
import { EditorView, Decoration, DecorationSet, type NodeView, type NodeViewConstructor } from "prosemirror-view";
import {
  isBoundaryBlock,
  normalizeGalleryItems,
  parseEditableVisualMarkdown,
  parseVisualMarkdown,
  serializeVisualMarkdown,
  visualMarkdownSchema,
} from "../lib/visual-markdown-schema";

function taskItemView(node: ProseMirrorNode, view: EditorView, getPos: () => number | undefined, label: () => string): NodeView {
  const document = view.dom.ownerDocument;
  const dom = document.createElement("li");
  dom.className = "visual-task-item";
  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.contentEditable = "false";
  const row = document.createElement("div");
  row.className = "visual-task-row";
  const contentDOM = document.createElement("div");
  contentDOM.className = "visual-task-content";
  row.append(checkbox, contentDOM);
  dom.append(row);

  function update(next: ProseMirrorNode) {
    if (next.type !== node.type || next.attrs.checked === null) return false;
    checkbox.checked = next.attrs.checked === true;
    checkbox.setAttribute("aria-label", next.firstChild?.textContent.trim() || label());
    dom.dataset.taskChecked = String(checkbox.checked);
    return true;
  }
  update(node);
  checkbox.addEventListener("change", () => {
    const pos = getPos();
    if (pos === undefined || !view.editable) {
      checkbox.checked = dom.dataset.taskChecked === "true";
      return;
    }
    view.dispatch(view.state.tr.setNodeAttribute(pos, "checked", checkbox.checked));
  });
  return {
    dom,
    contentDOM,
    update,
    stopEvent: event => event.target === checkbox,
    ignoreMutation: mutation => mutation.type !== "selection" && !contentDOM.contains(mutation.target),
  };
}

function restoreBoundaryParagraphs(transaction: Transaction) {
  const galleries: Array<{ pos: number; node: ProseMirrorNode }> = [];
  transaction.doc.descendants((node, pos) => {
    if (node.type.name !== "gallery") return;
    const normalized = normalizeGalleryItems(node);
    if (normalized !== node) galleries.push({ pos, node: normalized });
    return false;
  });
  for (const { pos, node } of galleries.reverse()) {
    const original = transaction.doc.nodeAt(pos)!;
    transaction.replaceWith(pos + 1, pos + original.nodeSize - 1, node.content);
  }
  const insertionPoints: number[] = [];
  let position = 0;
  let previousBoundary = false;
  transaction.doc.forEach((node) => {
    const boundary = isBoundaryBlock(node);
    if (previousBoundary && boundary) insertionPoints.push(position);
    position += node.nodeSize;
    previousBoundary = boundary;
  });
  if (transaction.doc.firstChild && isBoundaryBlock(transaction.doc.firstChild))
    insertionPoints.push(0);
  if (transaction.doc.lastChild && isBoundaryBlock(transaction.doc.lastChild))
    insertionPoints.push(transaction.doc.content.size);
  if (!insertionPoints.length) return transaction.docChanged ? transaction : null;
  for (const point of [...new Set(insertionPoints)].sort(
    (left, right) => right - left,
  ))
    transaction.insert(point, visualMarkdownSchema.nodes.paragraph.create());
  return transaction;
}

const boundaryParagraphs = new Plugin({
  appendTransaction: (_transactions, _oldState, nextState) =>
    restoreBoundaryParagraphs(nextState.tr),
  props: {
    decorations({ doc }) {
      const spacers: Decoration[] = [];
      doc.forEach((node, pos, index) => {
        if (node.type !== visualMarkdownSchema.nodes.paragraph || node.content.size) return;
        const previous = doc.maybeChild(index - 1);
        const next = doc.maybeChild(index + 1);
        if ((previous && !isBoundaryBlock(previous)) || (next && !isBoundaryBlock(next))) return;
        if ([previous?.type.name, next?.type.name].some(name => name === "horizontal_rule" || name === "table")) {
          spacers.push(Decoration.node(pos, pos + node.nodeSize, { class: "visual-layout-spacer" }));
        }
      });
      return DecorationSet.create(doc, spacers);
    },
  },
});

function tableColumnDecorations(doc: ProseMirrorNode) {
  const cells: Decoration[] = [];
  doc.descendants((table, pos) => {
    if (table.type !== visualMarkdownSchema.nodes.table) return;
    const rows = table.children.map(row => row.children.map(cell => ({
      colspan: Number(cell.attrs.colspan),
      rowspan: Number(cell.attrs.rowspan),
      text: cell.textContent,
      hasRichContent: cell.children.some(child => child.type.name === "image" || child.type.name === "hard_break"),
    })));
    const compactColumns = new Set(compactMarkdownTableColumns(rows));
    table.forEach((row, rowOffset) => row.forEach((cell, cellOffset, index) => {
      if (!compactColumns.has(index)) return;
      const start = pos + rowOffset + cellOffset + 2;
      cells.push(Decoration.node(start, start + cell.nodeSize, { class: "gf-table-compact" }));
    }));
    return false;
  });
  return DecorationSet.create(doc, cells);
}

const tableColumnStyles: Plugin<DecorationSet> = new Plugin({
  state: {
    init: (_config, { doc }) => tableColumnDecorations(doc),
    apply: (tr, previous) => tr.docChanged ? tableColumnDecorations(tr.doc) : previous,
  },
  props: { decorations(state) { return tableColumnStyles.getState(state); } },
});

function editableTableView(node: ProseMirrorNode, view: EditorView): NodeView {
  const document = view.dom.ownerDocument;
  const table = document.createElement("table");
  const contentDOM = table.createTBody();
  const frame = createMarkdownTableFrame(table);
  const refresh = () => queueMicrotask(() => { if (frame.shell.isConnected) frame.refresh(); });
  refresh();
  return {
    dom: frame.shell,
    contentDOM,
    update(next) {
      if (next.type !== node.type) return false;
      refresh();
      return true;
    },
    ignoreMutation: mutation => mutation.type !== "selection" && !contentDOM.contains(mutation.target),
    destroy: frame.destroy,
  };
}

export type EditorAction =
  | "bold"
  | "italic"
  | "strike"
  | "inlineCode"
  | "quote"
  | "code"
  | "bulletList"
  | "orderedList"
  | "horizontalRule"
  | "hardBreak";

export type EditableCodeBlock = { source: string; replace(source: string): void; remove(): void };
export type CodeBlockViewContext = {
  node: ProseMirrorNode;
  getBlock(): EditableCodeBlock | null;
  setCodeLanguage(language: string): void;
  select(): void;
  focus(): void;
};
export type CodeBlockNodeView = (context: CodeBlockViewContext) => NodeView | undefined;

function editableSource(view: EditorView, node: ProseMirrorNode, pos: number): EditableCodeBlock {
  const isCurrent = () => !view.isDestroyed && view.editable && view.state.doc.nodeAt(pos) === node;
  const formula = node.type.name === "math_inline" || node.type.name === "math_block";
  const original = formula ? node.attrs.source as string : node.textContent;
  return {
    source: original,
    replace(source) {
      if (!isCurrent() || source === original) return;
      const tr = closeHistory(view.state.tr);
      if (formula) tr.setNodeMarkup(pos, undefined, { source });
      else tr.insertText(source, pos + 1, pos + node.nodeSize - 1);
      view.dispatch(tr.scrollIntoView());
    },
    remove() {
      if (!isCurrent()) return;
      view.dispatch(closeHistory(view.state.tr).deleteRange(pos, pos + node.nodeSize).scrollIntoView());
    },
  };
}

function sourceNodeView(factory: () => CodeBlockNodeView | undefined): NodeViewConstructor {
  return (node, editor, getPos) => factory()?.({
    node,
    getBlock() {
      const pos = getPos();
      if (pos === undefined || !editor.editable) return null;
      const current = editor.state.doc.nodeAt(pos);
      return current?.type === node.type ? editableSource(editor, current, pos) : null;
    },
    setCodeLanguage(language) {
      const pos = getPos();
      if (pos === undefined || !editor.editable) return;
      const current = editor.state.doc.nodeAt(pos);
      if (current?.type.name !== "code_block") return;
      const params = String(current.attrs.params).trim();
      const [previous] = params.split(/\s+/, 1);
      if (previous === language) return;
      const metadata = params.slice(previous.length);
      const next = (language || (metadata ? "plaintext" : "")) + metadata;
      editor.dispatch(closeHistory(editor.state.tr).setNodeMarkup(pos, undefined, { ...current.attrs, params: next }));
    },
    select() {
      const pos = getPos();
      if (pos === undefined || !editor.editable) return;
      editor.dispatch(editor.state.tr.setSelection(NodeSelection.create(editor.state.doc, pos)));
      editor.focus();
    },
    focus() {
      if (!editor.isDestroyed) editor.focus();
    },
  }) ?? DOMSerializer.renderSpec(editor.dom.ownerDocument, node.type.spec.toDOM!(node));
}

const formatNames: Record<string, EditorAction | undefined> = {
  strong: "bold", em: "italic", strike: "strike", code: "inlineCode",
  blockquote: "quote", code_block: "code", bullet_list: "bulletList", ordered_list: "orderedList",
};

function activeFormats(state: EditorState) {
  const { $from } = state.selection;
  const names = (state.storedMarks ?? $from.marks()).map(mark => mark.type.name);
  for (let depth = 1; depth <= $from.depth; depth++) names.push($from.node(depth).type.name);
  return names.map(name => formatNames[name]).filter(action => action !== undefined);
}

export interface VisualMarkdownEditorHandle {
  markdownSelection(): MarkdownSelection | undefined;
  restoreMarkdownSelection(selection: MarkdownSelection): void;
  groupImages(mode: "grid" | "carousel"): boolean;
  mentionCaretRect(): {left: number; top: number; bottom: number} | undefined;
  insertMention(id: string, username: string): void;
  focus(): void;
  applyAction(action: EditorAction): void;
  insertMarkdown(markdown: string): void;
  insertMath(source: string, display: boolean): void;
  selectedCodeBlock(language: string): EditableCodeBlock | null;
  insertText(text: string): void;
  pasteText(text: string): void;
  setBlock(
    block: "paragraph" | "code_block" | `heading_${1 | 2 | 3 | 4 | 5 | 6}`,
  ): void;
  insertTable(rows: number, columns: number): void;
}

export const VisualMarkdownEditor = forwardRef<
  VisualMarkdownEditorHandle,
  {
    codeBlockNodeView?: CodeBlockNodeView;
    highlightCodeBlock?: CodeBlockHighlighter;
    mathNodeView?: CodeBlockNodeView;
    galleryLabels?: GalleryLabels;
    taskCheckboxLabel?: string;
    oneboxHtml?: string;
    dismissPreview?: string;
    value: string;
    placeholder: string;
    disabled?: boolean;
    editorClassName?: string;
    onChange(value: string): void;
    onFormatsChange?(formats: EditorAction[]): void;
    sourceVersion?: 0 | 1;
    onMentionQuery?(query: string | null): void;
    onMentionKeyDown?(event: KeyboardEvent): boolean;
    onPaste?(event: ClipboardEvent): void;
    onDrop?(event: DragEvent): void;
  }
>(function VisualMarkdownEditor(
  { value, oneboxHtml, dismissPreview, codeBlockNodeView, highlightCodeBlock, mathNodeView, galleryLabels, taskCheckboxLabel = "Task", placeholder, disabled = false, editorClassName, onChange, onFormatsChange, onPaste, onDrop, sourceVersion = 1, onMentionQuery, onMentionKeyDown },
  ref,
) {
  const galleryLabelsRef = useRef(galleryLabels);
  galleryLabelsRef.current = galleryLabels;
  const taskCheckboxLabelRef = useRef(taskCheckboxLabel);
  taskCheckboxLabelRef.current = taskCheckboxLabel;
  const codeBlockNodeViewRef = useRef(codeBlockNodeView);
  useLayoutEffect(() => { codeBlockNodeViewRef.current = codeBlockNodeView; }, [codeBlockNodeView]);
  const mathNodeViewRef = useRef(mathNodeView);
  useLayoutEffect(() => { mathNodeViewRef.current = mathNodeView; }, [mathNodeView]);
  const hasCodeBlockNodeView = codeBlockNodeView !== undefined;
  const hasMathNodeView = mathNodeView !== undefined;
  const root = useRef<HTMLDivElement>(null);
  const closeIcon = useRef<SVGSVGElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const valueRef = useRef(value);
  const changeRef = useRef(onChange);
  const formatsRef = useRef(onFormatsChange);
  useLayoutEffect(() => { formatsRef.current = onFormatsChange; }, [onFormatsChange]);
  const pasteRef = useRef(onPaste);
  const dropRef = useRef(onDrop);
  const disabledRef = useRef(disabled);
  const versionRef = useRef(sourceVersion);
  const previousVersion = useRef(sourceVersion);
  const mentionRef = useRef(onMentionQuery);
  const mentionKeyRef = useRef(onMentionKeyDown);
  versionRef.current = sourceVersion;
  mentionRef.current = onMentionQuery;
  mentionKeyRef.current = onMentionKeyDown;
  disabledRef.current = disabled;
  valueRef.current = value;
  changeRef.current = onChange;
  pasteRef.current = onPaste;
  dropRef.current = onDrop;
  const createState = useCallback((markdown: string) => {
    const listItem = visualMarkdownSchema.nodes.list_item;
    const splitItem = splitListItem(listItem);
    return EditorState.create({
      doc: parseEditableVisualMarkdown(markdown, versionRef.current),
      plugins: [
        history(),
        inputRules({
          rules: [
            wrappingInputRule(
              /^\s*>\s$/,
              visualMarkdownSchema.nodes.blockquote,
            ),
            wrappingInputRule(
              /^\s*([-+*])\s$/,
              visualMarkdownSchema.nodes.bullet_list,
            ),
            wrappingInputRule(
              /^(\d+)\.\s$/,
              visualMarkdownSchema.nodes.ordered_list,
              (match) => ({ order: Number(match[1]) }),
            ),
            new InputRule(/^\[([ xX])\] $/, (state, match, from, to) => {
              const start = state.doc.resolve(from);
              if (start.depth < 2 || start.node(-1).type !== listItem || start.index(-1) !== 0 || start.node(-1).attrs.checked !== null) return null;
              return state.tr.setNodeAttribute(start.before(-1), "checked", match[1].toLowerCase() === "x").delete(from, to);
            }),
            textblockTypeInputRule(
              /^(#{1,6})\s$/,
              visualMarkdownSchema.nodes.heading,
              (match) => ({ level: match[1].length }),
            ),
            textblockTypeInputRule(
              /^```$/,
              visualMarkdownSchema.nodes.code_block,
            ),
          ],
        }),
        keymap({
          "Mod-z": undo,
          "Shift-Mod-z": redo,
          "Mod-y": redo,
          "Mod-b": toggleMark(visualMarkdownSchema.marks.strong),
          "Mod-i": toggleMark(visualMarkdownSchema.marks.em),
          Enter: (state, dispatch, view) => {
            const { $from } = state.selection;
            if ($from.depth < 2 || $from.node(-1).type !== listItem || $from.node(-1).attrs.checked === null || !$from.parent.content.size) {
              return splitItem(state, dispatch, view);
            }
            return splitItem(state, dispatch && (transaction => {
              const cursor = transaction.selection.$from;
              transaction.setNodeAttribute(cursor.before(-1), "checked", false);
              dispatch(transaction);
            }), view);
          },
          Tab: chainCommands(goToNextCell(1), sinkListItem(listItem)),
          "Shift-Tab": chainCommands(goToNextCell(-1), liftListItem(listItem)),
        }),
        keymap(baseKeymap),
        boundaryParagraphs,
        ...(highlightCodeBlock ? [codeBlockHighlighting(highlightCodeBlock)] : []),
        galleryDragPlugin,
        tableColumnStyles,
        tableEditing(),
        new Plugin({ props: { decorations(state) {
          const { $from } = state.selection;
          for (let depth = $from.depth; depth > 0; depth--) {
            if ($from.node(depth - 1).type.name !== "gallery") continue;
            const start = $from.before(depth);
            return DecorationSet.create(state.doc, [Decoration.node(start, start + $from.node(depth).nodeSize, { class: "gallery-image-selected" })]);
          }
          return DecorationSet.empty;
        } } }),
      ],
    });
  }, [highlightCodeBlock]);
  useEffect(() => {
    if (!root.current) return;
    const view = new EditorView(root.current, {
      state: createState(valueRef.current),
      nodeViews: {
        table: editableTableView,
        list_item: (node, editor, getPos) => node.attrs.checked === null
          ? DOMSerializer.renderSpec(editor.dom.ownerDocument, node.type.spec.toDOM!(node))
          : taskItemView(node, editor, getPos, () => taskCheckboxLabelRef.current),
        gallery: (node, editor, getPos) => galleryNodeView(node, editor, getPos, () => galleryLabelsRef.current ?? { grid: "Grid", carousel: "Carousel", ungroup: "Ungroup", moveBefore: "Move image earlier", moveAfter: "Move image later", previous: "Previous image", next: "Next image", moveOut: "Move out of group" }),
        ...(hasCodeBlockNodeView && {
          code_block: sourceNodeView(() => codeBlockNodeViewRef.current),
        }),
        ...(hasMathNodeView && {
          math_inline: sourceNodeView(() => mathNodeViewRef.current),
          math_block: sourceNodeView(() => mathNodeViewRef.current),
        }),
      },
      dispatchTransaction(transaction) {
        const next = view.state.apply(transaction);
        view.updateState(next);
        formatsRef.current?.(activeFormats(next));
        mentionRef.current?.(currentMention(next)?.query ?? null);
        if (transaction.docChanged)
          changeRef.current(serializeVisualMarkdown(next.doc));
      },
      editable: () => !disabledRef.current,
      attributes: {
        class: editorClassName ??
          `markdown-composer-content ${markdownPresentationClasses.post} min-h-80 max-w-none px-1 py-4 outline-none`,
        "data-placeholder": placeholder,
        "aria-label": placeholder,
        "aria-multiline": "true",
        role: "textbox",
      },
      handleDOMEvents: {
        keydown(editor, event) {
          if (mentionKeyRef.current?.(event)) return true;
          // Android Chrome delegates Enter to the DOM, which cannot split
          // a paragraph at either edge of a hidden URL.
          if (event.key === "Enter" && !event.isComposing && !event.shiftKey && !event.ctrlKey && !event.metaKey && !event.altKey) {
            const { selection } = editor.state;
            if (selection.empty && selection.$from.depth === 1) {
              const paragraph = editor.nodeDOM(selection.$from.before());
              const atStart = selection.$from.parentOffset === 0;
              const atEnd = selection.$from.parentOffset === selection.$from.parent.content.size;
              if (paragraph instanceof HTMLElement &&
                ((atStart && paragraph.querySelector(".onebox-card-widget:first-child")) ||
                 (atEnd && paragraph.querySelector(".onebox-card-widget + .onebox-source:last-child"))) &&
                baseKeymap.Enter(editor.state, editor.dispatch, editor)) {
                event.preventDefault();
                return true;
              }
            }
          }
          return false;
        },
        paste(_view, event) {
          pasteRef.current?.(event);
          return event.defaultPrevented;
        },
        drop(_view, event) {
          dropRef.current?.(event);
          return event.defaultPrevented;
        },
      },
    });
    viewRef.current = view;
    formatsRef.current?.(activeFormats(view.state));
    return () => {
      view.destroy();
      viewRef.current = null;
    };
  }, [editorClassName, placeholder, hasCodeBlockNodeView, hasMathNodeView, createState]);
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    if (serializeVisualMarkdown(view.state.doc) === value && sourceVersion === previousVersion.current) return;
    view.updateState(createState(value));
    formatsRef.current?.(activeFormats(view.state));
    previousVersion.current = sourceVersion;
  }, [value, sourceVersion, createState]);
  useEffect(() => {
    // While a newer request is pending, keep matching decorations in place.
    if (!closeIcon.current || !dismissPreview || oneboxHtml === undefined) return;
    viewRef.current?.setProps({ decorations: oneboxDecorations(oneboxHtml, dismissPreview, closeIcon.current) });
  }, [oneboxHtml, dismissPreview, editorClassName, placeholder, hasCodeBlockNodeView, hasMathNodeView]);
  useEffect(() => {
    viewRef.current?.setProps({
      attributes: {
        ...viewRef.current.props.attributes,
        ...(editorClassName ? { class: editorClassName } : {}),
        "data-placeholder": placeholder,
        "aria-label": placeholder,
        "aria-multiline": "true",
        role: "textbox",
      },
    });
  }, [placeholder, editorClassName]);
  useEffect(() => { viewRef.current?.setProps({ editable: () => !disabledRef.current }); }, [disabled]);
  useImperativeHandle(
    ref,
    () => ({
      markdownSelection: () => {
        const view = viewRef.current;
        return view ? readMarkdownSelection(view.state, valueRef.current) : undefined;
      },
      restoreMarkdownSelection: selection => {
        const view = viewRef.current;
        if (!view) return;
        view.dispatch(view.state.tr.setSelection(visualSelection(view.state, valueRef.current, selection)).scrollIntoView());
        view.focus();
      },
      groupImages: (mode) => {
        const view = viewRef.current;
        if (!view || versionRef.current === 0 || !view.editable) return false;
        const changed = groupAdjacentImages(mode)(view.state, view.dispatch, view);
        if (changed) view.focus();
        return changed;
      },
      focus: () => viewRef.current?.focus(),
      applyAction,
      insertMarkdown,
      insertMath: (source, display) => insertNode(visualMarkdownSchema.nodes[display ? "math_block" : "math_inline"].create({ source })),
      selectedCodeBlock,
      insertText,
      pasteText(text) { viewRef.current?.pasteText(text); },
      setBlock,
      insertTable,
      mentionCaretRect: () => {
        const view = viewRef.current;
        return view?.coordsAtPos(view.state.selection.head);
      },
      insertMention,
    }),
  );
  function currentMention(state: EditorState) {
    const { $from, empty } = state.selection;
    if (!empty || versionRef.current === 0 || $from.parent.type.spec.code ||
        $from.marks().some((mark) => mark.type.name === "code" || mark.type.name === "link")) return null;
    return mentionQuery($from.parent.textBetween(0, $from.parentOffset, "\0", "\0"));
  }
  function insertMention(id: string, username: string) {
    const view = viewRef.current;
    if (!view) return;
    const mention = currentMention(view.state);
    if (!mention) return;
    const end = view.state.selection.from;
    const node = visualMarkdownSchema.nodes.mention.create({ user: id, label: `@${username}` });
    view.dispatch(view.state.tr.replaceWith(end - mention.length, end, node).scrollIntoView());
    mentionRef.current?.(null);
    view.focus();
  }
  function run(command: Command) {
    const view = viewRef.current;
    if (!view) return;
    if (command(view.state, view.dispatch, view)) view.focus();
  }
  function ancestor(...names: string[]) {
    const view = viewRef.current;
    if (!view) return null;
    const { $from } = view.state.selection;
    for (let depth = $from.depth; depth > 0; depth--) {
      const node = $from.node(depth);
      if (names.includes(node.type.name))
        return { node, pos: $from.before(depth) };
    }
    return null;
  }
  function insertNode(node: ProseMirrorNode) {
    const view = viewRef.current;
    if (!view) return;
    const { from, to } = view.state.selection;
    view.dispatch(
      view.state.tr.replaceRangeWith(from, to, node).scrollIntoView(),
    );
    view.focus();
  }
  function insertMarkdown(markdown: string) {
    const view = viewRef.current;
    if (!view) return;
    const { from, to } = view.state.selection;
    view.dispatch(
      view.state.tr
        .replaceRange(from, to, parseVisualMarkdown(markdown).slice(0))
        .scrollIntoView(),
    );
    view.focus();
  }
  function selectedCodeBlock(language: string) {
    const view = viewRef.current;
    if (!view?.editable) return null;
    const { selection } = view.state;
    const block = selection instanceof NodeSelection ? { node: selection.node, pos: selection.from } : ancestor("code_block");
    if (!block || block.node.type.name !== "code_block" || String(block.node.attrs.params).trim().split(/\s+/, 1)[0] !== language) return null;
    const { node, pos } = block;
    if (!(selection instanceof NodeSelection) && selection.to >= pos + node.nodeSize) return null;
    return editableSource(view, node, pos);
  }
  function insertText(text: string) {
    const view = viewRef.current;
    if (!view) return;
    const { from, to } = view.state.selection;
    view.dispatch(view.state.tr.insertText(text, from, to).scrollIntoView());
    view.focus();
  }
  function setBlock(
    block: "paragraph" | "code_block" | `heading_${1 | 2 | 3 | 4 | 5 | 6}`,
  ) {
    if (block === "paragraph" || block === "code_block")
      run(setBlockType(visualMarkdownSchema.nodes[block]));
    else
      run(
        setBlockType(visualMarkdownSchema.nodes.heading, {
          level: Number(block.slice(-1)),
        }),
      );
  }
  function toggleList(name: "bullet_list" | "ordered_list") {
    const current = ancestor("bullet_list", "ordered_list");
    const item = visualMarkdownSchema.nodes.list_item;
    if (!current) {
      run(wrapInList(visualMarkdownSchema.nodes[name]));
      return;
    }
    if (current.node.type.name === name) {
      run(liftListItem(item));
      return;
    }
    const view = viewRef.current;
    if (!view) return;
    view.dispatch(
      view.state.tr.setNodeMarkup(
        current.pos,
        visualMarkdownSchema.nodes[name],
        name === "ordered_list" ? { order: 1 } : null,
      ),
    );
    view.focus();
  }
  function applyAction(action: EditorAction) {
    if (action === "bold") run(toggleMark(visualMarkdownSchema.marks.strong));
    else if (action === "italic")
      run(toggleMark(visualMarkdownSchema.marks.em));
    else if (action === "strike")
      run(toggleMark(visualMarkdownSchema.marks.strike));
    else if (action === "inlineCode")
      run(toggleMark(visualMarkdownSchema.marks.code));
    else if (action === "quote")
      run(
        ancestor("blockquote")
          ? lift
          : wrapIn(visualMarkdownSchema.nodes.blockquote),
      );
    else if (action === "code")
      setBlock(ancestor("code_block") ? "paragraph" : "code_block");
    else if (action === "bulletList") toggleList("bullet_list");
    else if (action === "orderedList") toggleList("ordered_list");
    else if (action === "horizontalRule")
      insertNode(visualMarkdownSchema.nodes.horizontal_rule.create());
    else insertNode(visualMarkdownSchema.nodes.hard_break.create());
  }
  function insertTable(rowsCount: number, columnsCount: number) {
    const view = viewRef.current;
    if (!view) return;
    const header = visualMarkdownSchema.nodes.table_header;
    const cell = visualMarkdownSchema.nodes.table_cell;
    const row = visualMarkdownSchema.nodes.table_row;
    const rows = [
      row.create(
        null,
        Array.from({ length: columnsCount }, () => header.create()),
      ),
      ...Array.from({ length: Math.max(0, rowsCount - 1) }, () =>
        row.create(
          null,
          Array.from({ length: columnsCount }, () => cell.create()),
        ),
      ),
    ];
    const table = visualMarkdownSchema.nodes.table.create(null, rows);
    const { from, to } = view.state.selection;
    let transaction = view.state.tr.replaceRangeWith(from, to, table);
    const selection = TextSelection.findFrom(
      transaction.doc.resolve(from),
      1,
      true,
    );
    if (selection) transaction = transaction.setSelection(selection);
    view.dispatch(transaction.scrollIntoView());
    view.focus();
  }
  return <>
    {dismissPreview && <span hidden><X ref={closeIcon} size={16} /></span>}
    <div ref={root} className="visual-markdown-editor" />
  </>;
});

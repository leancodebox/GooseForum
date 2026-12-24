import type { UserSearchHit } from "@gooseforum/client";
import { textareaCaretRect } from "./mention-anchor";
import { RenderedContent } from "../content/rendered-content";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@gooseforum/ui/components/select";
import { AttachmentChips, AttachmentEditor, type AttachmentEditorProps } from "./attachment-editor";
import {
  useMemo,
  useRef,
  useState,
  useEffect,
  useLayoutEffect,
  useId,
  type ChangeEvent,
  type ClipboardEvent as ReactClipboardEvent,
  type DragEvent as ReactDragEvent,
  type ReactNode,
} from "react";
import {
  Bold,
  ClipboardPaste,
  Code,
  Code2,
  Ellipsis,
  Eye,
  Heading,
  Image,
  Italic,
  Link,
  List,
  ListOrdered,
  MessageSquareQuote,
  Minus,
  Sigma,
  Strikethrough,
  Table2,
  Workflow,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@gooseforum/ui/components/badge";
import { Button } from "@gooseforum/ui/components/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@gooseforum/ui/components/dropdown-menu";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
  PopoverTrigger,
} from "@gooseforum/ui/components/popover";
import { Textarea } from "@gooseforum/ui/components/textarea";
import { ToggleGroup, ToggleGroupItem } from "@gooseforum/ui/components/toggle-group";
import { cn } from "@gooseforum/ui/lib/utils";
import { useGooseRuntime, useLatestRequest } from "@gooseforum/runtime";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
import {
  insertBlock,
  insertInline,
  markdownFence,
  markdownFromClipboard,
  mathMarkdown,
  selectedMarkdownFence,
  mentionMarkdown,
  sourceMentionQuery,
  analyzeVisualMarkdown,
} from "@gooseforum/markdown";
import { optimizeImage, validateImage } from "./image";
import { MermaidDialog } from "./mermaid-dialog";
import { mermaidNodeView } from "@gooseforum/ui/lib/mermaid-node-view";
import { codeBlockNodeView } from "./code-block-node-view";
import { editorCodeHighlighter } from "@gooseforum/ui/lib/editor-code-highlighter";
import { useMarkdownPreview } from "@gooseforum/ui/hooks/use-markdown-preview";
import { oneboxSession, type OneboxEditBase } from "./onebox-session";
export type { OneboxEditBase } from "./onebox-session";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { MathDialog } from "./math-dialog";
import { mathNodeView } from "@gooseforum/ui/lib/math-node-view";
import {
  VisualMarkdownEditor,
  type EditableCodeBlock,
  type EditorAction,
  type VisualMarkdownEditorHandle,
} from "./visual-markdown-editor";

type EditorMode = "visual" | "markdown";
type Selection = { start: number; end: number };
type SourceEdit = {
  mode: EditorMode;
  documentValue: string;
  initialSource?: string;
  apply(source: string): void;
  remove?(): void;
  restoreFocus?(): void;
};
const toolbar: Array<{ action: EditorAction; icon: typeof Bold }> = [
  { action: "bold", icon: Bold },
  { action: "italic", icon: Italic },
  { action: "strike", icon: Strikethrough },
  { action: "inlineCode", icon: Code },
  { action: "quote", icon: MessageSquareQuote },
  { action: "code", icon: Code2 },
  { action: "bulletList", icon: List },
  { action: "orderedList", icon: ListOrdered },
  { action: "horizontalRule", icon: Minus },
];

export function MarkdownComposer({
  value,
  editBase,
  onChange,
  minHeight = "min-h-80",
  toolbarPlacement = "top",
  actions,
  status,
  sourceVersion = 1,
  attachmentEditor,
  onImageBusy,
  submitting = false,
  mentionSuggestions = [],
}: {
  value: string;
  editBase?: OneboxEditBase;
  onChange(value: string): void;
  minHeight?: string;
  toolbarPlacement?: "top" | "bottom";
  actions?: ReactNode;
  status?: ReactNode;
  sourceVersion?: 0 | 1;
  attachmentEditor?: AttachmentEditorProps;
  onImageBusy?(busy: boolean): void;
  submitting?: boolean;
  mentionSuggestions?: UserSearchHit[];
}) {
  const { t } = useTranslation("site.publish");
  const { t: tServerMessage } = useTranslation("shared.serverMessages");
  const runtime = useGooseRuntime();
  const beginMentionRequest = useLatestRequest();
  const serverError = useServerErrorMessage();
  const { restriction: visualRestriction, oneboxKey } = useMemo(() => analyzeVisualMarkdown(value, sourceVersion), [value, sourceVersion]);
  const [selectedMode, setMode] = useState<EditorMode>(visualRestriction ? "markdown" : "visual");
  const mode = visualRestriction ? "markdown" : selectedMode;
  const [preview, setPreview] = useState(false);
  const posts = runtime.api.posts;
  const fullSource = preview ? value.trim() : "";
  const editPostId = editBase?.postId;
  const session = useMemo(() => oneboxSession(editBase?.content ?? "", editBase?.oneboxHtml ?? "", sourceVersion),
    [editPostId, editBase?.content, editBase?.oneboxHtml, sourceVersion]);
  const cached = session.lookup(oneboxKey);
  const scope = `${editPostId ?? 0}:${sourceVersion}`;
  const { result: previewResult, retry: retryPreview } = useMarkdownPreview(
    fullSource && `${scope}:${fullSource}`,
    signal => posts.preview(fullSource, sourceVersion, signal, undefined, editPostId),
  );
  const { result: cards } = useMarkdownPreview(
    !preview && mode === "visual" && cached.missing ? `${scope}:${oneboxKey}` : "",
    signal => posts.preview(value, sourceVersion, signal, true, editPostId), 550,
  );
  useEffect(() => {
    const response = preview ? previewResult : cards;
    if (response?.status === "ready") session.remember(response.html);
  }, [session, preview, previewResult, cards]);
  const [diagram, setDiagram] = useState<SourceEdit | null>(null);
  const [formula, setFormula] = useState<(SourceEdit & { display: boolean }) | null>(null);
  const [imageLayout, setImageLayout] = useState("individual");
  const [uploading, setUploading] = useState(false);
  const [uploadProgress, setUploadProgress] = useState<[number, number]>([
    0, 0,
  ]);
  const internalImageDrag = useRef(false);
  const [dragging, setDragging] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const textarea = useRef<HTMLTextAreaElement>(null);
  const visual = useRef<VisualMarkdownEditorHandle>(null);
  const oneboxHtml = cards?.status === "ready" ? cards.html : cached.html;
  const notices = useMemo(() => {
    if (!oneboxHtml?.includes("onebox-notice")) return [];
    const template = document.createElement("template");
    template.innerHTML = oneboxHtml;
    return Array.from(template.content.querySelectorAll(".onebox-notice"), node => node.textContent);
  }, [oneboxHtml]);
  function openVisualDiagram(current?: EditableCodeBlock | null, trigger?: HTMLButtonElement) {
    setDiagram({
      mode: "visual", documentValue: value, initialSource: current?.source,
      apply: current?.replace ?? ((source) => visual.current?.insertMarkdown(markdownFence(source, "mermaid"))),
      remove: current?.remove,
      restoreFocus: trigger ? () => {
        if (trigger.isConnected) trigger.focus();
        else visual.current?.focus();
      } : undefined,
    });
  }
  const openVisualDiagramRef = useRef(openVisualDiagram);
  useLayoutEffect(() => { openVisualDiagramRef.current = openVisualDiagram; });
  function editVisualFormula(current: EditableCodeBlock, display: boolean, trigger: HTMLButtonElement) {
    setFormula({
      display, mode: "visual", documentValue: value, initialSource: current.source,
      apply: current.replace, remove: current.remove,
      restoreFocus: () => {
        if (trigger.isConnected) trigger.focus();
        else visual.current?.focus();
      },
    });
  }
  const editVisualFormulaRef = useRef(editVisualFormula);
  useLayoutEffect(() => { editVisualFormulaRef.current = editVisualFormula; });
  const pendingSelection = useRef<Selection | undefined>(undefined);
  const [query, setQuery] = useState<string | null>(null);
  const [candidateResult, setCandidateResult] = useState<{
    query: string | null;
    items: UserSearchHit[];
  }>({ query: null, items: [] });
  const candidates = query === "" ? mentionSuggestions : candidateResult.query === query ? candidateResult.items : [];
  const candidateLoading = Boolean(query) && candidateResult.query !== query;
  const [candidateIndex, setCandidateIndex] = useState(0);
  const mentionSelection = useRef<Selection | null>(null);
  useEffect(() => {
    if (!query || sourceVersion === 0) return;
    const isCurrent = beginMentionRequest();
    const timer = setTimeout(() => {
      void runtime.api.users.mentions(query)
        .then((items) => { if (isCurrent()) setCandidateResult({ query, items }); })
        .catch(() => { if (isCurrent()) setCandidateResult({ query, items: [] }); });
    }, 200);
    return () => { clearTimeout(timer); };
  }, [beginMentionRequest, query, sourceVersion, runtime]);
  const mentionListId = useId();
  const mentionAnchor = useRef<HTMLSpanElement>(null);
  const mentionList = useRef<HTMLDivElement>(null);
  const editorArea = useRef<HTMLDivElement>(null);
  const mentionOpen = query !== null && !preview && sourceVersion === 1;
  useLayoutEffect(() => {
    if (!mentionOpen) return;
    function place() {
      const anchor = mentionAnchor.current;
      const area = editorArea.current;
      if (!anchor || !area) return;
      const caret = mode === "markdown" && textarea.current ? textareaCaretRect(textarea.current) : visual.current?.mentionCaretRect();
      if (!caret) return;
      const box = area.getBoundingClientRect();
      anchor.style.left = (caret.left - box.left - area.clientLeft) + "px";
      anchor.style.top = (caret.top - box.top - area.clientTop) + "px";
      anchor.style.height = Math.max(1, caret.bottom - caret.top) + "px";
    }
    place();
    document.addEventListener("selectionchange", place);
    window.addEventListener("resize", place);
    window.addEventListener("scroll", place, true);
    return () => {
      document.removeEventListener("selectionchange", place);
      window.removeEventListener("resize", place);
      window.removeEventListener("scroll", place, true);
    };
  }, [mentionOpen, value, mode]);
  useLayoutEffect(() => {
    if (!mentionOpen) return;
    const editor = textarea.current ?? editorArea.current?.querySelector<HTMLElement>('[contenteditable="true"]');
    if (!editor) return;
    editor.setAttribute("aria-controls", mentionListId);
    editor.setAttribute("aria-autocomplete", "list");
    if (candidateIndex < candidates.length) editor.setAttribute("aria-activedescendant", mentionListId + "-" + candidateIndex);
    return () => {
      editor.removeAttribute("aria-controls");
      editor.removeAttribute("aria-autocomplete");
      editor.removeAttribute("aria-activedescendant");
    };
  }, [mentionOpen, mentionListId, candidateIndex, candidates.length, mode]);
  useEffect(() => {
    const list = mentionList.current;
    const item = list?.querySelector<HTMLElement>('[aria-selected="true"]');
    if (!list || !item) return;
    if (item.offsetTop < list.scrollTop) list.scrollTop = item.offsetTop;
    else if (item.offsetTop + item.offsetHeight > list.scrollTop + list.clientHeight) {
      list.scrollTop = item.offsetTop + item.offsetHeight - list.clientHeight;
    }
  }, [candidateIndex]);
  function updateQuery(next: string | null) {
    setQuery(next);
    if (next !== query) setCandidateIndex(0);
  }
  function updateMention(target: HTMLTextAreaElement) {
    if (sourceVersion === 0 || target.selectionStart !== target.selectionEnd) { updateQuery(null); return; }
    const end = target.selectionStart;
    const match = sourceMentionQuery(target.value, end);
    mentionSelection.current = match ? { start: end - match.length, end } : null;
    updateQuery(match?.query ?? null);
  }
  function selectMention(user: { id: string; username: string }) {
    if (mode === "visual") visual.current?.insertMention(user.id, user.username);
    else {
      const selection = mentionSelection.current;
      if (!selection) return;
      const text = mentionMarkdown(user.id, user.username);
      replace({ value: value.slice(0, selection.start) + text + value.slice(selection.end), start: selection.start + text.length, end: selection.start + text.length });
    }
    updateQuery(null);
  }
  function mentionKey(event: {
    key: string;
    isComposing?: boolean;
    keyCode?: number;
    nativeEvent?: { isComposing?: boolean; keyCode?: number };
    preventDefault(): void;
  }) {
    if (sourceVersion === 0 || query === null || event.isComposing || event.nativeEvent?.isComposing || event.keyCode === 229 || event.nativeEvent?.keyCode === 229) return false;
    if (event.key === "Escape") { event.preventDefault(); updateQuery(null); return true; }
    if (!candidates.length) return false;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setCandidateIndex((index) => (index + (event.key === "ArrowDown" ? 1 : -1) + candidates.length) % candidates.length);
      return true;
    }
    if (event.key === "Enter") {
      event.preventDefault();
      selectMention(candidates[candidateIndex] ?? candidates[0]);
      return true;
    }
    return false;
  }

  function updateMode(next: string) {
    if (!next) return;
    if (next === "preview") {
      setError("");
      setPreview(true);
      updateQuery(null);
      return;
    }
    if (next === "visual" && visualRestriction) {
      setError(t("visualUnsupportedSyntax"));
      return;
    }
    setError("");
    setPreview(false);
    setMode(next as EditorMode);
    updateQuery(null);
    requestAnimationFrame(() => {
      if (next === "visual") visual.current?.focus();
      else textarea.current?.focus();
      if (preview && docked) scrollArea.current?.scrollTo(0, editScroll.current);
    });
  }
  function replace(next: { value: string; start: number; end: number }) {
    pendingSelection.current = next;
    onChange(next.value);
    requestAnimationFrame(() => {
      const target = textarea.current;
      const selection = pendingSelection.current;
      if (!target || !selection) return;
      target.focus();
      target.setSelectionRange(selection.start, selection.end);
      pendingSelection.current = undefined;
    });
  }
  function selected() {
    const target = textarea.current;
    return {
      start: target?.selectionStart || 0,
      end: target?.selectionEnd || 0,
    };
  }
  function apply(action: EditorAction) {
    if (mode === "visual") {
      visual.current?.applyAction(action);
      return;
    }
    const { start, end } = selected();
    const placeholder = t(
      `placeholder.${action === "bulletList" || action === "orderedList" ? "listItem" : action === "quote" ? "quote" : action === "bold" || action === "italic" || action === "strike" ? action : "link"}`,
    );
    if (action === "bold")
      replace(insertInline(value, start, end, "**", "**", placeholder));
    else if (action === "italic")
      replace(insertInline(value, start, end, "*", "*", placeholder));
    else if (action === "strike")
      replace(insertInline(value, start, end, "~~", "~~", placeholder));
    else if (action === "inlineCode")
      replace(insertInline(value, start, end, "`", "`", "code"));
    else if (action === "quote")
      replace(
        insertBlock(
          value,
          start,
          end,
          `> ${value.slice(start, end) || placeholder}`,
        ),
      );
    else if (action === "code")
      replace(
        insertBlock(
          value,
          start,
          end,
          `\`\`\`\n${value.slice(start, end) || "code"}\n\`\`\``,
        ),
      );
    else if (action === "bulletList" || action === "orderedList")
      replace(
        insertBlock(
          value,
          start,
          end,
          `${action === "bulletList" ? "-" : "1."} ${value.slice(start, end) || placeholder}`,
        ),
      );
    else if (action === "horizontalRule")
      replace(insertBlock(value, start, end, "---"));
    else replace(insertInline(value, start, end, "  \n", "", ""));
  }
  function insertMarkdown(markdown: string) {
    if (mode === "visual") visual.current?.insertMarkdown(markdown);
    else {
      const { start, end } = selected();
      replace(insertBlock(value, start, end, markdown));
    }
  }
  function openDiagram() {
    if (mode === "visual") {
      openVisualDiagram(visual.current?.selectedCodeBlock("mermaid"));
      return;
    }
    const field = textarea.current;
    if (!field) return;
    const { value: source, selectionStart: start, selectionEnd: end } = field;
    const current = selectedMarkdownFence(source, start, end, "mermaid", sourceVersion);
    setDiagram({
      mode, documentValue: value, initialSource: current?.source,
      apply(next) {
        if (current && current.source === next) return;
        replace(current?.replace(next) ?? insertBlock(source, start, end, markdownFence(next, "mermaid")));
      },
      remove: current ? () => replace(current.remove()) : undefined,
    });
  }
  function insertFormula(display: boolean) {
    if (mode === "visual") {
      setFormula({ display, mode, documentValue: value, apply: (source) => visual.current?.insertMath(source, display) });
      return;
    }
    const field = textarea.current;
    if (!field) return;
    const { value: source, selectionStart: start, selectionEnd: end } = field;
    setFormula({
      display, mode, documentValue: value, initialSource: source.slice(start, end).trim() || undefined,
      apply(next) {
        const markdown = mathMarkdown(next, display);
        if (display) { replace(insertBlock(source, start, end, markdown)); return; }
        const before = source.slice(0, start);
        const after = source.slice(end);
        const inline = `${before.endsWith("$") ? " " : ""}${markdown}${/^[\d$]/.test(after) ? " " : ""}`;
        const cursor = start + inline.length;
        replace({ value: before + inline + after, start: cursor, end: cursor });
      },
    });
  }
  function insertLink() {
    if (mode === "visual")
      visual.current?.insertMarkdown(`[${t("placeholder.link")}](https://)`);
    else {
      const { start, end } = selected();
      replace(
        insertInline(
          value,
          start,
          end,
          "[",
          "](https://)",
          t("placeholder.link"),
        ),
      );
    }
  }
  function setHeading(level: number) {
    if (mode === "visual")
      visual.current?.setBlock(
        level === 0
          ? "paragraph"
          : (`heading_${level}` as `heading_${1 | 2 | 3 | 4 | 5 | 6}`),
      );
    else {
      const { start, end } = selected();
      const lineStart = value.lastIndexOf("\n", start - 1) + 1;
      const nextBreak = value.indexOf("\n", end);
      const lineEnd = nextBreak < 0 ? value.length : nextBreak;
      const prefix = level ? `${"#".repeat(level)} ` : "";
      const replacement = value
        .slice(lineStart, lineEnd)
        .split("\n")
        .map((line) =>
          line.trim() ? `${prefix}${line.replace(/^#{1,6}\s+/, "")}` : line,
        )
        .join("\n");
      replace({
        value: `${value.slice(0, lineStart)}${replacement}${value.slice(lineEnd)}`,
        start: lineStart,
        end: lineStart + replacement.length,
      });
    }
  }
  function insertTable() {
    const markdown = "|   |   |\n| --- | --- |\n|   |   |";
    if (mode === "visual") visual.current?.insertTable(2, 2);
    else insertMarkdown(markdown);
  }
  // Uploads can outlive the current text, selection and even the editor mode.
  const insertUploaded = useRef(insertMarkdown);
  useLayoutEffect(() => { insertUploaded.current = insertMarkdown; });

  async function upload(files: File[]) {
    const images = files.filter((file) => file.type.startsWith("image/"));
    if (!images.length || uploading || submitting) return;
    setUploading(true);
    onImageBusy?.(true);
    try {
      await uploadImages(images);
    } finally {
      setUploading(false);
      onImageBusy?.(false);
    }
  }
  async function uploadImages(images: File[]) {
    setUploadProgress([0, images.length]);
    setMessage("");
    setError("");
    const inserted: string[] = [];
    const failures: string[] = [];
    for (const [index, file] of images.entries()) {
      if (!validateImage(file))
        failures.push(`${file.name}: ${t("imageTooLarge")}`);
      else {
        try {
          const optimized = await optimizeImage(file);
          const url = await runtime.api.uploads.image(optimized);
          const alt =
            file.name
              .replace(/\.[^.]+$/, "")
              .replace(/[[\]\n\r]/g, " ")
              .trim() || "image";
          inserted.push(`![${alt}](${url})`);
        } catch (reason) {
          failures.push(
            `${file.name}: ${serverError(reason, t("noUploadableImages"))}`,
          );
        }
      }
      setUploadProgress([index + 1, images.length]);
    }
    if (inserted.length) {
      insertUploaded.current(inserted.length > 1 && imageLayout !== "individual" && sourceVersion === 1
        ? `[gallery mode="${imageLayout}"]\n${inserted.join("\n")}\n[/gallery]`
        : inserted.join("\n"));
      setMessage(
        t(inserted.length > 1 ? "imagesInserted" : "imageInserted", {
          count: inserted.length,
        }),
      );
    }
    if (failures.length) setError(failures.slice(0, 3).join("；"));
  }
  async function handleInput(event: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(event.target.files || []);
    event.target.value = "";
    await upload(files);
  }
  const [plainPaste, setPlainPaste] = useState(false);
  const plainShortcut = useRef(false);
  function handlePasteData(data: DataTransfer, preventDefault: () => void) {
    const textOnly = plainPaste || plainShortcut.current;
    plainShortcut.current = false;
    if (textOnly) {
      // The textarea already pastes plain text with native selection and undo.
      const text = data.getData("text/plain");
      if (mode === "visual" || !text) preventDefault();
      if (mode === "visual" && text) visual.current?.pasteText(text);
      return;
    }
    const files = Array.from(data.items)
      .filter((item) => item.kind === "file" && item.type.startsWith("image/"))
      .map((item) => item.getAsFile())
      .filter((file): file is File => Boolean(file));
    if (files.length) {
      preventDefault();
      void upload(files);
      return;
    }
    const plain = data.getData("text/plain").trim();
    if (/^https?:\/\/[^\s<>]+$/.test(plain)) {
      if (mode === "visual") {
        preventDefault();
        visual.current?.insertText(plain);
      }
      return;
    }
    const markdown = markdownFromClipboard(data);
    if (markdown) {
      preventDefault();
      insertMarkdown(markdown);
    }
  }
  function handlePaste(event: ReactClipboardEvent) {
    handlePasteData(event.clipboardData, () => event.preventDefault());
  }
  function isInternalDrop(data: DataTransfer) {
    return internalImageDrag.current || Array.from(data.types).includes("application/x-goose-editor-image");
  }
  function handleDrop(event: ReactDragEvent) {
    setDragging(false);
    if (event.defaultPrevented || isInternalDrop(event.dataTransfer)) return;
    const files = Array.from(event.dataTransfer.files).filter((file) =>
      file.type.startsWith("image/"),
    );
    if (!files.length) return;
    event.preventDefault();
    void upload(files);
  }

  const docked = toolbarPlacement === "bottom";
  const [formats, setFormats] = useState<EditorAction[]>([]);
  const [moreOpen, setMoreOpen] = useState(false);
  const [imagesOpen, setImagesOpen] = useState(false);
  const scrollArea = useRef<HTMLDivElement>(null);
  const editScroll = useRef(0);
  function togglePreview() {
    if (!preview) {
      editScroll.current = scrollArea.current?.scrollTop ?? 0;
      updateMode("preview");
      scrollArea.current?.scrollTo(0, 0);
    } else {
      updateMode(mode);
    }
  }

  const heading = (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          title={t("toolbar.headingMenu")} aria-label={t("toolbar.headingMenu")}
        >
          <Heading />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-44">
        <Button
          variant="ghost"
          size="sm"
          className="w-full justify-start"
          onClick={() => setHeading(0)}
        >
          {t("toolbar.paragraph")}
        </Button>
        {[1, 2, 3, 4, 5, 6].map((level) => (
          <Button
            key={level}
            variant="ghost"
            size="sm"
            className="w-full justify-start"
            onClick={() => setHeading(level)}
          >
            H{level}
          </Button>
        ))}
      </PopoverContent>
    </Popover>
  );
  const linkTool = (
    <Button type="button" variant="ghost" size="icon-sm" title={t("toolbar.link")} aria-label={t("toolbar.link")} onClick={insertLink}>
      <Link />
    </Button>
  );
  const extraTools = (
    <>
      <Button
        type="button" variant="ghost" size="icon-sm"
        title={t("pastePlain")} aria-label={t("pastePlain")} aria-pressed={plainPaste}
        className="aria-pressed:bg-muted aria-pressed:text-primary"
        onMouseDown={event => event.preventDefault()}
        onClick={() => {
          setPlainPaste(current => !current);
          setMoreOpen(false);
          if (mode === "visual") visual.current?.focus();
          else textarea.current?.focus();
        }}
      >
        <ClipboardPaste />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        title={t("toolbar.table")}
        aria-label={t("toolbar.table")}
        onClick={() => { setMoreOpen(false); insertTable(); }}
      >
        <Table2 />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        title={t("toolbar.mermaid")}
        aria-label={t("toolbar.mermaid")}
        aria-haspopup="dialog"
        disabled={preview}
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => { setMoreOpen(false); openDiagram(); }}
      >
        <Workflow />
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" variant="ghost" size="icon-sm" title={t("math.title")} aria-label={t("math.title")} disabled={preview}>
            <Sigma />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" onCloseAutoFocus={(event) => event.preventDefault()}>
          <DropdownMenuItem onSelect={() => { setMoreOpen(false); insertFormula(false); }}>{t("math.inline")}</DropdownMenuItem>
          <DropdownMenuItem onSelect={() => { setMoreOpen(false); insertFormula(true); }}>{t("math.block")}</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  );
  const images = (
    <>
      <label
        className={cn("inline-flex size-7 cursor-pointer items-center justify-center rounded-lg hover:bg-muted", docked && "w-full justify-start gap-2 px-2 text-sm")}
        title={t("uploadImageTitle")}
      >
        <Image className="size-4" />
        <span className={docked ? undefined : "sr-only"}>{t("uploadImageTitle")}</span>
        <input
          type="file"
          accept="image/*"
          multiple
          className="sr-only"
          disabled={uploading || submitting}
          onChange={(event) => { setImagesOpen(false); void handleInput(event); }}
        />
      </label>
      {sourceVersion === 1 ? (
        <Select value={imageLayout} disabled={uploading} onValueChange={setImageLayout}>
          <SelectTrigger size="sm" className="gap-1 px-2" aria-label={t("imageLayout")} title={t("imageLayout")}><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="individual">{t("imageIndividual")}</SelectItem>
            <SelectItem value="grid">{t("imageGridShort")}</SelectItem>
            <SelectItem value="carousel">{t("imageCarouselShort")}</SelectItem>
          </SelectContent>
        </Select>
      ) : null}
      {sourceVersion === 1 && mode === "visual" && !preview ? (
        <Button type="button" variant="outline" size="sm" className="px-2" aria-label={t("groupImages")} title={t("groupImagesHint")}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => {
            setImagesOpen(false);
            if (visual.current?.groupImages(imageLayout === "carousel" ? "carousel" : "grid")) setMessage("");
            else setMessage(t("groupImagesHint"));
          }}>{t("groupImagesShort")}</Button>
      ) : null}
    </>
  );
  const uploadStatus = (
    <>
      {uploading ? (
        <Badge variant="secondary">
          {t(
            uploadProgress[1] > 1 ? "processingImages" : "processingImage",
            { done: uploadProgress[0], total: uploadProgress[1] },
          )}
        </Badge>
      ) : null}
    </>
  );
  function formatTool({ action, icon: Icon }: typeof toolbar[number], className?: string) {
    return (
      <Button key={action} type="button" variant="ghost" size="icon-sm"
        className={cn("aria-pressed:bg-muted aria-pressed:text-primary", className)}
        title={t(`toolbar.${action}`)} aria-label={t(`toolbar.${action}`)}
        aria-pressed={mode === "visual" && action !== "horizontalRule" ? formats.includes(action) : undefined}
        onMouseDown={event => event.preventDefault()} onClick={() => { setMoreOpen(false); apply(action); }}>
        <Icon />
      </Button>
    );
  }

  const divider = <span className="mx-1 h-4 w-px shrink-0 bg-border max-sm:hidden" />;
  const toolbarRow = docked ? (
    <div data-slot="markdown-composer-toolbar" className="shrink-0 border-t bg-background pb-[env(safe-area-inset-bottom)]">
      <div inert={preview} className={cn("flex h-11 items-center gap-0.5 px-2 text-muted-foreground max-sm:justify-between max-sm:[&>button]:size-8 sm:gap-1 sm:px-4", preview && "opacity-40")}>
        <div className="max-sm:hidden">{heading}</div>
        {toolbar.map(tool => {
          if (tool.action === "horizontalRule") return null;
          const mobile = ["bold", "italic", "quote", "code"].includes(tool.action);
          return tool.action === "inlineCode" ? <div key={tool.action} className="hidden items-center sm:flex">{divider}{formatTool(tool)}</div>
            : formatTool(tool, mobile ? undefined : "max-sm:hidden");
        })}
        {divider}
        {linkTool}
        <Popover open={imagesOpen} onOpenChange={setImagesOpen}>
          <PopoverTrigger asChild>
            <Button type="button" variant="ghost" size="icon-sm" title={t("uploadImageTitle")} aria-label={t("uploadImageTitle")}>
              {uploading ? <Spinner /> : <Image />}
            </Button>
          </PopoverTrigger>
          <PopoverContent side="top" className="flex w-52 flex-wrap items-center gap-2 p-2">{images}</PopoverContent>
        </Popover>
        {attachmentEditor && <AttachmentEditor compact {...attachmentEditor} />}
        <Popover open={moreOpen} onOpenChange={setMoreOpen}>
          <PopoverTrigger asChild>
            <Button type="button" variant="ghost" size="icon-sm" title={t("moreTools")} aria-label={t("moreTools")}><Ellipsis /></Button>
          </PopoverTrigger>
          <PopoverContent side="top" className="grid w-fit grid-cols-5 gap-1 p-2" onCloseAutoFocus={event => event.preventDefault()}>
            <div className="contents sm:hidden">
              {heading}
              {toolbar.filter(tool => ["strike", "inlineCode", "bulletList", "orderedList"].includes(tool.action)).map(tool => formatTool(tool))}
            </div>
            {toolbar.filter(tool => tool.action === "horizontalRule").map(tool => formatTool(tool))}
            {extraTools}
          </PopoverContent>
        </Popover>
      </div>
      <div className="flex h-13 items-center justify-between gap-1 border-t bg-muted/25 px-2 sm:px-5">
        <div className="flex min-w-0 items-center gap-1 sm:gap-2">
          <ToggleGroup type="single" value={preview ? "" : mode} size="sm" spacing={1} onValueChange={updateMode}
            className="rounded-lg bg-muted p-0.5 text-muted-foreground [&>[data-state=on]]:bg-background [&>[data-state=on]]:text-foreground [&>[data-state=on]]:shadow-sm">
            <ToggleGroupItem value="visual" className="px-2">{t("visualMode")}</ToggleGroupItem>
            <ToggleGroupItem value="markdown" className="px-2" aria-label={t("markdownMode")} title={t("markdownMode")}>
              <span className="sm:hidden">MD</span><span className="max-sm:hidden">Markdown</span>
            </ToggleGroupItem>
          </ToggleGroup>
          <Button variant="ghost" size="sm" className="shrink-0 text-muted-foreground aria-pressed:bg-muted aria-pressed:text-foreground"
            aria-label={t("preview")} title={t("preview")} aria-pressed={preview} onClick={togglePreview}>
            <Eye /><span className="max-sm:sr-only">{t("preview")}</span>
          </Button>
        </div>
        <div className="flex shrink-0 items-center gap-2">{actions}</div>
      </div>
    </div>
  ) : (
    <div data-slot="markdown-composer-toolbar" className="mb-2 flex flex-wrap items-center gap-1.5">
      <div className="flex flex-wrap items-center gap-1">
        {heading}
        {toolbar.map(tool => formatTool(tool))}
        {linkTool}
        {extraTools}
        {images}
        {uploadStatus}
      </div>
      <div className="ml-auto flex items-center gap-1">
        <ToggleGroup
          type="single"
          value={preview ? "preview" : mode}
          variant="outline"
          size="sm"
          spacing={0}
          className={cn(
            "[&>[data-state=on]]:border-primary [&>[data-state=on]]:bg-primary [&>[data-state=on]:hover]:bg-primary [&>[data-state=on]]:text-primary-foreground",
            // At zero spacing, the previous button draws the shared border.
            "[&>:has(+[data-state=on])]:border-r-primary",
          )}
          onValueChange={updateMode}
        >
          <ToggleGroupItem value="visual">{t("visualMode")}</ToggleGroupItem>
          <ToggleGroupItem value="markdown" aria-label={t("markdownMode")} title={t("markdownMode")}>
            MD
          </ToggleGroupItem>
          <ToggleGroupItem value="preview">
            <Eye data-icon="inline-start" aria-hidden="true" />
            {t("preview")}
          </ToggleGroupItem>
        </ToggleGroup>
        {actions}
      </div>
    </div>
  );

  return (
    <div
      className={cn(
        toolbarPlacement === "bottom" && "flex h-full min-h-0 flex-col",
      )}
    >
      {toolbarPlacement === "top" ? toolbarRow : null}
      {diagram && <MermaidDialog
        initialSource={diagram.initialSource}
        documentChanged={diagram.documentValue !== value || diagram.mode !== mode}
        onApply={(source) => { diagram.apply(source); setDiagram(null); }}
        onDelete={diagram.remove ? () => { diagram.remove?.(); setDiagram(null); } : undefined}
        onClose={() => setDiagram(null)}
        onRestoreFocus={diagram.restoreFocus ?? (() => mode === "visual" ? visual.current?.focus() : textarea.current?.focus())}
      />}
      {formula && <MathDialog
        display={formula.display}
        initialSource={formula.initialSource}
        documentChanged={formula.documentValue !== value || formula.mode !== mode}
        onApply={(source) => { formula.apply(source); setFormula(null); }}
        onDelete={formula.remove ? () => { formula.remove?.(); setFormula(null); } : undefined}
        onClose={() => setFormula(null)}
        onRestoreFocus={formula.restoreFocus ?? (() => mode === "visual" ? visual.current?.focus() : textarea.current?.focus())}
      />}
      <div
        ref={scrollArea}
        className={cn(
          docked && "flex min-h-0 flex-1 flex-col overflow-auto overscroll-contain px-3 sm:px-5",
        )}
      >
        <div
          ref={editorArea}
          className={cn(
            "relative",
            docked ? "flex-1 cursor-text" : "rounded-lg border bg-background px-3",
            dragging && "ring-2 ring-primary",
          )}
          onClick={event => {
            if (docked && !preview && event.target === event.currentTarget) {
              if (mode === "visual") visual.current?.focus();
              else textarea.current?.focus();
            }
          }}
          onDragStartCapture={(event) => {
            if (!(event.target instanceof HTMLImageElement)) return;
            internalImageDrag.current = true;
            event.dataTransfer.setData("application/x-goose-editor-image", "1");
          }}
          onDragEndCapture={() => { internalImageDrag.current = false; setDragging(false); }}
          onPointerDownCapture={() => { internalImageDrag.current = false; }}
          onPointerUpCapture={() => { internalImageDrag.current = false; }}
          onDragOver={(event) => {
            if (isInternalDrop(event.dataTransfer)) return;
            if (
              Array.from(event.dataTransfer.items).some((item) =>
                item.type.startsWith("image/"),
              )
            ) {
              event.preventDefault();
              setDragging(true);
            }
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={handleDrop}
        >
          {dragging ? (
            <div className="pointer-events-none absolute inset-0 grid place-items-center bg-primary/10 font-semibold text-primary">
              {t("dropToUpload")}
            </div>
          ) : null}
          {preview ? (
            value.trim() ? (
              <div
                data-slot="markdown-composer-preview"
                className={cn(
                  "markdown-composer-preview px-1 py-4",
                  minHeight,
                )}
              >
                {previewResult?.status === "ready" ? (
                  <RenderedContent className="markdown-composer-content" html={previewResult.html} previewImages />
                ) : previewResult?.status === "error" ? (
                  <div className="flex items-center gap-2">
                    <p role="alert">{serverError(previewResult.error, tServerMessage("common.operation.failed"))}</p>
                    <Button type="button" variant="outline" size="sm" onClick={retryPreview}>{t("localDraft.retry")}</Button>
                  </div>
                ) : <Spinner aria-label={t("preview")} />}
              </div>
            ) : (
              <p
                data-slot="markdown-composer-preview"
                className={cn(
                  "markdown-composer-content typeset typeset-forum px-1 py-4 text-muted-foreground",
                  minHeight,
                )}
              >
                {t("emptyPreview")}
              </p>
            )
          ) : null}
          <div hidden={preview}
            onKeyDownCapture={event => {
              plainShortcut.current = (event.ctrlKey || event.metaKey) && event.shiftKey && event.key.toLowerCase() === "v";
            }}
            onKeyUpCapture={() => { plainShortcut.current = false; }}
            onBlurCapture={() => { plainShortcut.current = false; }}
          >
            {mode === "visual" ? (
              <VisualMarkdownEditor
                oneboxHtml={oneboxHtml}
                dismissPreview={t("dismissPreview")}
                taskCheckboxLabel={t("taskCheckbox")}
                mathNodeView={(context) => mathNodeView(
                  context,
                  { edit: t("math.edit"), remove: t("math.delete") },
                  (block, display, trigger) => editVisualFormulaRef.current(block, display, trigger),
                )}
                codeBlockNodeView={(context) => mermaidNodeView(
                  context,
                  { edit: t("mermaid.edit"), remove: t("mermaid.delete"), rendering: t("mermaid.rendering"), error: t("mermaid.error") },
                  (block, trigger) => openVisualDiagramRef.current(block, trigger),
                ) ?? codeBlockNodeView(context, { language: t("codeLanguage"), plainText: t("plainText") })}
                highlightCodeBlock={editorCodeHighlighter}
                galleryLabels={{ grid: t("imageGrid"), carousel: t("imageCarousel"), ungroup: t("ungroupImages"), moveBefore: t("moveImageBefore"), moveAfter: t("moveImageAfter"), previous: t("imagePrevious"), next: t("imageNext"), moveOut: t("moveImageOut") }}
                ref={visual}
                value={value}
                onChange={onChange}
                sourceVersion={sourceVersion}
                onMentionQuery={updateQuery}
                onMentionKeyDown={mentionKey}
                onFormatsChange={next => setFormats(old => old.join() === next.join() ? old : next)}
                placeholder={t(docked ? "writeSomething" : "visualPlaceholder")}
                onPaste={(event) => {
                  if (event.clipboardData)
                    handlePasteData(event.clipboardData, () =>
                      event.preventDefault(),
                    );
                }}
                onDrop={(event) => {
                  setDragging(false);
                  const files = Array.from(event.dataTransfer?.files || []).filter(
                    (file) => file.type.startsWith("image/"),
                  );
                  if (event.defaultPrevented || !event.dataTransfer || isInternalDrop(event.dataTransfer) || !files.length) return;
                  event.preventDefault();
                  void upload(files);
                }}
              />
            ) : (
              <Textarea
                ref={textarea}
                value={value}
                onChange={(event) => {onChange(event.target.value);updateMention(event.target);}}
                onSelect={(event)=>updateMention(event.currentTarget)}
                onPaste={handlePaste}
                onKeyDown={(event) => {
                  if(mentionKey(event))return;
                  if (!(event.ctrlKey || event.metaKey)) return;
                  const key = event.key.toLowerCase();
                  if (key === "b" || key === "i" || key === "k") {
                    event.preventDefault();
                    if (key === "k") insertLink();
                    else apply(key === "b" ? "bold" : "italic");
                  }
                }}
                className={cn(
                  "markdown-composer-content typeset typeset-forum resize-none rounded-none border-0 px-1 py-4 shadow-none focus-visible:ring-0",
                  minHeight,
                )}
                placeholder={t(docked ? "writeSomething" : "bodyPlaceholder")}
              />
            )}
            {mode === "visual" && notices.map((notice, index) => (
              <span key={index} className="onebox-notice" role="status">{notice}</span>
            ))}
          </div>
          {mentionOpen && <Popover open onOpenChange={open => { if (!open) updateQuery(null); }}>
            <PopoverAnchor asChild><span ref={mentionAnchor} aria-hidden className="pointer-events-none absolute w-px" /></PopoverAnchor>
            <PopoverContent ref={mentionList} align="start" collisionPadding={8} hideWhenDetached
              className="z-[100] max-h-[min(15rem,var(--radix-popover-content-available-height))] w-56 max-w-[calc(100vw-1rem)] gap-0 overflow-y-auto p-1"
              id={mentionListId} role="listbox" aria-label={t("mentionUsers")}
              onOpenAutoFocus={event => event.preventDefault()} onCloseAutoFocus={event => event.preventDefault()}
              onInteractOutside={event => { if (editorArea.current?.contains(event.target as Node)) event.preventDefault(); }}>
              {candidates.length ? candidates.map((user, index) =>
                <button key={user.id} id={mentionListId + "-" + index} type="button" tabIndex={-1} role="option" aria-selected={index === candidateIndex}
                  className={cn("w-full truncate rounded px-2 py-1.5 text-left text-sm hover:bg-muted", index === candidateIndex && "bg-muted")}
                  onMouseDown={event => event.preventDefault()} onClick={() => selectMention(user)}>{user.nickname && user.nickname !== user.username && <span className="mr-1.5">{user.nickname}</span>}@{user.username}</button>
              ) : <p role="status" className="px-2 py-1.5 text-sm text-muted-foreground">{t(!query ? "mentionPrompt" : candidateLoading ? "mentionLoading" : "mentionEmpty")}</p>}
            </PopoverContent>
          </Popover>}

        </div>
        {error ? <p className="mt-2 text-sm text-destructive">{error}</p> : null}
        {message ? <p className="mt-2 text-sm text-success">{message}</p> : null}
        {attachmentEditor && !docked && <AttachmentEditor {...attachmentEditor} />}
        {status}
      </div>
      {docked && uploading && <div className="px-4 pb-1">{uploadStatus}</div>}
      {docked && attachmentEditor && <AttachmentChips {...attachmentEditor} />}
      {docked && toolbarRow}
    </div>
  );
}

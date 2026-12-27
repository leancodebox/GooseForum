import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
} from "react";
import {
  Bold,
  Code,
  Code2,
  Eye,
  Heading,
  Image,
  Italic,
  Link,
  List,
  ListOrdered,
  MessageSquareQuote,
  Minus,
  Strikethrough,
  Table2,
} from "lucide-react";
import {
  insertBlock,
  isMathMarkdownSource,
  insertInline,
  markdownFromClipboard,
} from "@gooseforum/markdown";
import { Button } from "@gooseforum/ui/components/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@gooseforum/ui/components/popover";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { Textarea } from "@gooseforum/ui/components/textarea";
import {
  ToggleGroup,
  ToggleGroupItem,
} from "@gooseforum/ui/components/toggle-group";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@gooseforum/ui/components/dialog";
import { MarkdownContent } from "@gooseforum/ui/components/markdown-content";
import { markdownPresentationClasses } from "@gooseforum/ui/lib/markdown-presentation";
import { editorCodeHighlighter } from "@gooseforum/ui/lib/editor-code-highlighter";
import { useMarkdownPreview } from "@gooseforum/ui/hooks/use-markdown-preview";
import { errorMessage } from "../error-message";
import { mathNodeView } from "@gooseforum/ui/lib/math-node-view";
import { mermaidNodeView } from "@gooseforum/ui/lib/mermaid-node-view";
import { VisualMarkdownEditor, type EditableCodeBlock, type VisualMarkdownEditorHandle } from "@gooseforum/ui/components/visual-markdown-editor";
import type { ContentSettingsTextKey } from "../content-settings-i18n";

type Text = (key: ContentSettingsTextKey) => string;
const announcementSourceVersion = 0;

type SourceEditor = { block: EditableCodeBlock; trigger: HTMLButtonElement; formula?: "inline" | "block"; original: string };
type Selection = { start: number; end: number };
type InlineAction = "bold" | "italic" | "strike" | "inlineCode";

const inlineActions: Array<{
  action: InlineAction;
  icon: typeof Bold;
  label: ContentSettingsTextKey;
}> = [
  { action: "bold", icon: Bold, label: "announcementEditorBold" },
  { action: "italic", icon: Italic, label: "announcementEditorItalic" },
  { action: "strike", icon: Strikethrough, label: "announcementEditorStrike" },
  { action: "inlineCode", icon: Code, label: "announcementEditorInlineCode" },
];

export function AnnouncementMarkdownEditor({
  value,
  disabled,
  text,
  onChange,
  onUploadImage,
  renderPreview,
  onBusyChange,
}: {
  value: string;
  disabled: boolean;
  text: Text;
  onChange(value: string): void;
  onUploadImage(file: File): Promise<string>;
  renderPreview(content: string, signal: AbortSignal): Promise<string>;
  onBusyChange?(busy: boolean): void;
}) {
  const [mode, setMode] = useState<"visual" | "markdown">("visual");
  const [preview, setPreview] = useState(false);
  const { result: previewResult, retry: retryPreview } = useMarkdownPreview(
    preview && value.trim() ? value : "", signal => renderPreview(value, signal),
  );
  const [sourceEditor, setSourceEditor] = useState<SourceEditor>();
  const [blockSource, setBlockSource] = useState("");
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState("");
  const textarea = useRef<HTMLTextAreaElement>(null);
  const visual = useRef<VisualMarkdownEditorHandle>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const modeSelection = useRef<{ anchor: number; head: number } | undefined>(undefined);

  function switchMode(next: string) {
    if (next !== "preview" && next !== "visual" && next !== "markdown") return;
    if (!preview) {
      const field = textarea.current;
      if (mode === "markdown" && field) {
        const { selectionStart, selectionEnd, selectionDirection } = field;
        modeSelection.current = selectionDirection === "backward"
          ? { anchor: selectionEnd, head: selectionStart }
          : { anchor: selectionStart, head: selectionEnd };
      } else {
        modeSelection.current = visual.current?.markdownSelection();
      }
    }
    if (next !== "preview") setMode(next);
    setPreview(next === "preview");
  }

  useEffect(() => {
    const selection = modeSelection.current;
    if (preview || !selection) return;
    if (mode === "markdown" && textarea.current) {
      const { anchor, head } = selection;
      textarea.current.focus();
      textarea.current.setSelectionRange(Math.min(anchor, head), Math.max(anchor, head), head < anchor ? "backward" : "forward");
      modeSelection.current = undefined;
      return;
    }
    // The visual editor finishes mounting and focusing its ProseMirror view first.
    const frame = requestAnimationFrame(() => {
      modeSelection.current = undefined;
      visual.current?.restoreMarkdownSelection(selection);
    });
    return () => cancelAnimationFrame(frame);
  }, [mode, preview]);

  const pendingSelection = useRef<Selection | undefined>(undefined);

  const sourceEditorOpen = sourceEditor !== undefined && sourceEditor.original === value && !disabled;
  const blockSourceValid = sourceEditor?.formula
    ? isMathMarkdownSource(blockSource.trim(), sourceEditor.formula === "block")
    : Boolean(blockSource.trim());

  function editBlock(block: EditableCodeBlock, trigger: HTMLButtonElement, formula?: SourceEditor["formula"]) {
    setBlockSource(block.source);
    setSourceEditor({ block, trigger, formula, original: value });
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
    return {
      start: textarea.current?.selectionStart || 0,
      end: textarea.current?.selectionEnd || 0,
    };
  }

  function applyInline(action: InlineAction) {
    if (mode === "visual") { visual.current?.applyAction(action); return; }
    const { start, end } = selected();
    const syntax = {
      bold: ["**", "**"],
      italic: ["*", "*"],
      strike: ["~~", "~~"],
      inlineCode: ["`", "`"],
    }[action];
    replace(
      insertInline(
        value,
        start,
        end,
        syntax[0],
        syntax[1],
        text("announcementEditorPlaceholder"),
      ),
    );
  }

  function insertMarkdown(markdown: string) {
    if (mode === "visual") { visual.current?.insertMarkdown(markdown); return; }
    const { start, end } = selected();
    replace(insertBlock(value, start, end, markdown));
  }

  function wrapBlock(prefix: string, fallback: string) {
    if (mode === "visual") { visual.current?.applyAction(prefix === "> " ? "quote" : prefix === "- " ? "bulletList" : "orderedList"); return; }
    const { start, end } = selected();
    const selectedValue = value.slice(start, end) || fallback;
    const content = selectedValue
      .split("\n")
      .map((line) => `${prefix}${line}`)
      .join("\n");
    replace(insertBlock(value, start, end, content));
  }

  function insertLink() {
    if (mode === "visual") { visual.current?.insertMarkdown(`[${text("announcementEditorLinkText")}](https://)`); return; }
    const { start, end } = selected();
    replace(
      insertInline(
        value,
        start,
        end,
        "[",
        "](https://)",
        text("announcementEditorLinkText"),
      ),
    );
  }

  function setHeading(level: number) {
    if (mode === "visual") { visual.current?.setBlock(level ? `heading_${level as 1 | 2 | 3 | 4}` : "paragraph"); return; }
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

  async function uploadImage(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file || uploading) return;
    setUploading(true);
    onBusyChange?.(true);
    setUploadError("");
    try {
      const url = await onUploadImage(file);
      const alt = file.name.replace(/\.[^.]+$/, "").replace(/[[\]\n\r]/g, " ");
      insertMarkdown(`![${alt || "image"}](${url})`);
    } catch (reason) {
      setUploadError(
        reason instanceof Error
          ? reason.message
          : text("announcementEditorUploadFailed"),
      );
    } finally {
      setUploading(false);
      onBusyChange?.(false);
    }
  }

  function paste(event: { clipboardData: DataTransfer | null; preventDefault(): void }) {
    if (!event.clipboardData) return;
    const markdown = markdownFromClipboard(event.clipboardData);
    if (!markdown) return;
    event.preventDefault();
    insertMarkdown(markdown);
  }

  const toolbarDisabled = disabled || uploading || preview;
  return (
    <div className="overflow-hidden rounded-lg border bg-background">
      <div
        data-slot="announcement-markdown-toolbar"
        className="flex flex-wrap items-center gap-0.5 border-b bg-muted/30 p-1"
      >
        <Popover>
          <PopoverTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              disabled={toolbarDisabled}
              aria-label={text("announcementEditorHeading")}
            >
              <Heading />
            </Button>
          </PopoverTrigger>
          <PopoverContent align="start" className="w-44">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="w-full justify-start"
              onClick={() => setHeading(0)}
            >
              {text("announcementEditorParagraph")}
            </Button>
            {[1, 2, 3, 4].map((level) => (
              <Button
                key={level}
                type="button"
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
        {inlineActions.map(({ action, icon: Icon, label }) => (
          <Button
            key={action}
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={toolbarDisabled}
            aria-label={text(label)}
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => applyInline(action)}
          >
            <Icon />
          </Button>
        ))}
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={toolbarDisabled}
          aria-label={text("announcementEditorQuote")}
          onClick={() =>
            wrapBlock("> ", text("announcementEditorPlaceholder"))
          }
        >
          <MessageSquareQuote />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={toolbarDisabled}
          aria-label={text("announcementEditorCode")}
          onClick={() =>
            mode === "visual" ? visual.current?.applyAction("code") : insertMarkdown(
              `\`\`\`\n${text("announcementEditorPlaceholder")}\n\`\`\``,
            )
          }
        >
          <Code2 />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={toolbarDisabled}
          aria-label={text("announcementEditorBulletList")}
          onClick={() =>
            wrapBlock("- ", text("announcementEditorListItem"))
          }
        >
          <List />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={toolbarDisabled}
          aria-label={text("announcementEditorOrderedList")}
          onClick={() =>
            wrapBlock("1. ", text("announcementEditorListItem"))
          }
        >
          <ListOrdered />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={toolbarDisabled}
          aria-label={text("announcementEditorRule")}
          onClick={() => insertMarkdown("---")}
        >
          <Minus />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={toolbarDisabled}
          aria-label={text("announcementEditorLink")}
          onClick={insertLink}
        >
          <Link />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={toolbarDisabled}
          aria-label={text("announcementEditorTable")}
          onClick={() =>
            insertMarkdown("|   |   |\n| --- | --- |\n|   |   |")
          }
        >
          <Table2 />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={disabled || uploading || preview}
          aria-label={text("announcementEditorUploadImage")}
          onClick={() => fileInput.current?.click()}
        >
          {uploading ? <Spinner /> : <Image />}
        </Button>
        <input
          ref={fileInput}
          type="file"
          accept="image/*"
          className="sr-only"
          disabled={disabled || uploading || preview}
          onChange={(event) => void uploadImage(event)}
        />
        <ToggleGroup
          type="single"
          value={preview ? "preview" : mode}
          variant="outline"
          size="sm"
          spacing={0}
          className="ml-auto"
          onValueChange={switchMode}
        >
          <ToggleGroupItem value="visual" disabled={disabled || uploading}>
            {text("announcementEditorVisual")}
          </ToggleGroupItem>
          <ToggleGroupItem value="markdown" disabled={disabled || uploading}>
            {text("announcementEditorMarkdown")}
          </ToggleGroupItem>
          <ToggleGroupItem value="preview" disabled={disabled || uploading}>
            <Eye data-icon="inline-start" />
            {text("announcementEditorPreview")}
          </ToggleGroupItem>
        </ToggleGroup>
      </div>
      {preview ? (
        value.trim() ? (
          previewResult?.status === "ready" ? (
            <MarkdownContent
              variant="announcement"
              data-slot="announcement-markdown-preview"
              className="min-h-56 lg:min-h-80 px-4 py-3"
              html={previewResult.html}
            />
          ) : (
            <div className="min-h-56 lg:min-h-80 px-4 py-3" data-slot="announcement-markdown-preview">
              {previewResult?.status === "error" ? (
                <div className="flex items-center gap-2">
                  <p role="alert">{errorMessage(previewResult.error, text("loadFailed"))}</p>
                  <Button type="button" variant="outline" size="sm" onClick={retryPreview}>{text("announcementEditorPreview")}</Button>
                </div>
              ) : <Spinner aria-label={text("loading")} />}
            </div>
          )
        ) : (
          <p
            data-slot="announcement-markdown-preview"
            className="min-h-56 lg:min-h-80 px-4 py-3 text-sm text-muted-foreground"
          >
            {text("announcementEditorEmptyPreview")}
          </p>
        )
      ) : null}
      <div hidden={preview}>
        {mode === "visual" ? (
          <VisualMarkdownEditor
            ref={visual}
            value={value}
            sourceVersion={announcementSourceVersion}
            disabled={disabled || uploading}
            placeholder={text("announcementEditorVisualPlaceholder")}
            onChange={onChange}
            onPaste={paste}
            editorClassName={`${markdownPresentationClasses.announcement} min-h-56 lg:min-h-80 max-w-none px-4 py-3 outline-none`}
            highlightCodeBlock={editorCodeHighlighter}
            mathNodeView={context => mathNodeView(
              context,
              { edit: text("announcementEditorMarkdown"), remove: text("remove") },
              (block, display, trigger) => editBlock(block, trigger, display ? "block" : "inline"),
            )}
            codeBlockNodeView={context => mermaidNodeView(
              context,
              {
                edit: text("announcementEditorMarkdown"), remove: text("remove"),
                rendering: text("loading"), error: text("loadFailed"),
              },
              editBlock,
            )}
          />
        ) : (
          <Textarea
            ref={textarea}
            value={value}
            disabled={disabled || uploading}
            aria-label={text("announcementContent")}
            className="min-h-56 lg:min-h-80 resize-y rounded-none border-0 px-4 py-3 font-mono text-sm shadow-none focus-visible:ring-0"
            placeholder={text("announcementEditorPlaceholder")}
            onChange={(event) => onChange(event.target.value)}
            onPaste={paste}
          />
        )}
      </div>
      <Dialog open={sourceEditorOpen} onOpenChange={open => { if (!open) setSourceEditor(undefined); }}>
        <DialogContent onCloseAutoFocus={event => {
          event.preventDefault();
          if (sourceEditor?.trigger.isConnected) sourceEditor.trigger.focus();
          else visual.current?.focus();
        }} aria-describedby={undefined}>
          <DialogHeader><DialogTitle>{text("announcementEditorMarkdown")}</DialogTitle></DialogHeader>
          <Textarea
            aria-label={text("announcementEditorMarkdown")}
            className="font-mono"
            value={blockSource}
            onChange={event => setBlockSource(event.target.value)}
          />
          <DialogFooter>
            <Button type="button" disabled={!blockSourceValid} onClick={() => {
              if (!sourceEditorOpen || !blockSourceValid) return;
              sourceEditor.block.replace(sourceEditor.formula ? blockSource.trim() : blockSource);
              setSourceEditor(undefined);
            }}>{text("save")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {uploadError ? (
        <p role="alert" className="border-t px-4 py-2 text-sm text-destructive">
          {uploadError}
        </p>
      ) : null}
    </div>
  );
}

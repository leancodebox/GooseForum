import type { CodeBlockHighlighter, CodeToken } from "@gooseforum/ui/lib/code-block-highlighting";
import { codeLanguages, loadCodeHighlight, supportedCodeLanguage } from "../content/enhance-code-blocks";
import type { CodeBlockNodeView, CodeBlockViewContext } from "./visual-markdown-editor";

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

export function codeBlockNodeView(
  { node, setCodeLanguage, focus }: CodeBlockViewContext,
  labels: { language: string; plainText: string },
): ReturnType<CodeBlockNodeView> {
  const dom = document.createElement("div");
  dom.dataset.slot = "editor-code-block";
  dom.className = "code-editor-block relative";
  const toolbar = document.createElement("div");
  toolbar.className = "code-editor-toolbar not-typeset absolute top-2 end-2 z-10 flex justify-end";
  toolbar.contentEditable = "false";
  const picker = document.createElement("select");
  picker.className = "h-8 max-w-full rounded-md border bg-background px-2 text-sm text-foreground shadow-sm";
  picker.setAttribute("aria-label", labels.language);
  picker.append(new Option(labels.plainText, ""));
  for (const { label, value } of codeLanguages) picker.append(new Option(label, value));
  toolbar.append(picker);

  const pre = document.createElement("pre");
  const contentDOM = document.createElement("code");
  contentDOM.className = "hljs block min-h-[1lh] min-w-full";
  pre.append(contentDOM);
  dom.append(toolbar, pre);

  let unrecognized: HTMLOptionElement | undefined;
  let previousTag: string | undefined;
  function updateLanguage(block: typeof node) {
    const tag = String(block.attrs.params).trim().split(/\s+/, 1)[0];
    if (tag === "mermaid") return false;
    if (tag === previousTag) return true;
    previousTag = tag;
    unrecognized?.remove();
    unrecognized = undefined;
    if (/^(txt|text|plaintext)$/i.test(tag)) {
      picker.value = "";
      return true;
    }
    const language = codeLanguages.some(option => option.value === tag) ? tag : supportedCodeLanguage(tag);
    if (tag && !language) {
      unrecognized = new Option(tag, tag);
      picker.append(unrecognized);
    }
    picker.value = language ?? tag;
    return true;
  }
  updateLanguage(node);
  picker.addEventListener("change", () => {
    setCodeLanguage(picker.value);
    focus();
  });

  return {
    dom, contentDOM,
    update(next) { return next.type === node.type && updateLanguage(next); },
    stopEvent: event => toolbar.contains(event.target as Node),
    ignoreMutation: mutation => mutation.type !== "selection" && toolbar.contains(mutation.target),
  };
}

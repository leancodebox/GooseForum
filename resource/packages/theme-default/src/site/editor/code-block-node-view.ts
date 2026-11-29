import { codeLanguages, supportedCodeLanguage } from "@gooseforum/ui/lib/enhance-code-blocks";
import type { CodeBlockNodeView, CodeBlockViewContext } from "./visual-markdown-editor";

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

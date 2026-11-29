import type { CodeBlockNodeView, CodeBlockViewContext, EditableCodeBlock } from "../components/visual-markdown-editor";
import { createMermaidView } from "./render-mermaid";
import { createSourceToolbar } from "./source-toolbar";

export function mermaidNodeView(
  { node, getBlock, select, focus }: CodeBlockViewContext,
  labels: { edit: string; remove: string; rendering: string; error: string },
  onEdit: (block: EditableCodeBlock, trigger: HTMLButtonElement) => void,
): ReturnType<CodeBlockNodeView> {
  const isMermaid = (block: typeof node) => String(block.attrs.params).trim().split(/\s+/, 1)[0] === "mermaid";
  if (!isMermaid(node)) return;

  const dom = document.createElement("div");
  dom.className = "mermaid-editor-block relative";
  const preview = document.createElement("div");
  const toolbar = createSourceToolbar("mermaid-editor-toolbar", { getBlock, focus }, labels, onEdit);
  preview.addEventListener("click", select);
  dom.append(toolbar, preview);

  const diagram = createMermaidView(preview, node.textContent, {
    loading: labels.rendering,
    error: labels.error,
  });

  return {
    dom,
    update(next) {
      if (next.type !== node.type || !isMermaid(next)) return false;
      diagram.update(next.textContent);
      return true;
    },
    ignoreMutation: (mutation) => mutation.type !== "selection",
    stopEvent: (event) => toolbar.contains(event.target as Node),
    destroy: diagram.destroy,
  };
}

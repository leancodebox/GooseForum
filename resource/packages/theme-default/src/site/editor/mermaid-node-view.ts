import type { CodeBlockNodeView, CodeBlockViewContext, EditableCodeBlock } from "./visual-markdown-editor";
import { watchMermaidTheme } from "../content/mermaid-theme";
import { renderMermaid } from "../content/render-mermaid";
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
  preview.className = "gf-content-diagram gf-content-diagram-mermaid";
  const toolbar = createSourceToolbar("mermaid-editor-toolbar", { getBlock, focus }, labels, onEdit);
  preview.addEventListener("click", select);
  dom.append(toolbar, preview);

  let source = node.textContent;
  let revision = 0;
  function render(showLoading = true) {
    const current = ++revision;
    if (showLoading) {
      preview.textContent = labels.rendering;
      preview.setAttribute("aria-busy", "true");
    }
    void renderMermaid(source).then(({ svg }) => {
      if (current !== revision) return;
      preview.innerHTML = svg;
      preview.removeAttribute("aria-busy");
      preview.removeAttribute("role");
    }, () => {
      if (current !== revision) return;
      preview.textContent = labels.error;
      preview.removeAttribute("aria-busy");
      preview.setAttribute("role", "status");
    });
  }
  render();
  const stopWatching = watchMermaidTheme(() => render(false));

  return {
    dom,
    update(next) {
      if (next.type !== node.type || !isMermaid(next)) return false;
      if (source !== next.textContent) {
        source = next.textContent;
        render();
      }
      return true;
    },
    ignoreMutation: (mutation) => mutation.type !== "selection",
    stopEvent: (event) => toolbar.contains(event.target as Node),
    destroy: () => { revision++; stopWatching(); },
  };
}

import { buttonVariants } from "@gooseforum/ui/components/button";
import type { CodeBlockNodeView, CodeBlockViewContext, EditableCodeBlock } from "./visual-markdown-editor";
import { renderMermaid } from "../content/render-mermaid";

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
  const toolbar = document.createElement("div");
  toolbar.className = "mermaid-editor-toolbar absolute top-2 right-2 z-10 flex flex-wrap justify-end gap-2";
  const edit = document.createElement("button");
  edit.type = "button";
  edit.className = buttonVariants({ variant: "outline", size: "sm", className: "shadow-sm dark:bg-background" });
  edit.textContent = labels.edit;
  edit.setAttribute("aria-haspopup", "dialog");
  edit.addEventListener("click", () => {
    const block = getBlock();
    if (block) onEdit(block, edit);
  });
  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = buttonVariants({
    variant: "outline",
    size: "sm",
    className: "border-destructive/30 text-destructive shadow-sm hover:bg-destructive/10 hover:text-destructive dark:border-destructive/30 dark:bg-background dark:hover:bg-destructive/20",
  });
  remove.textContent = labels.remove;
  remove.addEventListener("click", () => {
    const block = getBlock();
    if (!block) return;
    block.remove();
    focus();
  });
  toolbar.addEventListener("mousedown", (event) => event.preventDefault());
  toolbar.append(edit, remove);
  preview.addEventListener("click", select);
  dom.append(toolbar, preview);

  let source = node.textContent;
  let revision = 0;
  function render() {
    const current = ++revision;
    preview.textContent = labels.rendering;
    preview.setAttribute("aria-busy", "true");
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
    destroy: () => { revision++; },
  };
}

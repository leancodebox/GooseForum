import { createMathView } from "./render-math";
import { createSourceToolbar } from "./source-toolbar";
import type { CodeBlockNodeView, CodeBlockViewContext, EditableCodeBlock } from "../components/visual-markdown-editor";

export function mathNodeView(
  context: CodeBlockViewContext,
  labels: { edit: string; remove: string },
  onEdit: (block: EditableCodeBlock, display: boolean, trigger: HTMLButtonElement) => void,
): ReturnType<CodeBlockNodeView> {
  const { node, getBlock, select } = context;
  const display = node.type.name === "math_block";
  const dom = document.createElement(display ? "div" : "span");
  const preview = document.createElement(display ? "div" : "button");
  let controls: HTMLElement;

  if (preview instanceof HTMLButtonElement) {
    preview.type = "button";
    preview.className = "math-inline-edit cursor-pointer rounded-sm hover:bg-muted focus-visible:outline-2 focus-visible:outline-primary";
    preview.setAttribute("aria-label", labels.edit);
    preview.setAttribute("aria-haspopup", "dialog");
    preview.title = labels.edit;
    preview.addEventListener("mousedown", (event) => event.preventDefault());
    preview.addEventListener("click", () => {
      const block = getBlock();
      if (block) onEdit(block, false, preview);
    });
    controls = preview;
  } else {
    dom.className = "math-editor-block relative";
    preview.addEventListener("click", select);
    controls = createSourceToolbar("math-editor-toolbar", context, labels, (block, trigger) => onEdit(block, true, trigger));
    dom.append(controls);
  }
  dom.append(preview);

  const formula = createMathView(preview, node.attrs.source as string, display);

  return {
    dom,
    update(next) {
      if (next.type !== node.type) return false;
      formula.update(next.attrs.source as string);
      return true;
    },
    stopEvent: (event) => controls.contains(event.target as Node),
    ignoreMutation: (mutation) => mutation.type !== "selection",
    destroy: formula.destroy,
  };
}

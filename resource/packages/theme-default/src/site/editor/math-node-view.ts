import { mathMarkdown } from "@gooseforum/markdown";
import { renderMath } from "../content/render-math";
import { createSourceToolbar } from "./source-toolbar";
import type { CodeBlockNodeView, CodeBlockViewContext, EditableCodeBlock } from "./visual-markdown-editor";

export function mathNodeView(
  context: CodeBlockViewContext,
  labels: { edit: string; remove: string },
  onEdit: (block: EditableCodeBlock, display: boolean, trigger: HTMLButtonElement) => void,
): ReturnType<CodeBlockNodeView> {
  const { node, getBlock, select } = context;
  const display = node.type.name === "math_block";
  const dom = document.createElement(display ? "div" : "span");
  const preview = document.createElement(display ? "div" : "button");
  preview.dataset.math = display ? "block" : "inline";
  let controls: HTMLElement;

  if (preview instanceof HTMLButtonElement) {
    preview.type = "button";
    preview.className = "math-inline-edit cursor-pointer rounded-sm px-0.5 hover:bg-muted focus-visible:outline-2 focus-visible:outline-primary";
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

  let source = node.attrs.source as string;
  let revision = 0;
  function render() {
    const current = ++revision;
    preview.textContent = mathMarkdown(source, display);
    void renderMath(source, display).then((html) => {
      if (current === revision) preview.innerHTML = html;
    }, () => undefined);
  }
  render();

  return {
    dom,
    update(next) {
      if (next.type !== node.type) return false;
      if (source !== next.attrs.source) {
        source = next.attrs.source as string;
        render();
      }
      return true;
    },
    stopEvent: (event) => controls.contains(event.target as Node),
    ignoreMutation: (mutation) => mutation.type !== "selection",
    destroy: () => { revision++; },
  };
}

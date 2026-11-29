import { buttonVariants } from "../components/button";
import type { CodeBlockViewContext, EditableCodeBlock } from "../components/visual-markdown-editor";

export function createSourceToolbar(
  className: string,
  { getBlock, focus }: Pick<CodeBlockViewContext, "getBlock" | "focus">,
  labels: { edit: string; remove: string },
  onEdit: (block: EditableCodeBlock, trigger: HTMLButtonElement) => void,
) {
  const toolbar = document.createElement("div");
  toolbar.className = `${className} absolute top-2 right-2 z-10 flex flex-wrap justify-end gap-2`;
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
    variant: "outline", size: "sm",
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
  return toolbar;
}

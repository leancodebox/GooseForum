import { mathMarkdown } from "@gooseforum/markdown";

export async function renderMath(source: string, displayMode: boolean) {
  const { renderToString } = await import("katex");
  // Native MathML renders without KaTeX's HTML font assets.
  return renderToString(source, { displayMode, output: "mathml", trust: false, strict: "ignore" });
}

export function createMathView(element: HTMLElement, initialSource: string, display: boolean) {
  element.dataset.math = display ? "block" : "inline";
  let source: string | undefined;
  let revision = 0;
  function update(next: string) {
    if (source === next) return;
    source = next;
    const current = ++revision;
    element.textContent = mathMarkdown(next, display);
    element.dataset.mathRender = "pending";
    void renderMath(next, display).then(html => {
      if (current !== revision) return;
      element.innerHTML = html;
      element.dataset.mathRender = "ready";
    }, () => {
      if (current === revision) element.dataset.mathRender = "error";
    });
  }
  update(initialSource);
  return { update, destroy() { revision++; } };
}

export function enhanceMath(root: HTMLElement) {
  const views = Array.from(root.querySelectorAll<HTMLElement>("[data-math][data-math-source]"), element =>
    createMathView(element, element.dataset.mathSource!, element.dataset.math === "block"));
  return () => views.forEach(view => view.destroy());
}

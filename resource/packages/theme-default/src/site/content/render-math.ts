export async function renderMath(source: string, displayMode: boolean) {
  const { renderToString } = await import("katex");
  // Native MathML renders without KaTeX's HTML font assets.
  return renderToString(source, { displayMode, output: "mathml", trust: false, strict: "ignore" });
}

export function enhanceMath(root: HTMLElement) {
  for (const element of root.querySelectorAll<HTMLElement>("[data-math][data-math-source]")) {
    const source = element.dataset.mathSource;
    if (!source || element.dataset.mathRender) continue;
    element.dataset.mathRender = "pending";
    void renderMath(source, element.dataset.math === "block").then((html) => {
      if (!element.isConnected) return;
      element.innerHTML = html;
      element.dataset.mathRender = "ready";
    }, () => {
      element.dataset.mathRender = "error";
    });
  }
}

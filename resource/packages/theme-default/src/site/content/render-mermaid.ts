let diagramSequence = 0;
let mermaidPromise: Promise<typeof import("mermaid").default> | undefined;
let renderQueue = Promise.resolve();

export function renderMermaid(source: string) {
  const pending = mermaidPromise ??= import("mermaid").then(({ default: mermaid }) => {
    mermaid.initialize({
      startOnLoad: false,
      layout: "dagre",
      securityLevel: "strict",
      suppressErrorRendering: true,
      fontFamily: "inherit",
    });
    return mermaid;
  });
  // Mermaid uses shared configuration and temporary DOM while rendering.
  const result = renderQueue.then(async () =>
    (await pending).render(`gf-mermaid-${++diagramSequence}`, source),
  );
  renderQueue = result.then(() => undefined, () => undefined);
  return result;
}

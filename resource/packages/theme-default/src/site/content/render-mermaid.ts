import type { MermaidConfig } from "mermaid";
import { mermaidLabelContrast, mermaidTheme } from "./mermaid-theme";

let diagramSequence = 0;
let mermaidPromise: Promise<typeof import("mermaid").default> | undefined;
let renderQueue = Promise.resolve();
let configuredTheme: MermaidConfig | null | undefined;

function configureMermaid(mermaid: typeof import("mermaid").default, theme: MermaidConfig | null) {
  if (theme === configuredTheme) return;
  mermaid.initialize({
    ...theme,
    startOnLoad: false,
    layout: "dagre",
    securityLevel: "strict",
    suppressErrorRendering: true,
    fontFamily: "inherit",
  });
  if (theme) {
    // Use Mermaid's resolved fills, including palette slots the site did not supply.
    const config = mermaid.mermaidAPI.getSiteConfig();
    mermaid.mermaidAPI.updateSiteConfig(mermaidLabelContrast(config));
  }
  configuredTheme = theme;
}

function hasAuthorTheme(config: MermaidConfig) {
  return config.theme !== undefined || config.look !== undefined ||
    config.themeVariables !== undefined || config.themeCSS !== undefined ||
    config.sankey?.nodeColors !== undefined || config.sankey?.linkColor !== undefined ||
    Object.values(config).some(value => value && typeof value === "object" && ("theme" in value || "look" in value));
}

export function renderMermaid(source: string) {
  const pending = mermaidPromise ??= import("mermaid").then(({ default: mermaid }) => {
    configureMermaid(mermaid, null);
    return mermaid;
  });
  // Mermaid uses shared configuration and temporary DOM while rendering.
  const result = renderQueue.then(async () => {
    const mermaid = await pending;
    let theme = mermaidTheme() ?? null;
    if (source.trimStart().startsWith("---") || source.includes("%%{")) {
      const { config } = await mermaid.parse(source);
      if (hasAuthorTheme(config)) theme = null;
    }
    configureMermaid(mermaid, theme);
    return mermaid.render(`gf-mermaid-${++diagramSequence}`, source);
  });
  renderQueue = result.then(() => undefined, () => undefined);
  return result;
}

import type { MermaidConfig } from "mermaid";
import { mermaidLabelContrast, mermaidTheme } from "./mermaid-theme";

let diagramSequence = 0;
let mermaidPromise: Promise<typeof import("mermaid").default> | undefined;
let renderQueue = Promise.resolve();
let configuredTheme: MermaidConfig | null | undefined;

const nativePaletteDiagrams = new Set(["pie", "mindmap", "timeline", "gitGraph"]);
const nativeLightTheme: MermaidConfig = { theme: "default" };
const nativeDarkTheme: MermaidConfig = { theme: "dark", darkMode: true };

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
  if (theme === nativeLightTheme || theme === nativeDarkTheme) {
    // Keep the native fills and adjust labels that sit directly on them.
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
    const parsed = source.trimStart().startsWith("---") || source.includes("%%{")
      ? await mermaid.parse(source)
      : undefined;
    let theme: MermaidConfig | null = null;
    if (!parsed || !hasAuthorTheme(parsed.config)) {
      const type = parsed?.diagramType ?? mermaid.detectType(source);
      theme = nativePaletteDiagrams.has(type)
        ? (getComputedStyle(document.documentElement).colorScheme === "dark" ? nativeDarkTheme : nativeLightTheme)
        : mermaidTheme() ?? null;
    }
    configureMermaid(mermaid, theme);
    return mermaid.render(`gf-mermaid-${++diagramSequence}`, source);
  });
  renderQueue = result.then(() => undefined, () => undefined);
  return result;
}

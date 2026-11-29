import type { MermaidConfig } from "mermaid";
import { mermaidLabelContrast, mermaidTheme, watchMermaidTheme } from "./mermaid-theme";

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

export function renderMermaid(source: string, signal?: AbortSignal) {
  const pending = mermaidPromise ??= import("mermaid").then(({ default: mermaid }) => {
    configureMermaid(mermaid, null);
    return mermaid;
  });
  // Mermaid uses shared configuration and temporary DOM while rendering.
  const result = renderQueue.then(async () => {
    const mermaid = await pending;
    signal?.throwIfAborted();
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
    signal?.throwIfAborted();
    configureMermaid(mermaid, theme);
    return mermaid.render(`gf-mermaid-${++diagramSequence}`, source);
  });
  renderQueue = result.then(() => undefined, () => undefined);
  return result;
}

export function createMermaidView(
  element: HTMLElement,
  initialSource: string,
  options: {
    loading?: string;
    error?: string;
    onReady?: () => void;
    onError?: (error: unknown) => void;
  } = {},
) {
  element.classList.add("gf-content-diagram", "gf-content-diagram-mermaid");
  let source = initialSource;
  let request: AbortController | undefined;
  let ready = false;

  function render() {
    request?.abort();
    const current = new AbortController();
    request = current;
    if (!ready && options.loading) {
      element.textContent = options.loading;
      element.setAttribute("aria-busy", "true");
    }
    void renderMermaid(source, current.signal).then(({ svg, bindFunctions }) => {
      if (current.signal.aborted) return;
      element.innerHTML = svg;
      bindFunctions?.(element);
      element.removeAttribute("aria-busy");
      element.removeAttribute("role");
      ready = true;
      options.onReady?.();
    }).catch(error => {
      if (current.signal.aborted) return;
      element.removeAttribute("aria-busy");
      if (!ready && options.error) {
        element.textContent = options.error;
        element.setAttribute("role", "status");
      }
      options.onError?.(error);
    });
  }

  render();
  const stopWatching = watchMermaidTheme(render);
  return {
    update(next: string) {
      if (source === next) return;
      source = next;
      ready = false;
      render();
    },
    destroy() {
      request?.abort();
      stopWatching();
    },
  };
}

export type MermaidLabels = { diagram: string; code: string };

function mountMermaidViews(source: HTMLElement, diagram: HTMLElement, labels: MermaidLabels) {
  const wrapper = document.createElement("div");
  wrapper.className = "mermaid-topic-block";
  const toolbar = document.createElement("div");
  toolbar.className = "mermaid-topic-toolbar not-typeset";

  const diagramButton = document.createElement("button");
  const codeButton = document.createElement("button");
  diagramButton.type = codeButton.type = "button";
  diagramButton.textContent = labels.diagram;
  codeButton.textContent = labels.code;
  function showCode(selected: boolean) {
    source.hidden = !selected;
    diagram.hidden = selected;
    diagramButton.setAttribute("aria-pressed", String(!selected));
    codeButton.setAttribute("aria-pressed", String(selected));
  }
  diagramButton.addEventListener("click", () => showCode(false));
  codeButton.addEventListener("click", () => showCode(true));
  showCode(false);
  toolbar.append(diagramButton, codeButton);
  source.replaceWith(wrapper);
  wrapper.append(toolbar, diagram, source);
  return wrapper;
}

export function enhanceMermaid(root: HTMLElement, labels?: MermaidLabels) {
  const cleanups = Array.from(root.querySelectorAll<HTMLElement>("pre > code.language-mermaid"), code => {
    const pre = code.parentElement!;
    const diagram = root.ownerDocument.createElement("div");
    diagram.dataset.gfEnhanced = "mermaid";
    let display: HTMLElement | undefined;
    const view = createMermaidView(diagram, code.textContent ?? "", {
      onReady() {
        if (display || !root.contains(pre)) return;
        delete pre.dataset.gfEnhancement;
        if (labels) display = mountMermaidViews(pre, diagram, labels);
        else {
          pre.replaceWith(diagram);
          display = diagram;
        }
      },
      onError(error) {
        if (display || !root.contains(pre)) return;
        pre.dataset.gfEnhancement = "mermaid-error";
        console.warn("Unable to render Mermaid diagram; preserving its source code.", error);
      },
    });
    return () => {
      view.destroy();
      pre.hidden = false;
      display?.replaceWith(pre);
    };
  });
  return () => cleanups.forEach(cleanup => cleanup());
}

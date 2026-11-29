import type { MermaidConfig } from "mermaid";
import { cssColorHex, hexChannels } from "@gooseforum/ui/lib/color";

const colorProperties = [
  "--background", "--foreground", "--muted", "--border", "--primary", "--primary-foreground",
  "--accent", "--destructive", "--chart-1", "--chart-2", "--chart-3", "--chart-4", "--chart-5",
] as const;

let cachedTheme: { key: string; config: MermaidConfig } | undefined;
const themeListeners = new Set<() => void>();
let disconnectThemeObserver: (() => void) | undefined;

export function mermaidTheme() {
  const style = getComputedStyle(document.documentElement);
  const darkMode = style.colorScheme === "dark";
  const values = colorProperties.map(property => style.getPropertyValue(property).trim());
  if (values.some(value => !value)) return;
  const key = JSON.stringify([darkMode, values]);
  if (cachedTheme?.key === key) return cachedTheme.config;

  // Mermaid derives some colors in JavaScript. Resolve the site's CSS colors to sRGB first.
  const colors = values.map(value => cssColorHex(value, { preserveAlpha: true }));
  if (!colors.every(color => color !== null)) return;
  const [background, foreground, muted, border, primary, primaryForeground, accent, error, ...palette] = colors;
  // C4 uses white labels, including when the site uses a light accent in dark mode.
  const c4Fill = cssColorHex(`color-mix(in srgb, ${primary} 60%, black)`) ?? primary;
  const c4ExternalFill = cssColorHex(`color-mix(in srgb, ${primary} 20%, #414141)`) ?? "#414141";
  const c4Types = ["person", ...["system", "container", "component"].flatMap(type => [type, `${type}_db`, `${type}_queue`])];
  const c4Colors = Object.fromEntries(c4Types.flatMap(type => [
    [`${type}_bg_color`, c4Fill], [`${type}_border_color`, primary],
    [`external_${type}_bg_color`, c4ExternalFill], [`external_${type}_border_color`, border],
  ]));
  const config: MermaidConfig = {
    theme: "base",
    c4: c4Colors,
    sankey: { linkColor: primary },
    themeCSS: `
      :is(
        g.node > rect.basic.label-container:not([rx]),
        g.statediagram-state > rect.basic.label-container,
        g.cluster > rect,
        rect.actor,
        rect.packetBlock,
        rect.task:not(.milestone, .vert)
      ) {
        rx: var(--radius);
        ry: var(--radius);
      }
      .slice {
        paint-order: stroke;
        stroke: var(--foreground);
        stroke-width: 2px;
        stroke-linejoin: round;
      }
      :is([aria-roledescription="c4"] [stroke="#444444"]) {
        stroke: var(--primary);
      }
      :is([aria-roledescription="c4"] [fill="#444444"]) {
        fill: var(--foreground);
      }
      ${palette.map((color, index) => `
        :is([aria-roledescription="sankey"] .nodes) > .node:nth-of-type(${palette.length}n+${index + 1}) > rect {
          fill: ${color};
        }
      `).join("")}
    `,
    themeVariables: {
      darkMode, background, dropShadow: "none",
      primaryColor: muted, secondaryColor: accent, tertiaryColor: background,
      primaryTextColor: foreground, secondaryTextColor: foreground, tertiaryTextColor: foreground,
      primaryBorderColor: border, secondaryBorderColor: border, tertiaryBorderColor: border,
      lineColor: primary, arrowheadColor: primary,
      noteBkgColor: accent, noteTextColor: foreground, noteBorderColor: border,
      edgeLabelBackground: background, nodeBorder: border,
      actorLineColor: border, signalColor: primary, sequenceNumberColor: primaryForeground,
      taskBkgColor: primary, taskTextColor: primaryForeground, taskTextLightColor: primaryForeground,
      taskTextDarkColor: foreground, taskTextOutsideColor: foreground,
      gridColor: border, doneTaskBkgColor: muted, doneTaskBorderColor: border, critBkgColor: error,
      todayLineColor: error, altSectionBkgColor: background,
      attributeBackgroundColorOdd: background, attributeBackgroundColorEven: muted,
      archEdgeColor: primary, archEdgeArrowColor: primary, archGroupBorderColor: border,
      packet: {
        startByteColor: foreground, endByteColor: foreground, labelColor: foreground,
        titleColor: foreground, blockStrokeColor: border, blockFillColor: muted,
      },
      pieStrokeColor: background, pieOuterStrokeColor: border, pieSectionTextColor: primaryForeground,
      xyChart: { plotColorPalette: palette.join(",") },
      ...Object.fromEntries(palette.flatMap((color, index) => [
        [`pie${index + 1}`, color], [`git${index}`, color], [`cScale${index}`, color],
        [`fillType${index}`, color], [`venn${index + 1}`, color],
      ])),
    },
  };
  cachedTheme = { key, config };
  return config;
}

export function mermaidLabelContrast(config: MermaidConfig) {
  const resolved = config.themeVariables as Record<string, unknown>;
  const background = typeof resolved.background === "string" ? hexChannels(resolved.background.slice(0, 7)) : null;
  const surface = background ?? [255, 255, 255];
  const themeVariables: Record<string, string> = {};
  const timelineStyles: string[] = [];
  for (const [key, value] of Object.entries(resolved)) {
    const match = /^(git|cScale)(\d+)$/.exec(key);
    if (!match || typeof value !== "string") continue;
    const hex = cssColorHex(value, { preserveAlpha: true });
    if (!hex) continue;
    const channels = hexChannels(hex.slice(0, 7));
    if (!channels) continue;
    const alpha = hex.length === 9 ? parseInt(hex.slice(7), 16) / 255 : 1;
    const foreground = labelColor(channels, alpha, surface, 1);
    if (match[1] === "git") {
      themeVariables[`gitBranchLabel${match[2]}`] = foreground;
      continue;
    }
    const node = `.timeline-node.section-${Number(match[2]) - 1}`;
    // Mermaid brightens the entire event group, including its fill and label.
    const eventForeground = labelColor(channels, alpha, surface, 1.2);
    timelineStyles.push(`${node} text { fill: ${foreground}; } .eventWrapper ${node} text { fill: ${eventForeground}; }`);
  }
  return { themeVariables, themeCSS: [config.themeCSS, ...timelineStyles].join("\n") };
}

function labelColor(channels: number[], alpha: number, surface: number[], brightness: number) {
  const [red, green, blue] = channels.map((channel, index) => {
    const value = (Math.min(channel * brightness, 255) * alpha + surface[index] * (1 - alpha)) / 255;
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  });
  const luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  const contrastWithBlack = (luminance + 0.05) / 0.05;
  const contrastWithWhite = 1.05 / (luminance + 0.05);
  return contrastWithBlack >= contrastWithWhite ? "#000000" : "#ffffff";
}

export function watchMermaidTheme(onChange: () => void) {
  themeListeners.add(onChange);
  disconnectThemeObserver ??= observeMermaidTheme();
  return () => {
    themeListeners.delete(onChange);
    if (themeListeners.size) return;
    disconnectThemeObserver?.();
    disconnectThemeObserver = undefined;
  };
}

function observeMermaidTheme() {
  let previous = mermaidTheme();
  const update = () => {
    const current = mermaidTheme();
    if (current === previous) return;
    previous = current;
    for (const listener of themeListeners) listener();
  };
  const observer = new MutationObserver(update);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "style"] });
  const onLoad = (event: Event) => {
    if (event.target instanceof HTMLLinkElement && event.target.id === "goose-site-theme-link") update();
  };
  document.addEventListener("load", onLoad, true);
  return () => {
    observer.disconnect();
    document.removeEventListener("load", onLoad, true);
  };
}

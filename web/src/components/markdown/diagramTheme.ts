import type { MermaidConfig } from "mermaid";

// Font size mermaid renders at (pinned in mermaidConfig). The ideal display scale makes diagram
// text match the surrounding article text: articleFontPx / mermaidFontPx.
export const mermaidFontPx = 16;

export function mermaidConfig(): MermaidConfig {
  const css = getComputedStyle(document.documentElement);
  const color = (name: string, fallback: string) => css.getPropertyValue(name).trim() || fallback;
  // The app's "this one" salient (design.md): the active zone in a diagram is the same signal as
  // the graph's centre node, so it takes the same token.
  const mark = color("--mark", "#c13a1e");

  return {
    startOnLoad: false,
    securityLevel: "strict",
    // Track shows the parser message and source inline. Do not leave Mermaid's
    // generic error SVG appended to document.body after a failed render.
    suppressErrorRendering: true,
    theme: "base",
    themeVariables: {
      // The base theme derives every color we don't pin (edge labels, section fills, cluster
      // titles, …) for a light surface unless told otherwise; on the dark theme that left #333-ish
      // text on dark panels. darkMode flips those derivations, textColor pins the biggest offender.
      darkMode: isDarkColor(color("--bg", "#fbfaf8")),
      textColor: color("--text", "#1a1a18"),
      // Pinned (mermaid's default, but relied on by measureIdealScale) so display scale can map
      // diagram text onto the article's font size.
      fontSize: `${mermaidFontPx}px`,
      // The diagram has no decorative bed of its own; keep the page behind it visible and let nodes
      // carry the visual structure.
      background: "transparent",
      primaryColor: color("--panel", "#ffffff"),
      primaryTextColor: color("--text", "#1a1a18"),
      primaryBorderColor: color("--line-node", "#8e8c84"),
      secondaryColor: color("--panel", "#ffffff"),
      tertiaryColor: color("--panel-soft", "#f3f2ee"),
      lineColor: color("--muted", "#5e5d58"),
      // Architecture's base-theme defaults are fixed gray edges and black group borders, even
      // with darkMode enabled. Keep those boundaries visible on the current reading surface.
      archEdgeColor: color("--muted", "#5e5d58"),
      archEdgeArrowColor: color("--muted", "#5e5d58"),
      archGroupBorderColor: color("--line-node", "#8e8c84"),
      noteBkgColor: color("--panel", "#ffffff"),
      noteTextColor: color("--text", "#1a1a18"),
      noteBorderColor: color("--line", "#e6e4de"),
      // "Active" zones (a sequence diagram's activation bar, a gantt chart's active task) fall back
      // to secondaryColor/primaryColor in the base theme — both pinned to --panel above — so an
      // active zone would be painted in the note's own surface and vanish on the sheet (the rendered
      // activation bar's computed fill was rgb(255,255,255) on a white note). Pin the two pairs to
      // the salient instead: the border carries the solid mark, the fill a translucent wash of it.
      activationBkgColor: markWash(mark, 0.14),
      activationBorderColor: mark,
      activeTaskBkgColor: markWash(mark, 0.14),
      activeTaskBorderColor: mark,
    },
    fontFamily:
      css.getPropertyValue("--font-sans").trim() ||
      '"IBM Plex Sans JP", Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  };
}

// isDarkColor reads a theme token's perceived luminance, so dark detection follows whatever theme
// resolved the tokens instead of duplicating the data-theme / prefers-color-scheme cascade. Both
// notations are accepted: the tokens are written as hex, but they are registered custom properties
// (see styles.css), so getPropertyValue hands back the computed "rgb(r, g, b)" instead.
export function isDarkColor(color: string): boolean {
  const hex = /^#([0-9a-f]{6})$/i.exec(color);
  const rgb = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)/i.exec(color);
  let r: number;
  let g: number;
  let b: number;
  if (hex) {
    const v = Number.parseInt(hex[1], 16);
    [r, g, b] = [(v >> 16) & 0xff, (v >> 8) & 0xff, v & 0xff];
  } else if (rgb) {
    [r, g, b] = [Number(rgb[1]), Number(rgb[2]), Number(rgb[3])];
  } else {
    return false;
  }
  const luminance = (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
  return luminance < 0.5;
}

// markWash returns the salient as a translucent wash over whatever the diagram sits on — the fill
// for "this one is active" zones, whose border carries the solid mark. The tokens resolve to a
// concrete color (hex, or rgb from a registered custom property — see isDarkColor), so the wash is
// computed here rather than in CSS: the SVG mermaid emits takes plain color strings.
export function markWash(mark: string, alpha: number): string {
  const hex = /^#([0-9a-f]{6})$/i.exec(mark);
  const rgb = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)/i.exec(mark);
  if (hex) {
    const v = Number.parseInt(hex[1], 16);
    return `rgba(${(v >> 16) & 0xff}, ${(v >> 8) & 0xff}, ${v & 0xff}, ${alpha})`;
  }
  if (rgb) {
    return `rgba(${rgb[1]}, ${rgb[2]}, ${rgb[3]}, ${alpha})`;
  }
  // Unparseable (an unregistered token in a test context): let the theme's own fallback stand.
  return mark;
}

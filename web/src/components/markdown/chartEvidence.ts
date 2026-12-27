import { useNavigate } from "@tanstack/react-router";
import { useCallback, useContext } from "react";
import { qualify } from "../../vaultId";
import { initialPreviewBounds } from "../preview/bounds";
import { useOptionalFloating } from "../preview/floatingStore";
import { pointerCanHover, previewOpenDelay } from "../preview/stack";
import { chartSourceLink } from "./ChartFigure";
import { NoteVaultContext } from "./context";

type Fields = Record<string, unknown>;

function fields(value: unknown): Fields | undefined {
  return value && typeof value === "object" && !Array.isArray(value) ? value as Fields : undefined;
}

function links(data?: Fields) {
  // A missing measure can explain a gap in the axis tooltip. It has no
  // clickable mark. Group headings likewise do not represent a single leaf.
  if (!data || data.value === null || (Array.isArray(data.children) && data.children.length)) return { href: "", note: "" };
  const note = typeof data.note === "string" && /^[a-zA-Z0-9_-]+$/.test(data.note) ? data.note : "";
  return { href: chartSourceLink(data.href) ?? "", note };
}

// Use the event's actual item. Indexing the original series with a display
// index would mix up skipped rows, zoom windows and grouped treemap leaves.
export function useChartEvidence() {
  const navigate = useNavigate();
  const vault = useContext(NoteVaultContext);
  const { open, scheduleClose } = useOptionalFloating() ?? {};
  return useCallback((chart: import("echarts").ECharts, el: HTMLElement, select?: (params: unknown) => boolean) => {
    let timer: number | undefined;
    let opened: string | undefined;
    function leave() {
      window.clearTimeout(timer);
      timer = undefined;
      if (opened) scheduleClose?.(opened);
      opened = undefined;
    }
    function click(params: unknown) {
      leave();
      if (select?.(params)) return;
      const { href, note } = links(fields(fields(params)?.data));
      if (href) window.open(href, "_blank", "noopener,noreferrer");
      else if (note) void navigate({ to: "/notes/$noteId", params: { noteId: qualify(vault, note) } });
    }
    function enter(params: unknown) {
      leave();
      const info = fields(params);
      const { note } = links(fields(info?.data));
      if (!note || !open || !pointerCanHover()) return;
      const event = fields(info?.event);
      const rect = el.getBoundingClientRect();
      const x = rect.left + (typeof event?.offsetX === "number" ? event.offsetX : rect.width / 2);
      const y = rect.top + (typeof event?.offsetY === "number" ? event.offsetY : rect.height / 2);
      const anchor = { linkLeft: x - 4, linkRight: x + 4, linkTop: y - 4, linkBottom: y + 4 };
      timer = window.setTimeout(() => {
        timer = undefined;
        if (!pointerCanHover()) return;
        opened = open({ kind: "note", noteID: qualify(vault, note) }, initialPreviewBounds(anchor), false, { transient: true, anchor });
      }, previewOpenDelay);
    }
    chart.on("click", click);
    chart.on("mouseover", enter);
    chart.on("mouseout", leave);
    chart.on("globalout", leave);
    return () => {
      leave();
      chart.off("click", click);
      chart.off("mouseover", enter);
      chart.off("mouseout", leave);
      chart.off("globalout", leave);
    };
  }, [navigate, vault, open, scheduleClose]);
}

function rows(data?: Fields): unknown[] {
  // Gauge item.detail belongs to ECharts' numeric dial label.
  const detail = data?._trackDetail ?? data?.detail;
  return Array.isArray(detail) ? detail : [];
}

// A series, leaf or individual item may override the global formatter. Inspect
// those slots too, including nested treemaps and single-object raw options.
export function attachDetailTooltip(option: Fields): void {
  let evidence = false;
  let previews = false;
  let custom = false;
  const overrides: Fields[] = [];
  function inspect(value: unknown) {
    if (Array.isArray(value)) {
      for (const entry of value) inspect(entry);
      return;
    }
    const node = fields(value);
    if (!node) return;
    if (rows(node).length || node.note !== undefined || node.href !== undefined) evidence = true;
    if (node.note !== undefined) previews = true;
    if (node.tooltip !== undefined) {
      const tooltip = fields(node.tooltip);
      if (typeof node.tooltip === "string" || typeof tooltip?.formatter === "string" || tooltip?.extraCssText) custom = true;
      if (node !== option) overrides.push(node);
    }
    for (const key of ["series", "data", "children", "levels", "markLine", "markPoint", "markArea"]) {
      if (node[key] !== undefined) inspect(node[key]);
    }
  }
  inspect(option);
  if (!evidence && !custom) return;
  const tooltip = { ...fields(option.tooltip) };
  // Raw HTML templates must never reach an HTML tooltip. With no provenance,
  // let ECharts draw the author's template on canvas instead.
  tooltip.renderMode = evidence ? "html" : "richText";
  delete tooltip.extraCssText;
  if (evidence) tooltip.formatter = detailTooltipFormatter;
  if (previews) tooltip.position ??= noteTooltipPosition;
  option.tooltip = tooltip;
  if (evidence) {
    for (const node of overrides) {
      const own = fields(node.tooltip);
      if (own) {
        delete own.formatter;
        delete own.extraCssText;
      } else if (typeof node.tooltip === "string") delete node.tooltip;
    }
  }
}

// The note window opens beside or below the pointer. Keep the reading above
// it when there is room so the source and the value are visible together.
function noteTooltipPosition(
  [x, y]: number[], _params: unknown, dom: HTMLElement, _rect: unknown,
  { contentSize: [width, height], viewSize }: { contentSize: number[]; viewSize: number[] },
) {
  const left = Math.max(0, Math.min(x - width / 2, viewSize[0] - width));
  const top = y - height - 12;
  const margin = dom.parentElement?.getBoundingClientRect().top ?? 0;
  return [left, margin + top >= 4 ? top : y + 12];
}

function text(value: unknown): string {
  return typeof value === "string" || typeof value === "number" || typeof value === "boolean" ? String(value) : "";
}

function displayValue(param: Fields, head: string): string {
  const value = param.value;
  if (!Array.isArray(value)) return text(value) || "–";
  const values = value.map((v) => text(v) || "–");
  if (param.seriesType === "candlestick" && values.length >= 4) {
    const [open, close, low, high] = values.slice(-4);
    return "Open " + open + " · High " + high + " · Low " + low + " · Close " + close;
  }
  if (param.seriesType === "treemap" && values.length === 2) return "Size " + values[0] + " · Value " + values[1];
  if ((param.seriesType === "heatmap" || param.seriesType === "scatter") && values[0] === head && typeof value[1] === "string") {
    return values.length > 2 ? values[1] + ": " + values[2] : values[1];
  }
  return values.join(", ");
}

// Both axis slices and individual items use the same text-only layout. Even
// params.marker can contain markup derived from a raw option's color, so no
// ECharts or author-provided fragment is interpolated as HTML.
export function detailTooltipFormatter(params: unknown): string {
  const items = Array.isArray(params) ? params : [params];
  const first = fields(items[0]);
  const head = text(first?.axisValueLabel) || text(first?.name);
  const lines: string[] = head ? [head] : [];
  const seen = new Set<string>();
  for (const value of items) {
    const p = fields(value);
    if (!p) continue;
    const series = text(p.seriesName);
    // ECharts names an unnamed series "series" + NUL + its index.
    const generated = series.startsWith("series\0");
    const label = series && !generated ? series + ": " : "";
    lines.push(label + displayValue(p, head));
    const data = fields(p.data);
    const { note, href } = links(data);
    const detail: string[] = [];
    for (const entry of rows(data)) {
      const row = fields(entry);
      const value = text(row?.value);
      if (value) detail.push(text(row?.label) + ": " + value);
    }
    if (note) detail.push(href ? "Linked note" : "Click to open note");
    if (href) detail.push("Source: " + new URL(href).host);
    // Mirrored series can share one record, but different source rows on
    // the same axis must retain their own evidence.
    const key = JSON.stringify([detail, note, href]);
    if (detail.length && !seen.has(key)) {
      lines.push(...detail);
      seen.add(key);
    }
  }
  return lines.map(escapeHTML).join("<br/>");
}

function escapeHTML(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c] ?? c);
}

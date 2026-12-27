import { renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { previewOpenDelay } from "../preview/stack";
import { NoteVaultContext } from "./context";
import { attachDetailTooltip, detailTooltipFormatter, useChartEvidence } from "./chartEvidence";

const navigate = vi.hoisted(() => vi.fn());
const open = vi.hoisted(() => vi.fn(() => "window-a"));
const scheduleClose = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));
vi.mock("../preview/floatingStore", () => ({ useOptionalFloating: () => ({ open, scheduleClose }) }));

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.clearAllMocks();
  vi.unstubAllGlobals();
});

function bind() {
  vi.useFakeTimers();
  const { result } = renderHook(() => useChartEvidence(), {
    wrapper: ({ children }: { children: ReactNode }) => <NoteVaultContext.Provider value="team">{children}</NoteVaultContext.Provider>,
  });
  const handlers = new Map<string, (params: unknown) => void>();
  const chart = {
    on: (name: string, fn: (params: unknown) => void) => handlers.set(name, fn),
    off: (name: string, fn: (params: unknown) => void) => { if (handlers.get(name) === fn) handlers.delete(name); },
  };
  const el = document.createElement("div");
  const unbind = result.current(chart as unknown as import("echarts").ECharts, el);
  const fire = (name: string, data?: unknown) => handlers.get(name)?.({ data, event: { offsetX: 42, offsetY: 56 } });
  return { fire, unbind, handlers };
}

describe("chart evidence previews", () => {
  it("uses the hovered record in its own vault and keeps the URL as the primary click target", () => {
    const external = vi.spyOn(window, "open").mockReturnValue(null);
    const { fire, unbind, handlers } = bind();
    const data = { value: [2, 3], note: "123", href: "https://example.org/data" };
    fire("mouseover", data);
    vi.advanceTimersByTime(previewOpenDelay - 1);
    expect(open).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(open).toHaveBeenCalledWith({ kind: "note", noteID: "team~123" }, expect.anything(), false, {
      transient: true, anchor: { linkLeft: 38, linkRight: 46, linkTop: 52, linkBottom: 60 },
    });
    fire("mouseout");
    expect(scheduleClose).toHaveBeenCalledWith("window-a");
    fire("click", data);
    expect(external).toHaveBeenCalledWith(data.href, "_blank", "noopener,noreferrer");
    expect(navigate).not.toHaveBeenCalled();
    fire("click", { note: "A12x7", value: 0 });
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "team~A12x7" } });
    unbind();
    expect(handlers.size).toBe(0);
  });

  it("cancels intent when moving across points, leaving, or replacing a chart", () => {
    const { fire, unbind } = bind();
    fire("mouseover", { note: "123" });
    fire("mouseover", { note: "456" });
    vi.advanceTimersByTime(previewOpenDelay);
    expect(open).toHaveBeenCalledOnce();
    expect(open).toHaveBeenCalledWith({ kind: "note", noteID: "team~456" }, expect.anything(), false, expect.anything());
    fire("mouseover", { note: "789" });
    fire("globalout");
    vi.advanceTimersByTime(previewOpenDelay);
    fire("mouseover", { note: "123" });
    unbind();
    vi.advanceTimersByTime(previewOpenDelay);
    expect(open).toHaveBeenCalledOnce();
  });

  it("keeps touch navigation free of previews", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    const { fire, unbind } = bind();
    fire("mouseover", { note: "123" });
    vi.advanceTimersByTime(previewOpenDelay);
    expect(open).not.toHaveBeenCalled();
    fire("click", { note: "123" });
    expect(navigate).toHaveBeenCalledOnce();
    unbind();
  });

  it("rejects unsafe targets, aggregate headings and missing marks", () => {
    const external = vi.spyOn(window, "open").mockReturnValue(null);
    const { fire, unbind } = bind();
    for (const item of [
      { note: "../other", href: "javascript:alert(1)" }, { note: "other~123", href: "https:///" },
      { note: "<b>123</b>", href: "data:text/html,<script>" }, { note: "/notes/123", href: "https://x@y.test" },
      { note: "123", href: "https://example.org", value: null }, { children: [{}], note: "123" },
    ]) {
      fire("mouseover", item);
      vi.advanceTimersByTime(previewOpenDelay);
      fire("click", item);
    }
    expect(open).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    expect(external).not.toHaveBeenCalled();
    fire("click", { note: "234", href: "javascript:alert(1)" });
    expect(navigate).toHaveBeenCalledOnce();
    unbind();
  });
});

describe("chart evidence text", () => {
  it("handles nested leaves and overrides item-specific HTML templates from raw options", () => {
    const leaf = { value: [3, 5], note: "abc", tooltip: { formatter: "<img src=x>" } };
    const series = { type: "treemap", tooltip: { formatter: "{b}: {c}" }, data: [{ children: [leaf] }] };
    const option: Record<string, unknown> = { series, tooltip: { extraCssText: "color:red" } };
    attachDetailTooltip(option);
    expect(option.tooltip).toEqual({ renderMode: "html", formatter: detailTooltipFormatter, position: expect.any(Function) });
    expect(leaf.tooltip.formatter).toBeUndefined();
    expect(series.tooltip.formatter).toBeUndefined();
    const html = detailTooltipFormatter({ seriesType: "treemap", name: "Leaf", value: leaf.value, data: leaf });
    expect(html).toContain("Size 3 · Value 5");
    expect(html).toContain("Click to open note");
    expect(html).not.toContain("abc");
  });

  it("keeps untrusted template strings off the HTML path without provenance", () => {
    const raw = { tooltip: { trigger: "item" }, series: { data: [{ tooltip: "<img src=x>", value: 1 }] } };
    attachDetailTooltip(raw);
    expect(raw.tooltip).toMatchObject({ trigger: "item", renderMode: "richText" });
  });

  it("escapes every text field and ignores marker HTML even in a raw option", () => {
    const attack = "<img src=x onerror=alert(1)>";
    const html = detailTooltipFormatter({
      seriesName: attack, name: attack, marker: attack, value: [attack, 42],
      data: { detail: [{ label: attack, value: attack }], note: attack, href: "javascript:alert(1)" },
    });
    expect(html).toContain("&lt;img");
    expect(html).not.toContain("<img");
    expect(html).not.toContain("javascript:");
    expect(html).not.toContain("Click to open note");
  });

  it("shows the complete OHLC value, gauge details, source host and per-record detail", () => {
    const candle = detailTooltipFormatter({ seriesType: "candlestick", value: [10, 12, 8, 15], data: { note: "1" } });
    expect(candle).toContain("Open 10 · High 15 · Low 8 · Close 12");
    const gauge = detailTooltipFormatter({ seriesType: "gauge", value: 0, data: {
      _trackDetail: [{ label: "Why", value: "Zero" }], href: "https://example.org/a" } });
    expect(gauge).toBe("0<br/>Why: Zero<br/>Source: example.org");
    const axis = detailTooltipFormatter(["2", "3"].map((note) => ({ seriesName: "M", value: 4,
      data: { note, detail: [{ label: "Why", value: "OK" }] } })));
    expect(axis.match(/Click to open note/g)).toHaveLength(2);
    expect(axis.match(/Why: OK/g)).toHaveLength(2);
  });

  it("shows the heatmap row and value once, without generated names or opaque publish IDs", () => {
    const html = detailTooltipFormatter({
      seriesName: "series\0" + "0", seriesIndex: 0, seriesType: "heatmap", name: "Week 1",
      value: ["Week 1", "Maps", 1], data: { note: "aBcd123" },
    });
    expect(html).toBe("Week 1<br/>Maps: 1<br/>Click to open note");
  });
});

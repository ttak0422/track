import { describe, expect, it } from "vitest";
import { chartLink, clickedCategory, filterChart } from "./chartCrossFilter";

const source = {
  _trackFigure: { title: "Requests", crossFilter: { group: "week", role: "source" } },
  xAxis: { type: "category", data: ["A", "B", "C", "D", " ", "B"] },
  series: [{ type: "bar", data: [8, 0, null, null, 2, 1] }, { type: "scatter", data: [1, null, 2, { value: null }, 0, 0] }],
};

const target = {
  _trackFigure: { title: "By team", crossFilter: { group: "week", role: "target" } },
  xAxis: [{ type: "category", data: ["B", "A", "B", "C", "B"] }],
  dataZoom: [{ start: 40, end: 90 }],
  series: [
    { type: "line", symbol: "none", symbolSize: 0, data: [1, 2, null, null, 0] },
    { type: "line", areaStyle: {}, showSymbol: false, connectNulls: true,
      data: [null, 3, { value: 5, note: "5" }, { value: null, note: "4" }, { value: 9, href: "https://example.org" }] },
  ],
};

describe("category matching", () => {
  it("offers distinct labels with readings in any series, including zero", () => {
    const link = chartLink(source)!;
    expect(link.choices).toEqual(["A", "B", "C"]);
    expect(filterChart(source, link, "B").option).toBe(source);
    const point = { componentType: "series", data: 0, dataIndex: 1 };
    expect(clickedCategory(link, point)).toBe("B");
    expect(clickedCategory(link, { ...point, name: "C", dataIndex: 0, data: { value: 2 } })).toBe("C");
    expect(clickedCategory(link, { ...point, componentType: "markLine" })).toBeNull();
    expect(clickedCategory(link, { ...point, data: { value: null } })).toBeNull();
    expect(clickedCategory(link, { ...point, name: "unrelated" })).toBeNull();
  });

  it("retains every matching position, gap and original link without changing the complete chart", () => {
    const original = structuredClone(target);
    const link = chartLink(target);
    expect(filterChart(target, link, "B").option).toMatchObject({
      xAxis: [{ data: ["B", "B", "B"] }],
      series: [
        { data: [1, null, 0], showSymbol: true, showAllSymbol: true, symbol: "circle", symbolSize: 7, connectNulls: false },
        { data: [null, { value: 5, note: "5" }, { value: 9, href: "https://example.org" }],
          areaStyle: {}, showSymbol: true, showAllSymbol: true, connectNulls: false },
      ],
    });
    expect(filterChart(target, link, "B").option).not.toHaveProperty("dataZoom");
    expect(filterChart(target, link, "A").option.series).toMatchObject([{ data: [2] }, { data: [3] }]);
    expect(filterChart(target, link, null).option).toBe(target);
    expect(target).toEqual(original);
  });

  it("distinguishes all missing from a different or absent label and an empty result", () => {
    const link = chartLink(target);
    expect(filterChart(target, link, "C").empty).toBe("No readings for C.");
    for (const label of ["b", "B ", "D"]) {
      expect(filterChart(target, link, label).empty).toBe("No matching category for " + label + ".");
    }
    const empty = { ...target, xAxis: { type: "category", data: null }, series: null };
    expect(filterChart(empty, chartLink(empty), "A").empty).toBe("No matching category for A.");
  });

  it.each(["static", "inspect", "unknown"])("ignores %s raw charts", (interaction) => {
    expect(chartLink({ ...source, _trackFigure: { ...source._trackFigure, interaction } })).toBeNull();
  });

  it("declines ambiguous, unsupported or misaligned raw options", () => {
    const one = { ...source, xAxis: { type: "category", data: ["A"] }, series: { type: "bar", data: [1] } };
    expect(chartLink(one)?.choices).toEqual(["A"]);
    for (const change of [
      { _trackFigure: undefined },
      { _trackFigure: { title: "x", crossFilter: { group: " ", role: "source" } } },
      { _trackFigure: { title: "x", crossFilter: { group: "week", role: "all" } } },
      { dataset: {} }, { yAxis: one.xAxis }, { series: { ...one.series, encode: {} } },
      { series: { type: "pie", data: [1] } }, { series: { type: "bar", data: [1, 2] } },
      { _trackFigure: target._trackFigure, series: { ...one.series, markPoint: {} } },
    ]) expect(chartLink({ ...one, ...change })).toBeNull();
    for (const item of [[1, 2], { value: 1, note: "1" }, { value: 1, href: "https://example.org" }, { value: 1, name: "B" }]) {
      expect(chartLink({ ...one, series: { ...one.series, data: [item] } })).toBeNull();
    }
  });

  it("keeps layout-only media rules but declines options that can replace a projection on resize", () => {
    const media = (option: object) => [{ query: { maxWidth: 500 }, option }];
    for (const chart of [source, target]) {
      expect(chartLink({ ...chart, media: media({ grid: { left: 12 }, legend: { show: false } }) })).toEqual(chartLink(chart));
      for (const option of [
        { xAxis: { data: ["B", "A"] } }, { yAxis: [{ type: "category", data: ["A"] }] },
        { series: [{ data: [0, 1] }] }, { dataset: { source: [[1]] } }, { dataZoom: [{ start: 35 }] },
      ]) {
        expect(chartLink({ ...chart, media: [...media({}), ...media(option)] })).toBeNull();
      }
    }
  });
});

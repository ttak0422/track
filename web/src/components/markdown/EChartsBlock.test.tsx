import { render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  applyRailChrome,
  attachDetailTooltip,
  detailTooltipFormatter,
  EChartsBlock,
  EChartsFence,
  chartAriaLabel,
  plotBottomGap,
  suppressBoxLabels,
} from "./EChartsBlock";

// The mock chart records the handlers EChartsBlock registers per event, so tests can drive a datum
// click (or a zoom) without a real canvas. convertToPixel spreads anchors so the rail lays out.
const handlers = vi.hoisted(
  () => ({}) as Record<string, ((params: unknown) => void) | undefined>,
);
const setOption = vi.hoisted(() => vi.fn());
vi.mock("echarts", () => ({
  init: vi.fn(() => ({
    setOption,
    resize: vi.fn(),
    dispose: vi.fn(),
    off: vi.fn((event: string) => {
      handlers[event] = undefined;
    }),
    on: vi.fn((event: string, fn: (params: unknown) => void) => {
      handlers[event] = fn;
    }),
    convertToPixel: vi.fn((_finder: unknown, at: unknown) => 100 + String(at).charCodeAt(0)),
    containPixel: vi.fn(() => true),
  })),
  getInstanceByDom: vi.fn(() => undefined),
}));

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));

async function renderChart(option: Record<string, unknown>) {
  const result = render(<EChartsBlock option={option} />);
  await waitFor(() => expect(handlers.click).toBeDefined());
  return result;
}

it("shows the non-color series key outside the chart image", async () => {
  const view = await renderChart({ _trackTheme: true, series: [
    { type: "line", name: "Checkout", showSymbol: false, data: [1, null, 2] },
    { type: "line", name: "Search", showSymbol: false, data: [2, 1, 3] },
  ] });
  const key = view.getByLabelText("Series styles");
  expect(key).toHaveTextContent("Checkout: solid line, circle markers");
  expect(key).toHaveTextContent("Search: dashed line, diamond markers");
  expect(key.closest('[role="img"]')).toBeNull();
});

describe("EChartsBlock provenance clicks", () => {
  afterEach(() => {
    vi.clearAllMocks();
    handlers.click = undefined;
  });

  it("wraps options without box markers in the same visualization block", async () => {
    const { container } = await renderChart({ series: [] });
    expect(container.querySelector("figure.viewspec-chart-wrap")).not.toBeNull();
    expect(container.querySelector(".viewspec-chart")).not.toBeNull();
  });

  it("keeps the heading, source list and plot together, with the rail inside the plot", async () => {
    const option = {
      ...boxOption(),
      _trackFigure: {
        title: "Notes per week", subtitle: "December", guide: "Read from left to right",
        caption: "The fourth week had the most notes.", author: "Research group",
        sources: [{ label: "Counts", href: "https://example.org/notes" }, { label: "Notebook" }],
        width: 620, height: 420, interaction: "inspect", hint: "Hover to inspect.",
      },
    };
    const view = await renderChart(option);
    const plot = view.getByRole("img", { name: "Notes per week" });
    const figure = view.getByRole("figure");
    expect(figure).toHaveStyle({ maxWidth: "620px" });
    expect(parseInt(plot.style.height)).toBeGreaterThanOrEqual(420);
    expect(figure.querySelector("header")).toHaveTextContent("December");
    expect(figure.querySelector("header")).toHaveTextContent("Read from left to right");
    expect(figure.querySelector(".chart-plot .chart-annotations")).not.toBeNull();
    const caption = figure.querySelector("figcaption");
    expect(caption).toHaveTextContent("The fourth week had the most notes.");
    expect(caption).toHaveTextContent("By Research group");
    expect(caption).toHaveTextContent("Source: Notebook");
    expect(caption).toHaveTextContent("Hover to inspect.");
    expect(view.getByRole("link", { name: "Counts" })).toHaveAttribute("href", "https://example.org/notes");
    expect(setOption.mock.calls.at(-1)?.[0]).not.toHaveProperty("_trackFigure");
    const pinch = new WheelEvent("wheel", { ctrlKey: true, bubbles: true, cancelable: true });
    plot.dispatchEvent(pinch);
    expect(pinch.defaultPrevented).toBe(false);
  });

  it("disables previews and clicks on static figures and treats malformed raw metadata as text", async () => {
    const view = render(<EChartsBlock option={{
      series: [{ data: [{ value: 1, note: "123" }] }],
      _trackFigure: {
        title: "<img>", caption: { x: "bad" }, author: 3, width: 999999, height: -3,
        interaction: "static", hint: "Do not show",
        sources: [null, {}, { label: "Link", href: "javascript:alert(1)" }, { label: "Login", href: "https://u@example.org/" }],
      },
    }} />);
    await waitFor(() => expect(setOption).toHaveBeenCalled());
    expect(setOption.mock.calls.at(-1)?.[0].tooltip).toEqual({ show: false });
    expect(handlers.click).toBeUndefined();
    expect(handlers.mouseover).toBeUndefined();
    expect(navigate).not.toHaveBeenCalled();
    expect(view.getByRole("img", { name: "<img>" }).style.height).toBe("");
    expect(view.getByRole("figure").style.maxWidth).toBe("");
    expect(view.queryByRole("link")).toBeNull();
    expect(view.queryByText("Do not show")).toBeNull();
    expect(view.container.querySelector("img")).toBeNull();
    expect(view.container).toHaveTextContent("Source: Link");
  });

  it("uses the chart title as its accessible label", async () => {
    const { container } = await renderChart({ title: { text: "Revenue by quarter" }, series: [] });
    expect(container.querySelector('[role="img"]')).toHaveAttribute("aria-label", "Revenue by quarter");
  });

  it("opens a datum's source URL in a new tab (http(s) only)", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await renderChart({ series: [] });

    handlers.click?.({ data: { href: "https://example.com/report" } });
    expect(open).toHaveBeenCalledWith("https://example.com/report", "_blank", "noopener,noreferrer");

    open.mockClear();
    handlers.click?.({ data: { href: "javascript:alert(1)" } });
    expect(open).not.toHaveBeenCalled();
    open.mockRestore();
  });

  it("navigates to a datum's referenced note when it carries no URL", async () => {
    await renderChart({ series: [] });
    handlers.click?.({ data: { note: "1783269749000" } });
    expect(navigate).toHaveBeenCalledWith({
      to: "/notes/$noteId",
      params: { noteId: "1783269749000" },
    });
  });

  it("prefers the source URL when a datum carries both", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await renderChart({ series: [] });
    handlers.click?.({ data: { href: "https://example.com/a", note: "123" } });
    expect(open).toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    open.mockRestore();
  });

  it("ignores clicks on plain datums", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await renderChart({ series: [] });
    handlers.click?.({ data: 3 });
    handlers.click?.({});
    expect(open).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    open.mockRestore();
  });
});

describe("chartAriaLabel", () => {
  it("reads either ECharts title shape and has a meaningful fallback", () => {
    expect(chartAriaLabel({ title: [{ text: "" }, { text: "Second title" }] })).toBe("Second title");
    expect(chartAriaLabel({ series: [] })).toBe("Data visualization");
  });
});

// A ready-to-draw option with two box-mode markers, as the engine emits them (ADR 0028).
function boxOption(): Record<string, unknown> {
  return {
    xAxis: { type: "category", data: ["a", "b", "c"] },
    series: [
      {
        type: "line",
        data: [1, 2, 3],
        markLine: {
          data: [
            {
              xAxis: "a",
              label: { formatter: "First event" },
              href: "https://example.com/1",
              note: "123",
              box: { date: "2026-01-02", host: "example.com" },
            },
            { xAxis: "c", label: { formatter: "Second event" }, box: { date: "c" } },
          ],
        },
      },
    ],
  };
}

describe("annotation rail", () => {
  afterEach(() => {
    vi.clearAllMocks();
    handlers.click = undefined;
  });

  it("renders box-mode markers as an evidence rail beside the chart host", async () => {
    const { container, getByText } = await renderChart(boxOption());
    expect(container.querySelector(".viewspec-chart-wrap")).not.toBeNull();
    expect(container.querySelectorAll(".chart-annotation")).toHaveLength(2);
    expect(getByText("2026-01-02")).toBeTruthy();
    expect(getByText("First event")).toBeTruthy();
    const source = getByText("example.com ↗") as HTMLAnchorElement;
    expect(source.getAttribute("href")).toBe("https://example.com/1");
    expect(source.getAttribute("rel")).toContain("noopener");
  });

  it("suppresses the canvas label on the drawn clone, never the shared option", async () => {
    const option = boxOption();
    await renderChart(option);
    const drawn = setOption.mock.calls[0][0] as {
      series: { markLine: { data: { label?: unknown }[] } }[];
    };
    expect(drawn.series[0].markLine.data[0].label).toEqual({ show: false });
    const original = option.series as { markLine: { data: { label?: unknown }[] } }[];
    expect(original[0].markLine.data[0].label).toEqual({ formatter: "First event" });
  });

  it("carries no note affordance in the boxes: note refs stay a line-click concern", async () => {
    const { container } = await renderChart(boxOption());
    // The option's markLine item carries note "123" (for the line click and the publish rewrite),
    // but the box renders only the external source.
    expect(container.querySelectorAll(".chart-annotation-links a")).toHaveLength(1);
  });
});

describe("plotBottomGap", () => {
  it("bisects the plot's bottom edge from containPixel", () => {
    // A grid spanning y=[56, 300] in a 360px container: the gap is the 60px axis-label strip.
    const chart = {
      containPixel: (_finder: unknown, [, y]: [number, number]) => y >= 56 && y <= 300,
    } as unknown as import("echarts").ECharts;
    expect(plotBottomGap(chart, [100], 360, 180)).toBe(60);
    // No visible anchor: nothing to bridge.
    expect(plotBottomGap(chart, [null], 360, 180)).toBe(0);
  });
});

describe("applyRailChrome", () => {
  it("slides the plot down by the above band's height and chips the x-axis labels", () => {
    const option: Record<string, unknown> = {
      grid: { top: 96, containLabel: true },
      xAxis: { type: "category", data: ["a"] },
    };
    applyRailChrome(option, { aboveHeight: 86, labelChip: true, labelBackground: "#fff" });
    expect((option.grid as { top: number; containLabel: boolean }).top).toBe(182);
    expect((option.grid as { containLabel: boolean }).containLabel).toBe(true);
    expect((option.xAxis as { axisLabel: { backgroundColor: string } }).axisLabel.backgroundColor).toBe("#fff");
  });

  it("leaves the option untouched without bands", () => {
    const option: Record<string, unknown> = { grid: { top: 56 }, xAxis: { type: "category" } };
    applyRailChrome(option, { aboveHeight: 0, labelChip: false, labelBackground: "#fff" });
    expect((option.grid as { top: number }).top).toBe(56);
    expect((option.xAxis as { axisLabel?: unknown }).axisLabel).toBeUndefined();
  });
});

describe("suppressBoxLabels", () => {
  it("touches only box-mode items", () => {
    const option = boxOption();
    const plain = { xAxis: "b", label: { formatter: "classic" } };
    (
      (option.series as { markLine: { data: unknown[] } }[])[0].markLine.data
    ).push(plain);
    suppressBoxLabels(option);
    const data = (option.series as { markLine: { data: { label?: unknown }[] } }[])[0].markLine
      .data;
    expect(data[0].label).toEqual({ show: false });
    expect(data[2].label).toEqual({ formatter: "classic" });
  });
});

describe("detail tooltip", () => {
  it("installs the formatter only when a datum carries detail rows", () => {
    const plain: Record<string, unknown> = { series: [{ data: [1, 2] }], tooltip: { trigger: "axis" } };
    attachDetailTooltip(plain);
    expect((plain.tooltip as Record<string, unknown>).formatter).toBeUndefined();

    const detailed: Record<string, unknown> = {
      series: [{ data: [{ value: 1, detail: [{ label: "who", value: "A" }] }] }],
      tooltip: { trigger: "axis" },
    };
    attachDetailTooltip(detailed);
    expect((detailed.tooltip as Record<string, unknown>).formatter).toBe(detailTooltipFormatter);
  });

  it("renders header, series lines, and escaped detail rows without duplicates", () => {
    const param = (series: string) => ({
      axisValueLabel: "2026-02-02",
      seriesName: series,
      marker: "<span>*</span>",
      value: 5,
      data: { detail: [{ label: "note<b>", value: 'says "hi"' }] },
    });
    const html = detailTooltipFormatter([param("amount"), param("index")]);
    expect(html).toContain("2026-02-02");
    expect(html).toContain("amount: 5");
    expect(html).not.toContain("<span>");
    expect(html).toContain("index: 5");
    // Detail values are escaped and deduped across series sharing the record.
    expect(html).toContain("note&lt;b&gt;: says &quot;hi&quot;");
    expect(html.match(/note&lt;b&gt;/g)).toHaveLength(1);
  });
});

it("contains an asynchronous chart failure without hiding sibling prose",async()=>{
 const warn=vi.spyOn(console,"warn").mockImplementation(()=>{});
 setOption.mockImplementationOnce(()=>{throw new Error("synthetic chart render failure")});
 const view=render(<><p>Readable sibling</p><EChartsBlock option={{series:[]}} /></>);
 await waitFor(()=>expect(view.getByText(/Chart is unavailable/)).toBeTruthy());
 expect(view.getByText("Readable sibling")).toBeTruthy();
 view.unmount();warn.mockRestore();
});

it("does not restart a chart for unchanged fenced source on parent polling renders", async () => {
  const text = JSON.stringify({ title: { text: "Stable chart" }, series: [{ type: "line", data: [1, 2] }] });
  const view = render(<EChartsFence text={text} />);
  await waitFor(() => expect(view.container.querySelector(".viewspec-chart")).not.toBeNull());
  await waitFor(() => expect(setOption).toHaveBeenCalled());
  const chart = view.container.querySelector(".viewspec-chart");
  const calls = setOption.mock.calls.length;
  view.rerender(<EChartsFence text={text} />);
  await Promise.resolve();
  expect(view.container.querySelector(".viewspec-chart")).toBe(chart);
  expect(setOption).toHaveBeenCalledTimes(calls);
  view.rerender(<EChartsFence text={text.replace("Stable chart", "Updated chart")} />);
  await waitFor(() => expect(setOption).toHaveBeenCalledTimes(calls + 1));
  expect(view.container.querySelector(".viewspec-chart")).toBe(chart);
});

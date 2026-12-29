import { act, fireEvent, render, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { MarkdownView } from "../MarkdownView";
import { ChartFilterScope } from "./ChartFilters";
import { EChartsBlock } from "./EChartsBlock";

type Handler = (params: unknown) => void;
const charts = vi.hoisted(() => new WeakMap<HTMLElement, {
  option: Record<string, unknown>;
  events: Map<string, Handler>;
  setOption: (option: Record<string, unknown>) => void;
  on: (name: string, handler: Handler) => void;
  off: (name: string) => void;
  dispose: () => void;
}>());
vi.mock("echarts", () => ({
  getInstanceByDom: (el: HTMLElement) => charts.get(el),
  init(el: HTMLElement) {
    const events = new Map<string, Handler>();
    const chart = {
      option: {}, events,
      setOption: (option: Record<string, unknown>) => { chart.option = option; },
      on: (name: string, handler: Handler) => events.set(name, handler),
      off: (name: string) => events.delete(name),
      dispose: () => charts.delete(el),
    };
    charts.set(el, chart);
    return chart;
  },
}));
const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));
afterEach(() => navigate.mockClear());

function fence(option: unknown) {
  return "```echarts\n" + JSON.stringify(option) + "\n```\n\n";
}

function overview(group = "week") {
  return fence({
    _trackFigure: { title: "Totals", crossFilter: { group, role: "source" } },
    xAxis: { type: "category", data: ["A", "B", "C", "D"] },
    series: [{ type: "bar", data: [1, 2, 3, 4] }],
  });
}

function details(group = "week", title = "Open") {
  return fence({
    _trackFigure: { title, crossFilter: { group, role: "target" } },
    yAxis: { type: "category", inverse: true, data: ["B", "C", "A"] },
    series: [{ type: "bar", data: [{ value: 0, note: "72" }, null, { value: 1, note: "73" }] }],
    dataZoom: [{ start: 10 }],
  });
}

const body = overview() + details();
const selector = { name: "Filter by week" };
const clear = { name: "Clear week filter" };

it("clears only the affected pane when a source can replace its data at another width", () => {
  const source = {
    _trackFigure: { title: "Totals", crossFilter: { group: "week", role: "source" } },
    xAxis: { type: "category", data: ["A", "B"] }, series: [{ type: "bar", data: [1, 2] }],
  };
  const target = {
    _trackFigure: { title: "Detail", crossFilter: { group: "week", role: "target" } },
    yAxis: { type: "category", data: ["B", "A", "A"] }, series: [{ type: "bar", data: [0, 2, null] }],
  };
  const responsive = {
    ...source, media: [{ query: { maxWidth: 500 }, option: { series: [{ data: [null, 2] }] } }],
  };
  const pane = (option: Record<string, unknown>) => (
    <ChartFilterScope source="same note">
      <EChartsBlock option={option} />
      <EChartsBlock option={target} />
    </ChartFilterScope>
  );
  const view = render(<>{pane(source)}{pane(source)}</>);
  const [first, second] = view.getAllByRole("combobox", selector);
  fireEvent.change(first, { target: { value: "A" } });
  fireEvent.change(second, { target: { value: "B" } });
  expect(view.getByText("week · A")).toBeInTheDocument();

  view.rerender(<>{pane(responsive)}{pane(source)}</>);
  expect(view.getAllByRole("img", { name: "Totals" })).toHaveLength(2);
  expect(view.getByRole("combobox", selector)).toHaveValue("B");
  expect(view.getByText("week · All categories")).toBeInTheDocument();

  view.rerender(<>{pane(source)}{pane(source)}</>);
  const menus = view.getAllByRole("combobox", selector);
  expect(menus[0]).toHaveValue("");
  expect(menus[1]).toHaveValue("B");
});

it("selects by click, preserves the full source and follows the filtered target's own evidence", async () => {
  const view = render(<MarkdownView markdown={body + details("week", "Closed")} vault="work" />);
  const plot = (name: string) => charts.get(view.getByRole("img", { name }));
  await waitFor(() => expect(plot("Totals")?.events.get("click")).toBeDefined());
  const source = plot("Totals")!;
  const complete = source.option;
  const click = () => act(() => source.events.get("click")!({ componentType: "series", name: "B", data: 2, dataIndex: 1 }));
  click();
  expect(view.getByRole("combobox", selector)).toHaveValue("B");
  for (const title of ["Open", "Closed"]) {
    await waitFor(() => expect(plot(title)?.option).toMatchObject({
      yAxis: { inverse: true, data: ["B"] }, series: [{ data: [{ value: 0, note: "72" }] }],
    }));
    expect(plot(title)?.option).not.toHaveProperty("dataZoom");
  }
  expect(source.option).toBe(complete);
  expect(navigate).not.toHaveBeenCalled();
  const target = plot("Open")!;
  const data = (target.option.series as { data: unknown[] }[])[0].data[0];
  act(() => target.events.get("click")!({ data, dataIndex: 0, componentType: "series" }));
  expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "work~72" } });
  click();
  expect(view.getByRole("combobox", selector)).toHaveValue("");
  await waitFor(() => expect(target.option).toMatchObject({ yAxis: { data: ["B", "C", "A"] }, dataZoom: [{ start: 10 }] }));
});

it("lets the selector change and clear a missing or absent match, including from the target", async () => {
  const view = render(<MarkdownView markdown={body + details("year", "Other")} />);
  const select = view.getByRole("combobox", selector);
  fireEvent.change(select, { target: { value: "C" } });
  expect(view.getByText("No readings for C.")).toBeInTheDocument();
  expect(view.queryByRole("img", { name: "Open" })).toBeNull();
  expect(view.getByText("year · All categories")).toBeInTheDocument();
  fireEvent.change(select, { target: { value: "D" } });
  const empty = view.getByText("No matching category for D.");
  fireEvent.click(within(empty.closest("figure")!).getByRole("button", clear));
  expect(select).toHaveValue("");
  expect(view.getByRole("img", { name: "Open" })).toBeInTheDocument();
  fireEvent.change(select, { target: { value: "A" } });
  expect(view.getByText("week · A")).toBeInTheDocument();
  fireEvent.change(select, { target: { value: "" } });
  for (const button of view.getAllByRole("button", clear)) expect(button).toBeDisabled();
});

it("invalidates a choice while two sources claim the group and recovers when one leaves", () => {
  const view = render(<MarkdownView markdown={body} />);
  fireEvent.change(view.getByRole("combobox", selector), { target: { value: "D" } });
  view.rerender(<MarkdownView markdown={body + overview()} />);
  expect(view.getAllByText(/Multiple sources for week/)).toHaveLength(3);
  expect(view.queryByRole("combobox")).toBeNull();
  expect(view.getByRole("img", { name: "Open" })).toBeInTheDocument();
  view.rerender(<MarkdownView markdown={body} />);
  expect(view.getByRole("combobox", selector)).toHaveValue("");
  expect(view.getByText("week · All categories")).toBeInTheDocument();
});

it("isolates same-note panes, includes and previews, then resets on a new document or body", () => {
  const page = render(<MarkdownView noteId="one" markdown={body + "![[Excerpt]]"}
    includes={[{ line: body.split("\n").length - 1, caption: "Excerpt", lines: body.split("\n") }]} />);
  const pane = render(<MarkdownView noteId="one" markdown={body} />);
  const preview = render(<MarkdownView markdown={body} />);
  const [main, included] = within(page.container).getAllByRole("combobox", selector);
  fireEvent.change(main, { target: { value: "C" } });
  expect(included).toHaveValue("");
  for (const view of [pane, preview]) {
    const select = within(view.container).getByRole("combobox", selector);
    expect(select).toHaveValue("");
    fireEvent.change(select, { target: { value: "B" } });
  }
  expect(main).toHaveValue("C");
  pane.rerender(<MarkdownView noteId="two" markdown={body} />);
  preview.rerender(<MarkdownView markdown={body + "More text"} />);
  for (const view of [pane, preview]) expect(within(view.container).getByRole("combobox", selector)).toHaveValue("");
});

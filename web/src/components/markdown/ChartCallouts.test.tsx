import { fireEvent, render, screen, within } from "@testing-library/react";
import type { ECharts } from "echarts";
import { describe, expect, it, vi } from "vitest";
import { ChartCallouts, chartCallouts, groupCallouts, positionCallouts } from "./ChartCallouts";

function annotation(order: number, label: string, href = "") {
  return {
    coord: ["W3", 12], label: { formatter: label },
    annotation: { order, index: 2, series: order === 1 ? "Plan" : "Reviews", value: 12, label, href },
  };
}

function option() {
  return { series: [
    { markPoint: { data: [annotation(0, "Reached", "https://example.org/a"), annotation(2, "Two reviewers")] } },
    { markPoint: { data: [annotation(1, "Target", "https://example.org/b")] } },
  ] };
}

describe("data point annotations", () => {
  it("keeps authored order across series and leaves foreign markers untouched", () => {
    const input = option();
    const marker = { coord: ["W3", 2], label: { formatter: "manual" } };
    const extra = { series: [{ markPoint: { data: [
      marker, annotation(1, "Invalid", "javascript:alert(1)"),
      annotation(2, "Credentials", "https://user:pass@example.org"),
      { coord: ["W3", NaN], annotation: { label: "missing", value: 0 } },
    ] } }] };
    expect(chartCallouts(input).map((c) => c.label)).toEqual(["Reached", "Target", "Two reviewers"]);
    const clone = structuredClone(input);
    chartCallouts(clone, true);
    expect(clone.series[0].markPoint.data[0].label).toEqual({ show: false });
    expect(input.series[0].markPoint.data[0].label).toEqual({ formatter: "Reached" });
    expect(chartCallouts(extra, true).map((c) => c.href)).toEqual([undefined, undefined]);
    expect(marker.label).toEqual({ formatter: "manual" });
  });

  it("recalculates overlapping labels in pixels and keeps labels inside the chart", () => {
    const [a, b, c] = chartCallouts(option());
    const anchors = [{ x: 4, y: 7, point: a }, { x: 50, y: 13, point: b }, { x: 294, y: 150, point: c }];
    const groups = groupCallouts(anchors, 300, 5);
    expect(groups.map((g) => g.anchors.length)).toEqual([2, 1]);
    expect(groups[0].left).toBe(0);
    expect(groups[0].top).toBeGreaterThan(7);
    expect(groups[1].left + groups[1].width).toBe(300);
    anchors[1].x = 175;
    expect(groupCallouts(anchors, 300, 5)).toHaveLength(3);
  });

  it("uses the true bar endpoint and hides filtered or zoomed-out points", () => {
    const points = chartCallouts(option());
    const model = {
      getSeriesByIndex: (i: number) => ({
        subType: "bar", i, getData: () => ({
          indexOfRawIndex: (index: number) => index,
          getItemLayout: () => ({ x: 125, y: 200, width: 30, height: -40 }),
        }),
      }),
      isSeriesFiltered: (series: { i: number }) => series.i === 1,
    };
    const containPixel = vi.fn(() => true);
    const chart = {
      getModel: () => model, getWidth: () => 300, convertToPixel: () => [100, 120], containPixel,
    } as unknown as ECharts;
    const grouped = positionCallouts(chart, points, 0);
    expect(grouped[0].anchors).toHaveLength(2);
    expect(grouped[0].anchors[0]).toMatchObject({ x: 140, y: 160 });
    containPixel.mockReturnValue(false);
    expect(positionCallouts(chart, points, 0)).toEqual([]);
  });

  it("offers all overlapping annotations and links outside the image role", () => {
    const points = chartCallouts(option());
    const groups = groupCallouts(points.map((point) => ({ point, x: 125, y: 120 })), 320, 35);
    render(<ChartCallouts points={points} groups={groups} fixed={false} />);
    const button = screen.getByRole("button", { name: /Reached.*2 more/ });
    expect(button).toHaveTextContent("+2");
    fireEvent.click(button);
    const dialog = screen.getByRole("dialog", { name: "Point annotations" });
    expect(within(dialog).getAllByRole("listitem")).toHaveLength(3);
    expect(within(dialog).getByText("Plan · W3 · 12")).toBeVisible();
    expect(within(dialog).getAllByRole("link").map((link) => link.getAttribute("href")))
      .toEqual(["https://example.org/a", "https://example.org/b"]);
    fireEvent.click(within(dialog).getByLabelText("Close annotations"));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("retains the full transcript before layout and in a static figure", () => {
    const points = chartCallouts(option());
    const groups = groupCallouts(points.map((point) => ({ point, x: 125, y: 120 })), 320, 35);
    const view = render(<ChartCallouts points={points} fixed={false} />);
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
    view.rerender(<ChartCallouts points={points} groups={groups} fixed />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
    expect(screen.getAllByRole("link")).toHaveLength(2);
  });
});

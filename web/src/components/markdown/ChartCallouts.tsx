import { useEffect, useRef, useState } from "react";
import type { ECharts } from "echarts";
import { IconX, RailIcon } from "../icons";
import { chartSourceLink } from "./ChartFigure";

interface Callout {
  order: number;
  x: string;
  value: number;
  level: number;
  series: string;
  seriesIndex: number;
  index: number;
  label: string;
  href?: string;
}

// Only Track's own annotation payload opts a markPoint into the DOM layer.
// A raw ECharts fence can contain arbitrary marks and untrusted source links.
export function chartCallouts(option: Record<string, unknown>, suppress = false): Callout[] {
  const points: Callout[] = [];
  if (!Array.isArray(option.series)) return points;
  option.series.forEach((series, seriesIndex) => {
    const data = series?.markPoint?.data;
    if (!Array.isArray(data)) return;
    for (const item of data) {
      const a = item?.annotation;
      if (!a || typeof a.label !== "string" || !a.label.trim() || !Number.isFinite(a.value) ||
          !Array.isArray(item.coord) || typeof item.coord[0] !== "string" || !Number.isFinite(item.coord[1])) continue;
      points.push({
        order: Number.isInteger(a.order) ? a.order : points.length,
        x: item.coord[0], value: a.value, level: item.coord[1], label: a.label, href: chartSourceLink(a.href),
        series: typeof a.series === "string" ? a.series : "", seriesIndex, index: a.index,
      });
      if (suppress) {
        item.label = { show: false };
        item.symbolSize = 0;
      }
    }
  });
  return points.sort((a, b) => a.order - b.order);
}

interface Anchor { point: Callout; x: number; y: number }
export interface CalloutGroup {
  left: number;
  top: number;
  width: number;
  anchors: Anchor[];
}

// Reserve room for the count before placing labels. Adding a second item to
// one group must not push that label over a previously placed neighbour.
export function groupCallouts(anchors: Anchor[], width: number, plotTop: number): CalloutGroup[] {
  const groups: CalloutGroup[] = [];
  for (const anchor of anchors) {
    const { point, x, y } = anchor;
    const size = Math.min(width, 156, 56 + Array.from(point.label).length * 8);
    const left = Math.min(width - size, Math.max(0, x - size / 2));
    const top = y - 37 < plotTop ? y + 9 : y - 37;
    const group = groups.find((g) =>
      (Math.abs(g.anchors[0].x - x) < 16 && Math.abs(g.anchors[0].y - y) < 16) ||
      (Math.abs(g.top - top) < 32 && left < g.left + g.width + 4 && g.left < left + size + 4));
    if (group) group.anchors.push(anchor);
    else groups.push({ left, top, width: size, anchors: [anchor] });
  }
  return groups;
}

// Coordinate conversion alone gives a category's centre. A grouped bar can
// sit to either side, and a stacked bar's visible end moves on legend changes.
// Use its laid-out rectangle when available, falling back to axis coordinates.
interface SeriesModel {
  subType?: string;
  getData(): {
    indexOfRawIndex(index: number): number;
    getItemLayout(index: number): { x: number; y: number; width: number; height: number } | undefined;
  };
}
interface ChartModel {
  getSeriesByIndex(index: number): SeriesModel | undefined;
  isSeriesFiltered(series: SeriesModel): boolean;
}

export function positionCallouts(chart: ECharts, points: Callout[], top: number): CalloutGroup[] {
  const model = (chart as unknown as { getModel?(): ChartModel }).getModel?.();
  const anchors: Anchor[] = [];
  for (const point of points) {
    const series = model?.getSeriesByIndex(point.seriesIndex);
    if (series && model?.isSeriesFiltered(series)) continue;
    let pixel = chart.convertToPixel({ seriesIndex: point.seriesIndex }, [point.x, point.level]);
    if (point.series && series?.subType === "bar" && Number.isInteger(point.index)) {
      const data = series.getData();
      const index = data.indexOfRawIndex(point.index);
      if (index < 0) continue;
      const bar = data.getItemLayout(index);
      if (bar) pixel = [bar.x + bar.width / 2, bar.y + bar.height];
    }
    if (!pixel || !Number.isFinite(pixel[0]) || !Number.isFinite(pixel[1]) ||
        !chart.containPixel({ gridIndex: 0 }, pixel)) continue;
    anchors.push({ point, x: pixel[0], y: pixel[1] });
  }
  return groupCallouts(anchors, chart.getWidth(), top);
}

function CalloutList({ points }: { points: Callout[] }) {
  return (
    <ol className="chart-callout-list" aria-label="Point annotations">
      {points.map((point, i) => (
        <li key={i}>
          <strong>{[point.series, point.x, String(point.value)].filter(Boolean).join(" · ")}</strong>
          <div>{point.label}</div>
          {point.href ? <a href={point.href} target="_blank" rel="noopener noreferrer">{new URL(point.href).host} ↗</a> : null}
        </li>
      ))}
    </ol>
  );
}

function CalloutDialog({ points, onClose }: { points: Callout[]; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => { dialog.current?.showModal(); }, []);
  return (
    <dialog
      className="modal-card chart-callout-dialog"
      aria-label="Point annotations"
      ref={dialog}
      onClose={onClose}
      onClick={(e) => { if (e.target === dialog.current) dialog.current.close(); }}
    >
      <header>
        <strong>Point annotations</strong>
        <button className="graph-reset" type="button" aria-label="Close annotations" onClick={() => dialog.current?.close()}>
          <RailIcon Icon={IconX} size={15} />
        </button>
      </header>
      <CalloutList points={points} />
    </dialog>
  );
}

export function ChartCallouts({ points, groups, fixed }: {
  points: Callout[];
  groups?: CalloutGroup[];
  fixed: boolean;
}) {
  const [selected, setSelected] = useState<Callout[]>();
  useEffect(() => setSelected(undefined), [points]);
  if (!points.length) return null;
  return (
    <>
      {groups?.map(({ left, top, width, anchors }) => {
        const first = anchors[0].point;
        const extra = anchors.length - 1;
        const content = (
          <>
            <span>{first.label}</span>
            {extra > 0 ? <strong>+{extra}</strong> : null}
          </>
        );
        return (
          <div key={first.order} className="chart-callout-group">
            {anchors.map((a, i) => <span key={i} className="chart-callout-dot" style={{ left: a.x, top: a.y }} />)}
            {fixed ? <span className="chart-callout" style={{ left, top, width }}>{content}</span> : (
              <button type="button" className="chart-callout" style={{ left, top, width }}
                aria-haspopup="dialog"
                aria-label={`${first.label}, ${[first.series, first.x].filter(Boolean).join(" ")}, ${first.value}${extra ? `, ${extra} more` : ""}`}
                onClick={() => setSelected(anchors.map((a) => a.point))}
              >
                {content}
              </button>
            )}
          </div>
        );
      })}
      {fixed || !groups ? <CalloutList points={points} /> : null}
      {selected ? <CalloutDialog points={selected} onClose={() => setSelected(undefined)} /> : null}
    </>
  );
}

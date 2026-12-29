type Fields = Record<string, unknown>;

function fields(value: unknown): Fields | undefined {
  return value && typeof value === "object" && !Array.isArray(value) ? value as Fields : undefined;
}

function categoryAxis(raw: unknown) {
  const axis = fields(Array.isArray(raw) && raw.length === 1 ? raw[0] : raw);
  return axis?.type === "category" ? axis : undefined;
}

function reading(item: unknown) {
  const point = fields(item);
  return point ? point.value : item;
}

interface CategorySeries extends Fields {
  data: unknown[];
}

export interface ChartLink {
  group: string;
  role: "source" | "target";
  axis: Fields;
  axisName: "xAxis" | "yAxis";
  categories: (string | number)[];
  series: CategorySeries[];
  choices: string[];
}

// Raw ECharts fences bypass View Spec validation. Only accept the aligned,
// one-item-per-category shape that the Go category-series renderer emits.
export function chartLink(option: Fields): ChartLink | null {
  const figure = fields(option._trackFigure);
  const link = fields(figure?.crossFilter);
  if (!figure || !link || typeof figure.title !== "string" || !figure.title.trim()) return null;
  if (figure.interaction !== undefined && figure.interaction !== "explore") return null;
  const { group, role } = link;
  if (typeof group !== "string" || !group || group.trim() !== group || /[\r\n]/.test(group)) return null;
  if (role !== "source" && role !== "target") return null;
  if (option.dataset || option.baseOption || option.timeline || option.options) return null;
  // ECharts reapplies matching media options after setOption and on resize.
  // A rule can silently undo a filtered axis or change the source's choices.
  if (Array.isArray(option.media) && option.media.some((rule) => {
    const override = fields(fields(rule)?.option);
    return override && ["xAxis", "yAxis", "series", "dataset", "dataZoom"].some((key) => key in override);
  })) return null;
  const x = categoryAxis(option.xAxis);
  const y = categoryAxis(option.yAxis);
  const axis = x ?? y;
  if (!axis || (x && y)) return null;
  const categories = axis.data ?? [];
  if (!Array.isArray(categories) || categories.some((c) => typeof c !== "string" && !Number.isFinite(c))) return null;
  const series: CategorySeries[] = [];
  const available = new Set<string>();
  const entries = option.series === null && !categories.length ? [] :
    Array.isArray(option.series) ? option.series : [option.series];
  for (const raw of entries) {
    const item = fields(raw);
    if (!item || typeof item.type !== "string" || !["line", "bar", "scatter"].includes(item.type) || item.encode || item.sampling) return null;
    if (role === "target" && (item.markArea || item.markPoint || item.markLine)) return null;
    const data = item.data ?? [];
    if (!Array.isArray(data) || data.length !== categories.length) return null;
    for (let i = 0; i < data.length; i++) {
      const point = fields(data[i]);
      if (role === "source" && (point?.note != null || point?.href != null || point?.name != null)) return null;
      const value = reading(data[i]);
      if (value === null) continue;
      if (!Number.isFinite(value)) return null;
      available.add(String(categories[i]));
    }
    series.push({ ...item, data });
  }
  const choices = [...new Set(categories.map(String).filter((c) => c.trim() && available.has(c)))];
  return { group, role, axis, axisName: x ? "xAxis" : "yAxis", categories, series, choices };
}

// Select on the target's own category values. A zoom window, source order or
// filtered-out record can make the source's index meaningless in this plot.
export function filterChart(option: Fields, link: ChartLink | null, selection: string | null) {
  if (link?.role !== "target" || selection === null) return { option };
  const indexes = link.categories.flatMap((c, i) => String(c) === selection ? [i] : []);
  if (!indexes.length) return { option, empty: "No matching category for " + selection + "." };
  if (!link.choices.includes(selection)) return { option, empty: "No readings for " + selection + "." };

  const axis = { ...link.axis, data: indexes.map((i) => link.categories[i]) };
  const series = link.series.map((entry) => {
    const data = indexes.map((i) => entry.data[i]);
    if (entry.type !== "line") return { ...entry, data };
    // A line or area segment needs two neighbours, but one surviving point
    // must still be visible and retain its evidence and original value.
    return {
      ...entry, data, showSymbol: true, showAllSymbol: true, connectNulls: false,
      ...(entry.symbol === "none" ? { symbol: "circle" } : {}),
      ...(entry.symbolSize === 0 ? { symbolSize: 7 } : {}),
    };
  });
  const filtered: Fields = {
    ...option,
    [link.axisName]: Array.isArray(option[link.axisName]) ? [axis] : axis,
    series: Array.isArray(option.series) ? series : series[0],
  };
  // Old range offsets address the full axis. Clearing the selection restores
  // the original option, including its zoom controls.
  delete filtered.dataZoom;
  return { option: filtered };
}

export function clickedCategory(link: ChartLink, params: unknown): string | null {
  const event = fields(params);
  if (event?.componentType !== "series" || !Number.isFinite(reading(event.data))) return null;
  const index = typeof event.dataIndex === "number" ? event.dataIndex : -1;
  const raw = event.name === "" || event.name == null ? link.categories[index] : event.name;
  if (typeof raw !== "string" && typeof raw !== "number") return null;
  return link.choices.includes(String(raw)) ? String(raw) : null;
}

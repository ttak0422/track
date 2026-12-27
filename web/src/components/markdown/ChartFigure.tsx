import type { ReactNode } from "react";

function text(value: unknown) {
  return typeof value === "string" ? value.trim() : "";
}

function dimension(value: unknown, min: number, max: number) {
  return typeof value === "number" && Number.isInteger(value) && value >= min && value <= max ? value : undefined;
}

// The same component accepts raw ECharts JSON. Never let a raw extension
// inject a link or React props skipped by View Spec validation.
export function chartSourceLink(value: unknown) {
  if (typeof value !== "string" || !/^https?:\/\/[^/\s]/i.test(value) || /[\s\\]/.test(value)) return;
  try {
    const url = new URL(value);
    if (!url.username && !url.password) return url.href;
  } catch {
    // A malformed link still has a useful citation label.
  }
}

export function chartFigure(value: unknown) {
  if (!value || typeof value !== "object") return;
  const f = value as Record<string, unknown>;
  const title = text(f.title);
  if (!title) return;
  const sources = (Array.isArray(f.sources) ? f.sources : []).flatMap((s: unknown) => {
    if (!s || typeof s !== "object") return [];
    const { label, href } = s as Record<string, unknown>;
    return text(label) ? [{ label: text(label), href: chartSourceLink(href) }] : [];
  });
  const interaction = f.interaction === "static" || f.interaction === "inspect" ? f.interaction : "explore";
  return {
    title, subtitle: text(f.subtitle), guide: text(f.guide),
    caption: text(f.caption), author: text(f.author), sources,
    hint: interaction === "static" ? "" : text(f.hint),
    width: dimension(f.width, 320, 2400), height: dimension(f.height, 300, 1600), interaction,
  };
}

interface ChartFigureProps {
  figure: ReturnType<typeof chartFigure>;
  seriesKey: string[];
  controls?: ReactNode;
  children: ReactNode;
}

export function ChartFigure({ figure, seriesKey, controls, children }: ChartFigureProps) {
  const hasCaption = figure && (figure.caption || figure.author || figure.sources.length > 0 || figure.hint);
  return (
    <figure className="viewspec-chart-wrap" data-interaction={figure?.interaction} style={{ maxWidth: figure?.width }}>
      {figure ? (
        <header className="chart-heading">
          <strong>{figure.title}</strong>
          {figure.subtitle ? <div>{figure.subtitle}</div> : null}
          {figure.guide ? <div>{figure.guide}</div> : null}
        </header>
      ) : null}
      {controls}
      <div className="chart-plot">{children}</div>
      {seriesKey.length > 0 || hasCaption ? (
        <figcaption>
          {seriesKey.length > 0 ? (
            <div className="chart-series-key" aria-label="Series styles">
              {seriesKey.map((label, i) => <span key={i}>{label}</span>)}
            </div>
          ) : null}
          {hasCaption ? (
            <div className="chart-caption">
              {figure.caption ? <div>{figure.caption}</div> : null}
              {figure.author ? <div>By {figure.author}</div> : null}
              {figure.sources.map((s, i) => (
                <div key={i}>Source: {s.href ? <a href={s.href}>{s.label}</a> : s.label}</div>
              ))}
              {figure.hint ? <div>{figure.hint}</div> : null}
            </div>
          ) : null}
        </figcaption>
      ) : null}
    </figure>
  );
}

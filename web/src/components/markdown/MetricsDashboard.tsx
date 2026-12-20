import { CodeBlock } from "./CodeBlock";

// The exporter resolves charts. Quoted examples remain source.
export function MetricsDashboard({ text }: { text: string }) {
  return <CodeBlock lang="json" text={text} />;
}
import { memo } from "react";
import { EChartsBlock } from "./EChartsBlock";
export interface MetricsDashboardResponse {
  title: string;
  panels: { title: string; unit?: string; x: number; width: number; source: string;
    latest_observation?: string; data_updated_at?: string; points: number; missing: number;
    gaps: {time: string; entity: string; reason: string}[]; series: Record<string, string>[]; echarts: Record<string, unknown> }[];
}
function DashboardContents({ view }: { view: MetricsDashboardResponse }) {
  return <>
      <h2>{view.title}</h2>
      <div className="metrics-dashboard-grid">
        {view.panels.map((panel, i) => <section key={i} className="metrics-dashboard-panel"
          style={{ gridColumn: `${panel.x + 1} / span ${panel.width}` }} aria-label={panel.title || `Panel ${i + 1}`}>
          {panel.points === 0 ? <p>No observations in this period.</p> : <EChartsBlock option={panel.echarts} />}
          <p className="metrics-dashboard-meta">{panel.unit ? `Unit: ${panel.unit} · ` : ""}Data: {panel.source}<br />
            Latest observation: {panel.latest_observation || "none"}<br />
            File updated: {panel.data_updated_at || "unknown"} · {panel.points} observations · {panel.missing} missing
          </p>
          {panel.series.map((series, j) => <details key={j} className="metrics-dashboard-meta">
            <summary>{series.entity || series.metric} · {series.frequency || "frequency unknown"} · {series.unit || panel.unit || "unit unknown"}</summary>
            <dl>{Object.entries(series).filter(([, value]) => value).map(([key, value]) => <div key={key}><dt>{key}</dt><dd>{value}</dd></div>)}</dl>
          </details>)}
          {panel.gaps.length > 0 ? <details className="metrics-dashboard-meta"><summary>{panel.gaps.length} missing observations</summary>
            <ul>{panel.gaps.map((gap, j) => <li key={j}>{gap.time} · {gap.entity}: {gap.reason}</li>)}</ul>
          </details> : null}
        </section>)}
      </div>
    </>;
}

// The site exporter resolves vault bindings once. A snapshot has no live data endpoint or updates.
export const MetricsSnapshot = memo(function MetricsSnapshot({ text }: { text: string }) {
  try {
    const view = JSON.parse(text) as MetricsDashboardResponse;
    if (!view || typeof view.title !== "string" || !Array.isArray(view.panels) || !view.panels.every((panel) =>
      panel && typeof panel.title === "string" && typeof panel.source === "string" &&
      [panel.unit, panel.latest_observation, panel.data_updated_at].every((value) => value === undefined || typeof value === "string") &&
      Number.isInteger(panel.points) && panel.points >= 0 && Number.isInteger(panel.missing) && panel.missing >= 0 &&
      Number.isInteger(panel.x) && Number.isInteger(panel.width) && panel.x >= 0 && panel.width >= 1 && panel.x + panel.width <= 24 &&
      Array.isArray(panel.series) && panel.series.every((series) => series && typeof series === "object" && !Array.isArray(series) && Object.values(series).every((value) => typeof value === "string")) &&
      Array.isArray(panel.gaps) && panel.gaps.every((gap) => gap && typeof gap.time === "string" && typeof gap.entity === "string" && typeof gap.reason === "string") &&
      panel.echarts && typeof panel.echarts === "object" && !Array.isArray(panel.echarts)
    )) throw new Error("invalid snapshot");
    return <section className="metrics-dashboard" aria-label="Metrics dashboard snapshot">
      <p className="metrics-dashboard-meta">Published snapshot · observations at export time</p>
      <DashboardContents view={view} />
    </section>;
  } catch { return <CodeBlock lang="json" text={text} />; }
});

import { createContext, useCallback, useContext, useLayoutEffect, useMemo, useReducer, type Dispatch, type ReactNode } from "react";
import { chartLink, clickedCategory, filterChart } from "./chartCrossFilter";

type Group = { sources: number; selection: string | null };
type Action =
  | { kind: "register" | "remove"; group: string }
  | { kind: "choose"; group: string; selection: string | null };

function update(groups: Map<string, Group>, action: Action) {
  const current = groups.get(action.group) ?? { sources: 0, selection: null };
  const next = new Map(groups);
  if (action.kind === "choose") {
    if (current.sources !== 1) return groups;
    next.set(action.group, { sources: 1, selection: current.selection === action.selection ? null : action.selection });
  } else {
    // Losing the source or gaining a second one invalidates the selection.
    const sources = current.sources + (action.kind === "register" ? 1 : -1);
    if (sources > 0) next.set(action.group, { sources, selection: null });
    else next.delete(action.group);
  }
  return next;
}

const Scope = createContext<{ groups: Map<string, Group>; dispatch: Dispatch<Action>; source: string } | null>(null);

// Each MarkdownView owns its selections, including an included note, a preview
// or another pane showing the same document. Nothing enters the global cache.
export function ChartFilterScope({ source, children }: { source: string; children: ReactNode }) {
  const [groups, dispatch] = useReducer(update, new Map<string, Group>());
  const scope = useMemo(() => ({ groups, dispatch, source }), [groups, source]);
  return <Scope.Provider value={scope}>{children}</Scope.Provider>;
}

export function useChartFilter(option: Record<string, unknown>) {
  const scope = useContext(Scope);
  const dispatch = scope?.dispatch;
  const link = useMemo(() => chartLink(option), [option]);
  const sourceGroup = link?.role === "source" ? link.group : null;
  const available = sourceGroup && JSON.stringify(link?.choices);
  useLayoutEffect(() => {
    if (!dispatch || !sourceGroup) return;
    dispatch({ kind: "register", group: sourceGroup });
    return () => dispatch({ kind: "remove", group: sourceGroup });
  }, [dispatch, sourceGroup, available, scope?.source]);

  const group = link && scope?.groups.get(link.group);
  const selection = group?.selection ?? null;
  const conflict = (group?.sources ?? 0) > 1;
  const display = useMemo(() => filterChart(option, link, selection), [option, link, selection]);
  const choose = useCallback((value: string | null) => {
    if (link) dispatch?.({ kind: "choose", group: link.group, selection: value });
  }, [dispatch, link]);
  const click = useCallback((params: unknown) => {
    if (!link || conflict) return false;
    const category = clickedCategory(link, params);
    if (category === null) return false;
    choose(category);
    return true;
  }, [choose, conflict, link]);

  if (!link || !scope) return { ...display, controls: null, select: undefined };
  if (conflict) return {
    ...display,
    controls: <div className="chart-filter" role="status">Multiple sources for {link.group}. Use one source chart.</div>,
    select: undefined,
  };
  const controls = (
    <div className="chart-filter">
      {sourceGroup ? (
        <label>
          Filter by {link.group}
          <select
            value={selection ?? ""}
            disabled={!link.choices.length}
            onChange={(event) => choose(event.currentTarget.value || null)}
          >
            <option value="">All categories</option>
            {link.choices.map((label) => <option key={label} value={label}>{label}</option>)}
          </select>
        </label>
      ) : (
        <span role="status">{link.group} · {selection ?? "All categories"}</span>
      )}
      <button type="button" disabled={!selection} onClick={() => choose(null)} aria-label={"Clear " + link.group + " filter"}>Clear</button>
    </div>
  );
  return { ...display, controls, select: sourceGroup ? click : undefined };
}

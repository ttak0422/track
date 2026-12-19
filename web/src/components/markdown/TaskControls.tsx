import type { Element } from "hast";
import { type ReactNode, useState } from "react";
import { taskStates } from "../../taskStates";
import type { DateField } from "../../types";
// ElementProps is a copy of MarkdownView's, not an import of it: these components are values in its
// markdownComponents map, so importing back from there would close a module-level import cycle.
interface ElementProps {
  node?: Element;
  children?: ReactNode;
}

export function TaskCheck({ line, checked }: { line: number; checked: boolean }) {
  return <input type="checkbox" checked={checked} disabled readOnly />;
}
function TaskRowDate({ field, value }: { field: DateField; value: string }) {
  const marker = field === "sched" ? "▷" : "!";
  return <>{value ? `${marker} ${value}` : ""}</>;
}
function TaskRowState({ name, done }: { name: string; done: boolean }) {
  const className = `task-row-state${done ? " task-row-state-done" : ""}`;
  return <span className={className}>{name}</span>;
}

type TaskRowProps = {
  line?: unknown;
  state?: unknown;
  done?: unknown;
  sched?: unknown;
  due?: unknown;
  depth?: unknown;
};

// TaskTable renders a notation-bearing checklist as one sortable table. Sorting is view-only (the
// note keeps its order); STATE sorts by the state-set order, the date columns sort empties last, and
// a third click on a header returns to the source order.
export function TaskTable({ node, children }: ElementProps) {
  const [sort, setSort] = useState<{ key: "state" | DateField; asc: boolean } | null>(null);
  const rowNodes = (node?.children ?? []).filter((c): c is Element => c.type === "element");
  const rowEls = (Array.isArray(children) ? children : [children]).filter((c) => typeof c !== "string");
  let order = rowNodes.map((_, i) => i);
  if (sort) {
    const { key, asc } = sort;
    const valueOf = (i: number): number | string => {
      const p = (rowNodes[i].properties ?? {}) as TaskRowProps;
      if (key === "state") {
        return taskStates.findIndex((s) => s.name === String(p.state ?? ""));
      }
      return String(p[key] ?? "");
    };
    order = [...order].sort((a, b) => {
      const va = valueOf(a);
      const vb = valueOf(b);
      const emptyA = va === "";
      const emptyB = vb === "";
      if (emptyA !== emptyB) {
        return emptyA ? 1 : -1; // rows without the date always sink to the bottom
      }
      const cmp = va < vb ? -1 : va > vb ? 1 : a - b;
      return asc ? cmp : -cmp;
    });
  }
  const header = (key: "state" | DateField, label: string) => (
    <th>
      <button
        type="button"
        className="task-table-sort"
        onClick={() => setSort(sort?.key !== key ? { key, asc: true } : sort.asc ? { key, asc: false } : null)}
      >
        {label}
        {sort?.key === key ? (sort.asc ? " ▲" : " ▼") : ""}
      </button>
    </th>
  );
  return (
    <table className="task-table">
      <thead>
        <tr>
          {header("state", "STATE")}
          <th className="task-table-label">TASK</th>
          {header("sched", "SCHED")}
          {header("due", "DUE")}
        </tr>
      </thead>
      <tbody>{order.map((i) => rowEls[i])}</tbody>
    </table>
  );
}

// TaskRow is one table row: the state cell, the task text with its chips,
// and the date columns.
export function TaskRow({ node, children }: ElementProps) {
  const props = (node?.properties ?? {}) as TaskRowProps;
  const done = Boolean(props.done);
  const depth = Number(props.depth ?? 0);
  return (
    <tr className={`task-row${done ? " task-row-done" : ""}`}>
      <td className="task-row-state-cell">
        <TaskRowState name={String(props.state ?? "")} done={done} />
      </td>
      {/* Nesting from the source is an indent, not a nested table: the rows are flat so the whole
          checklist stays one sortable table. */}
      <td className="task-row-text" style={depth > 0 ? { paddingLeft: `${depth * 16}px` } : undefined}>
        {children}
      </td>
      <td className="task-row-date">
        <TaskRowDate field="sched" value={String(props.sched ?? "")} />
      </td>
      <td className="task-row-date task-row-due">
        <TaskRowDate field="due" value={String(props.due ?? "")} />
      </td>
    </tr>
  );
}

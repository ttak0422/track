import { useNavigate } from "@tanstack/react-router";
import { useEffect, useMemo, useRef, useState } from "react";
import { useNoteQuery } from "../queries";
import type { Graph, GraphEdge, NoteID } from "../types";
import { IconLink, IconX, RailIcon } from "./icons";

type ReferenceEdge = GraphEdge & { source_lines: number[] };

function hasLines(edge: GraphEdge): edge is ReferenceEdge {
  return Boolean(edge.source_lines?.length);
}

// A stroke can represent both A → B and B → A. The canvas identifies its endpoints,
// while the keyboard list names each direction separately. Both routes use the
// same published source lines and the same passage navigation as full-text search.
export function useGraphNavigation(graph?: Graph, beforeOpen?: () => void) {
  const navigate = useNavigate();
  const [picker, setPicker] = useState<{ graph: Graph; edges?: ReferenceEdge[] }>();

  function open(id: NoteID, line?: number) {
    setPicker(undefined);
    beforeOpen?.();
    void navigate({ to: "/notes/$noteId", params: { noteId: id }, ...(line ? { hash: `L${line}` } : {}) });
  }

  function onEdge(edge: GraphEdge) {
    if (!graph || !hasLines(edge)) return;
    // Keep a stable order even when rounding makes the other direction hit first.
    const directions = graph.edges.filter((other): other is ReferenceEdge =>
      hasLines(other) && (
        (other.source_id === edge.source_id && other.target_id === edge.target_id) ||
        (other.source_id === edge.target_id && other.target_id === edge.source_id)
      ),
    );
    if (directions.length > 1 || edge.source_lines.length > 1) {
      setPicker({ graph, edges: directions });
    } else {
      open(edge.source_id, edge.source_lines[0]);
    }
  }

  const enabled = graph?.edges.some(hasLines);
  const control = graph && enabled ? (
    <>
      <button
        type="button"
        className="graph-reset"
        aria-haspopup="dialog"
        aria-label="Browse graph references"
        title="Browse graph references"
        onClick={() => setPicker({ graph })}
      >
        <RailIcon Icon={IconLink} size={15} />
      </button>
      {picker && picker.graph === graph ? (
        <GraphReferences
          graph={graph}
          selected={picker.edges}
          open={open}
          dismiss={() => setPicker(undefined)}
        />
      ) : null}
    </>
  ) : null;

  return { control, onSelect: (id: NoteID) => open(id), onEdge: enabled ? onEdge : undefined };
}

type OpenLine = (id: NoteID, line: number) => void;

function GraphReferences({ graph, selected, open, dismiss }: {
  graph: Graph;
  selected?: ReferenceEdge[];
  open: OpenLine;
  dismiss: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [query, setQuery] = useState("");
  const [detail, setDetail] = useState<ReferenceEdge[] | undefined>(selected);
  const [limit, setLimit] = useState(100);
  const titles = useMemo(() => new Map(graph.nodes.map((n) => [n.note_id, n.title])), [graph]);
  const label = (e: GraphEdge) => `${titles.get(e.source_id)} → ${titles.get(e.target_id)}`;
  const filter = query.trim().toLowerCase();
  const matches = detail ? [] : graph.edges.filter((edge): edge is ReferenceEdge =>
    hasLines(edge) && (!filter || label(edge).toLowerCase().includes(filter)),
  );

  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  useEffect(() => {
    dialog.current?.querySelector<HTMLElement>("input, .graph-reference-row")?.focus();
  }, [detail]);

  return (
    <dialog
      ref={dialog}
      className="modal-card graph-references"
      aria-label="Graph references"
      onClose={(event) => {
        // The enlarged local graph is itself a dialog. Escape dismisses just the top one.
        event.stopPropagation();
        dismiss();
      }}
      onClick={(event) => {
        if (event.target === dialog.current) dialog.current.close();
      }}
    >
      <header>
        <h2>Graph references</h2>
        <button type="button" className="graph-reset" aria-label="Close references" onClick={() => dialog.current?.close()}>
          <RailIcon Icon={IconX} size={15} />
        </button>
      </header>
      {detail ? (
        <>
          {!selected ? <button type="button" className="graph-reference-back" onClick={() => setDetail(undefined)}>All references</button> : null}
          <div className="graph-reference-list">
            {detail.map((edge) => (
              <SourceLines key={edge.source_id} edge={edge} label={label(edge)} open={open} />
            ))}
          </div>
        </>
      ) : (
        <>
          <input
            type="search"
            className="modal-input"
            aria-label="Filter by note title"
            placeholder="Filter by note title"
            value={query}
            onChange={(event) => { setQuery(event.target.value); setLimit(100); }}
          />
          <div className="graph-reference-list">
            {matches.slice(0, limit).map((edge) => (
              <button
                key={JSON.stringify([edge.source_id, edge.target_id])}
                type="button"
                className="graph-reference-row"
                onClick={() => edge.source_lines.length === 1 ? open(edge.source_id, edge.source_lines[0]) : setDetail([edge])}
              >
                <span>{label(edge)}</span>
                <span>{edge.source_lines.length === 1 ? `L${edge.source_lines[0]}` : `${edge.source_lines.length} lines`}</span>
              </button>
            ))}
            {!matches.length ? <p className="muted">No matching references.</p> : null}
            {matches.length > limit ? (
              <button type="button" className="graph-reference-row" onClick={() => setLimit(limit + 100)}>Show more</button>
            ) : null}
          </div>
        </>
      )}
    </dialog>
  );
}

// Load excerpts for the selected direction(s) only. A missing or slow note
// needn't delay the line buttons, and snippets never travel in the graph.
function SourceLines({ edge, label, open }: { edge: ReferenceEdge; label: string; open: OpenLine }) {
  const note = useNoteQuery(edge.source_id);
  const lines = note.data?.note.body.split("\n");
  return (
    <section aria-label={label}>
      <h3>{label}</h3>
      {edge.source_lines.map((line) => (
        <button key={line} type="button" className="graph-reference-row" onClick={() => open(edge.source_id, line)}>
          <span className="graph-reference-excerpt">{lines?.[line - 1]?.trim()}</span>
          <span>L{line}</span>
        </button>
      ))}
    </section>
  );
}

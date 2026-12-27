import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Graph, GraphEdge } from "../types";
import { useGraphNavigation } from "./GraphNavigation";

const navigate = vi.hoisted(() => vi.fn());
const read = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));
vi.mock("../queries", () => ({ useNoteQuery: (id: string) => read(id) }));

const forward = { source_id: "a", target_id: "b", source_lines: [1, 3] };
const reverse = { source_id: "b", target_id: "a", source_lines: [2] };
const close = vi.fn();

function Controls({ graph }: { graph: Graph }) {
  const navigation = useGraphNavigation(graph, close);
  return (
    <>
      <button onClick={() => navigation.onSelect("a")}>Node</button>
      <button onClick={() => navigation.onEdge?.(graph.edges[0])}>Stroke</button>
      {navigation.control}
    </>
  );
}

function renderGraph(...edges: GraphEdge[]) {
  const graph = {
    center_id: "a",
    nodes: [
      { note_id: "a", file_kind: "note", title: "Alpha" },
      { note_id: "b", file_kind: "note", title: "Beta" },
    ],
    edges,
  };
  render(<Controls graph={graph} />);
}

beforeEach(() => {
  vi.clearAllMocks();
  read.mockImplementation((id) => ({
    data: { note: { body: id === "a" ? "First [[Beta]]\n\nLast [[Beta]]" : "\nReverse [[Alpha]]" } },
  }));
});

describe("graph references", () => {
  it("leaves nodes usable without offering unlocated edges", () => {
    renderGraph({ source_id: "a", target_id: "b" });
    expect(screen.queryByLabelText("Browse graph references")).toBeNull();
    fireEvent.click(screen.getByText("Stroke"));
    expect(navigate).not.toHaveBeenCalled();
    fireEvent.click(screen.getByText("Node"));
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "a" } });
  });

  it("opens a single source directly even when the current note is the target", () => {
    renderGraph(reverse);
    fireEvent.click(screen.getByText("Stroke"));
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "b" }, hash: "L2" });
    expect(close).toHaveBeenCalledOnce();
    expect(read).not.toHaveBeenCalled();
  });

  it("offers excerpts in both directions along a shared stroke", () => {
    renderGraph(forward, reverse);
    fireEvent.click(screen.getByText("Stroke"));
    const group = screen.getByRole("region", { name: "Alpha → Beta" });
    expect(within(group).getAllByRole("button")).toHaveLength(2);
    expect(within(group).getByRole("button", { name: /First/ })).toHaveFocus();
    expect(screen.getByText("Last [[Beta]]")).toBeVisible();
    fireEvent.click(screen.getByText("Reverse [[Alpha]]"));
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "b" }, hash: "L2" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("filters the keyboard list before reading excerpts and can choose a repeated reference", () => {
    renderGraph(forward, reverse);
    fireEvent.click(screen.getByLabelText("Browse graph references"));
    const filter = screen.getByRole("searchbox");
    expect(filter).toHaveFocus();
    fireEvent.change(filter, { target: { value: "missing" } });
    expect(screen.getByText("No matching references.")).toBeVisible();
    fireEvent.change(filter, { target: { value: "BETA" } });
    expect(screen.getByText("Beta → Alpha")).toBeVisible();
    expect(read).not.toHaveBeenCalled();
    fireEvent.click(screen.getByText("Alpha → Beta"));
    expect(read).toHaveBeenCalledWith("a");
    expect(read).not.toHaveBeenCalledWith("b");
    fireEvent.click(screen.getByText("All references"));
    expect(screen.getByRole("searchbox")).toHaveValue("BETA");
    fireEvent.click(screen.getByText("Alpha → Beta"));
    fireEvent.click(screen.getByText("Last [[Beta]]"));
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "a" }, hash: "L3" });
  });

  it("keeps lines available before the excerpt arrives and cancels without leaving the graph", () => {
    read.mockReturnValue({ data: undefined });
    renderGraph(forward);
    fireEvent.click(screen.getByText("Stroke"));
    expect(screen.getByRole("button", { name: "L3" })).toBeVisible();
    fireEvent.click(screen.getByLabelText("Close references"));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(close).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
  });

  it("filters the whole displayed graph before paging the list", () => {
    const nodes = Array.from({ length: 102 }, (_, i) => ({ note_id: String(i), file_kind: "note", title: `Note ${i}` }));
    const edges = nodes.slice(1).map((node) => ({ source_id: node.note_id, target_id: "0", source_lines: [2] }));
    render(<Controls graph={{ center_id: "0", nodes, edges }} />);
    fireEvent.click(screen.getByLabelText("Browse graph references"));
    expect(screen.queryByText("Note 101 → Note 0")).toBeNull();
    expect(screen.getByRole("button", { name: "Show more" })).toBeVisible();
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "101" } });
    fireEvent.click(screen.getByText("Note 101 → Note 0"));
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "101" }, hash: "L2" });
  });
});

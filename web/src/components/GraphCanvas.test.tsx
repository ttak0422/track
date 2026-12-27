import { fireEvent, render, waitFor } from "@testing-library/react";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { GraphCanvas } from "./GraphCanvas";
import { radiusForNode } from "./nodeRadius";

interface CanvasMock {
  globalAlpha: number;
  fillStyle: string;
  strokeStyle: string;
  font: string;
  clearRect: ReturnType<typeof vi.fn>;
  save: ReturnType<typeof vi.fn>;
  translate: ReturnType<typeof vi.fn>;
  scale: ReturnType<typeof vi.fn>;
  beginPath: ReturnType<typeof vi.fn>;
  moveTo: ReturnType<typeof vi.fn>;
  lineTo: ReturnType<typeof vi.fn>;
  stroke: ReturnType<typeof vi.fn>;
  arc: ReturnType<typeof vi.fn>;
  fill: ReturnType<typeof vi.fn>;
  restore: ReturnType<typeof vi.fn>;
  setTransform: ReturnType<typeof vi.fn>;
  measureText: ReturnType<typeof vi.fn>;
  fillText: ReturnType<typeof vi.fn>;
  rect: ReturnType<typeof vi.fn>;
}

function makeCanvasContext(): CanvasMock {
  return {
    globalAlpha: 1,
    fillStyle: "",
    strokeStyle: "",
    font: "",
    clearRect: vi.fn(),
    save: vi.fn(),
    translate: vi.fn(),
    scale: vi.fn(),
    beginPath: vi.fn(),
    moveTo: vi.fn(),
    lineTo: vi.fn(),
    stroke: vi.fn(),
    arc: vi.fn(),
    fill: vi.fn(),
    restore: vi.fn(),
    setTransform: vi.fn(),
    measureText: vi.fn(() => ({ width: 40 })),
    fillText: vi.fn(),
    rect: vi.fn(),
  };
}

const graph = {
  center_id: "center",
  nodes: [
    { note_id: "center", file_kind: "note", title: "Center", center: true },
    { note_id: "neighbor", file_kind: "note", title: "Neighbor" },
  ],
  edges: [{ source_id: "center", target_id: "neighbor" }],
};

const longTitleGraph = {
  center_id: "center",
  nodes: [
    {
      note_id: "center",
      file_kind: "note",
      title: "A title that is deliberately much longer than twenty-four characters",
      center: true,
    },
  ],
  edges: [],
};

let context: CanvasMock;
const fillAlphas: number[] = [];
const fillStyles: string[] = [];
let themeChange: (() => void) | undefined;

beforeAll(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  context = makeCanvasContext();
  context.fill.mockImplementation(function (this: CanvasMock) {
    fillAlphas.push(this.globalAlpha);
    fillStyles.push(this.fillStyle);
  });
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(
    context as unknown as CanvasRenderingContext2D,
  );
});

afterAll(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("GraphCanvas node painting", () => {
  it("paints node interiors opaquely so edges do not show through", async () => {
    fillAlphas.length = 0;
    render(<GraphCanvas graph={graph} onSelect={vi.fn()} resetToken={0} decorative />);

    await waitFor(() => expect(fillAlphas.length).toBeGreaterThanOrEqual(2));

    // Decorative mode omits labels, so every fill is a node interior. The last draw pass is the
    // settled graph, and both nodes must cover the edge beneath them completely.
    expect(fillAlphas.slice(-2)).toEqual([1, 1]);
  });

  it("redraws with the current CSS colors when the system theme changes", async () => {
    document.documentElement.style.setProperty("--line-node", "#old");
    const media = {
      addEventListener: vi.fn((_type: string, listener: () => void) => {
        themeChange = listener;
      }),
      removeEventListener: vi.fn(),
    };
    vi.stubGlobal("matchMedia", vi.fn(() => media));

    render(<GraphCanvas graph={graph} onSelect={vi.fn()} resetToken={0} decorative />);
    await waitFor(() => expect(context.clearRect).toHaveBeenCalled());
    const drawsBeforeThemeChange = context.clearRect.mock.calls.length;

    document.documentElement.style.setProperty("--line-node", "#new");
    themeChange?.();

    await waitFor(() => expect(context.clearRect.mock.calls.length).toBeGreaterThan(drawsBeforeThemeChange));
    expect(context.strokeStyle).toBe("#new");

    document.documentElement.style.removeProperty("--line-node");
    vi.unstubAllGlobals();
  });

  it("shows the full title for the hovered node and measures that title for its backdrop", async () => {
    vi.stubGlobal(
      "ResizeObserver",
      class {
        observe() {}
        disconnect() {}
      },
    );
    const { container } = render(
      <GraphCanvas graph={longTitleGraph} onSelect={vi.fn()} resetToken={0} focusNodeID="center" />,
    );
    const canvas = container.querySelector("canvas")!;
    context.measureText.mockClear();

    fireEvent.pointerMove(canvas, { clientX: 0, clientY: 0 });

    await waitFor(() => {
      expect(context.measureText).toHaveBeenCalledWith(longTitleGraph.nodes[0].title);
    });
  });

  it("uses a fractional score for painting, label offset and picking", async () => {
    const node = { note_id: "fractional", file_kind: "note", title: "Fractional", size: 2, area_score: 1.8 };
    const radius = radiusForNode(node, "");
    const onHover = vi.fn();
    context.arc.mockClear();
    context.fillText.mockClear();
    const { container } = render(
      <GraphCanvas
        graph={{ center_id: "", nodes: [node], edges: [] }}
        onSelect={vi.fn()}
        onHover={onHover}
        resetToken={0}
        focusNodeID={node.note_id}
      />,
    );
    const canvas = container.querySelector("canvas")!;
    // The mock viewport is 1x1; focus has a 0.42 scale, but dots and picking use CSS pixels.
    await waitFor(() => expect(context.arc).toHaveBeenCalled());
    expect(context.arc.mock.calls.at(-1)![2]).toBeCloseTo(radius / 0.42);
    fireEvent.pointerMove(canvas, { clientX: 0.5 + radius + 4, clientY: 0.5 });
    expect(onHover).toHaveBeenLastCalledWith(node.note_id, expect.any(Object));
    expect(context.fillText.mock.calls.at(-1)![1]).toBeCloseTo(0.5 + radius + 7);
    fireEvent.pointerMove(canvas, { clientX: 0.5 + radius + 6, clientY: 0.5 });
    expect(onHover).toHaveBeenLastCalledWith(null, expect.any(Object));
  });

  // Labels are rasterized under a devicePixelRatio-only transform at a fixed CSS-pixel font, never
  // through the zoom CTM with an inversely-scaled font — the zoom path hands the rasterizer a
  // fractional scale (or a font smaller than the pixels it lands on, zoomed in), which reads as rough
  // text. The backing store is already ratio-sized; this pins the draw pass to match it.
  it("draws labels at a fixed CSS-pixel font under the devicePixelRatio-only transform", async () => {
    Object.defineProperty(window, "devicePixelRatio", { value: 2, configurable: true });
    context.setTransform.mockClear();
    context.fillText.mockClear();

    render(<GraphCanvas graph={graph} onSelect={vi.fn()} resetToken={0} focusNodeID="center" />);
    await waitFor(() => expect(context.fillText).toHaveBeenCalled());

    // The label pass drops the zoom transform for the pure ratio scale (device px = css px × ratio).
    expect(context.setTransform).toHaveBeenCalledWith(2, 0, 0, 2, 0, 0);
    // The font is a fixed 13 CSS px, not floor(13·ratio / view.scale) in user space.
    expect(String(context.font)).toMatch(/^13px /);

    delete (window as { devicePixelRatio?: number }).devicePixelRatio;
  });

  it("omits note titles when title display is disabled", async () => {
    context.fillText.mockClear();

    render(
      <GraphCanvas
        graph={graph}
        onSelect={vi.fn()}
        resetToken={0}
        showTitles={false}
        focusNodeID="center"
      />,
    );
    await waitFor(() => expect(context.clearRect).toHaveBeenCalled());

    expect(context.fillText).not.toHaveBeenCalled();
  });

  // A frame frozen mid-hover has to answer both "what am I pointing at" and "where am I", so the
  // highlight is ink and the salient stays with the centre (design.md, Sidebar).
  it("highlights in ink and leaves the salient on the centre node", async () => {
    const root = document.documentElement.style;
    root.setProperty("--mark", "#mark");
    root.setProperty("--text", "#ink");

    const { container } = render(
      <GraphCanvas graph={graph} onSelect={vi.fn()} resetToken={0} focusNodeID="center" />,
    );
    const canvas = container.querySelector("canvas")!;
    fillStyles.length = 0;
    fireEvent.pointerMove(canvas, { clientX: 0, clientY: 0 });

    await waitFor(() => expect(fillStyles).toContain("#ink"));
    expect(fillStyles).toContain("#mark");

    root.removeProperty("--mark");
    root.removeProperty("--text");
  });
});


describe("GraphCanvas hover release", () => {
  it("releases hover on zoom and on graph drag without navigating", async () => {
    const onHover = vi.fn();
    const onSelect = vi.fn();
    const { container } = render(<GraphCanvas graph={{
      center_id: "center", nodes: [{ note_id: "center", title: "Center", file_kind: "note", center: true }], edges: [],
    }} onSelect={onSelect} onHover={onHover} resetToken={0} />);
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.releasePointerCapture = vi.fn();
    await waitFor(() => expect(canvas.style.visibility).not.toBe("hidden"));
    fireEvent.pointerMove(canvas, { clientX: 0, clientY: 0 });
    expect(onHover).toHaveBeenLastCalledWith("center", { x: 0, y: 0 });
    fireEvent.wheel(canvas, { clientX: 0, clientY: 0, deltaY: 100, ctrlKey: true });
    expect(onHover).toHaveBeenLastCalledWith(null, { x: 0, y: 0 });
    fireEvent.pointerMove(canvas, { clientX: 0, clientY: 0 });
    expect(onHover).toHaveBeenLastCalledWith("center", { x: 0, y: 0 });
    fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 0, clientY: 0 });
    expect(onHover).toHaveBeenLastCalledWith(null, { x: 0, y: 0 });
    fireEvent.pointerMove(canvas, { pointerId: 1, clientX: 80, clientY: 80 });
    fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 80, clientY: 80 });
    expect(onSelect).not.toHaveBeenCalled();
  });
});

describe("GraphCanvas link picking", () => {
  const edge = { ...graph.edges[0], source_lines: [4] };
  const midpoint = { pointerId: 1, button: 0, clientX: 400, clientY: 300 };

  function mountEdge(props = {}) {
    vi.stubGlobal("ResizeObserver", class {
      constructor(private notify: (entries: unknown[]) => void) {}
      observe() { this.notify([{ contentRect: { width: 800, height: 600 } }]); }
      disconnect() {}
    });
    const onSelect = vi.fn();
    const onEdge = vi.fn();
    const { container } = render(
      <GraphCanvas graph={{ ...graph, edges: [edge] }} resetToken={0} onSelect={onSelect} onEdge={onEdge} {...props} />,
    );
    const canvas = container.querySelector("canvas")!;
    canvas.setPointerCapture = vi.fn();
    canvas.releasePointerCapture = vi.fn();
    return { canvas, onSelect, onEdge };
  }

  it("picks a line at a constant screen distance after zooming and gives the endpoint to the node", () => {
    const { canvas, onSelect, onEdge } = mountEdge();
    fireEvent.wheel(canvas, { ...midpoint, ctrlKey: true, deltaY: -650 });
    fireEvent.pointerMove(canvas, { ...midpoint, clientY: 305 });
    expect(canvas.style.cursor).toBe("pointer");
    fireEvent.pointerMove(canvas, { ...midpoint, clientY: 307 });
    expect(canvas.style.cursor).toBe("");
    fireEvent.pointerDown(canvas, midpoint);
    fireEvent.pointerUp(canvas, midpoint);
    // Opening on pointerup would let the tap's trailing click hit the new dialog.
    expect(onEdge).not.toHaveBeenCalled();
    fireEvent.click(canvas, midpoint);
    expect(onEdge).toHaveBeenCalledWith(edge);
    expect(onSelect).not.toHaveBeenCalled();
    const [x, y] = context.moveTo.mock.calls.at(-1)!;
    const [tx, ty] = context.translate.mock.calls.at(-1)!;
    const [scale] = context.scale.mock.calls.at(-1)!;
    const node = { ...midpoint, clientX: tx + scale * x, clientY: ty + scale * y };
    fireEvent.pointerDown(canvas, node);
    fireEvent.pointerUp(canvas, node);
    fireEvent.click(canvas, node);
    expect(onSelect).toHaveBeenCalledWith("center", expect.any(Object));
    expect(onEdge).toHaveBeenCalledOnce();
  });

  it("does not follow a line on pan, cancellation, pinch or secondary click", () => {
    const { canvas, onEdge } = mountEdge();
    const start = { ...midpoint, button: 2 };
    fireEvent.pointerDown(canvas, start);
    fireEvent.pointerUp(canvas, start);
    fireEvent.click(canvas, start);
    fireEvent.pointerDown(canvas, midpoint);
    fireEvent.pointerCancel(canvas, midpoint);
    fireEvent.pointerUp(canvas, midpoint);
    fireEvent.click(canvas, midpoint);
    const second = { ...midpoint, pointerId: 2, clientX: 440 };
    fireEvent.pointerDown(canvas, midpoint);
    fireEvent.pointerDown(canvas, second);
    fireEvent.pointerUp(canvas, second);
    fireEvent.pointerUp(canvas, midpoint);
    fireEvent.click(canvas, midpoint);
    const end = { ...midpoint, clientY: 350 };
    fireEvent.pointerDown(canvas, midpoint);
    fireEvent.pointerMove(canvas, end);
    fireEvent.pointerUp(canvas, end);
    fireEvent.click(canvas, end);
    expect(onEdge).not.toHaveBeenCalled();
    fireEvent.pointerDown(canvas, end);
    fireEvent.pointerUp(canvas, end);
    fireEvent.click(canvas, end);
    expect(onEdge).toHaveBeenCalledWith(edge);
  });

  it.each([{ decorative: true }, { graph }])("leaves decorative and unlocated lines inert", (props) => {
    const { canvas, onEdge } = mountEdge(props);
    fireEvent.pointerMove(canvas, midpoint);
    expect(canvas.style.cursor).toBe("");
    fireEvent.pointerDown(canvas, midpoint);
    fireEvent.pointerUp(canvas, midpoint);
    fireEvent.click(canvas, midpoint);
    expect(onEdge).not.toHaveBeenCalled();
  });
});

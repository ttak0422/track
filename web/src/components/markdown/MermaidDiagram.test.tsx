import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { computeCollapsedFit, computeFit, DiagramFrame } from "./DiagramFrame";
import { isDarkColor, markWash, mermaidConfig } from "./diagramTheme";
import { MermaidDiagram } from "./MermaidDiagram";

// jsdom does not implement pointer capture; drag relies on it, so stub it to a no-op.
beforeAll(() => {
  Element.prototype.setPointerCapture = () => {};
  Element.prototype.releasePointerCapture = () => {};
});

afterEach(() => {
  window.localStorage.clear();
});

vi.mock("mermaid", () => ({
  default: {
    initialize: vi.fn(),
    registerIconPacks: vi.fn(),
    render: vi.fn(async () => ({ svg: "<svg><text>Diagram</text></svg>" })),
  },
}));

// These tests exercise the retained Mermaid fallback and shared frame, not the default engine.
vi.mock("./PeleDiagram", () => ({
  peleFallbackReason: () => "Fallback renderer regression coverage.",
  PeleDiagram: vi.fn(),
}));

describe("Mermaid fallback", () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  it("renders generated SVG", async () => {
    const { container } = render(<MermaidDiagram text={"graph TD\nA-->B"} />);
    expect(screen.getByText("Rendering diagram...")).toBeInTheDocument();
    await waitFor(() => expect(container.querySelector("svg")).toBeInTheDocument());
    expect(screen.getByRole("img", { name: "Mermaid diagram" })).toBeInTheDocument();
  });

  it("shows architecture parse errors with the original source", async () => {
    const { default: mermaid } = await import("mermaid");
    vi.mocked(mermaid.render).mockRejectedValueOnce(new Error("Unknown service: missing"));
    const source = "architecture-beta\napi:R --> L:missing";
    const { container } = render(<MermaidDiagram text={source} />);
    expect(await screen.findByText("Mermaid render failed: Unknown service: missing")).toBeInTheDocument();
    expect(container.querySelector("code")).toHaveTextContent("architecture-beta");
    expect(container.querySelector("code")).toHaveTextContent("api:R --> L:missing");
    expect(screen.queryByRole("img", { name: "Mermaid diagram" })).not.toBeInTheDocument();
  });

  it("pans on drag and returns to origin on reset", async () => {
    const { container } = render(<MermaidDiagram text={"graph TD\nA-->B"} />);
    await waitFor(() => expect(container.querySelector("svg")).toBeInTheDocument());
    const viewport = container.querySelector(".mermaid-viewport") as HTMLElement;
    const pan = screen.getByRole("img", { name: "Mermaid diagram" });

    fireEvent.pointerDown(viewport, { pointerId: 1, clientX: 0, clientY: 0 });
    fireEvent.pointerMove(viewport, { pointerId: 1, clientX: 40, clientY: 25 });
    expect(pan.style.transform).toBe("translate(40px, 25px) scale(1)");

    fireEvent.click(screen.getByRole("button", { name: "Reset diagram view" }));
    expect(pan.style.transform).toBe("translate(0px, 0px) scale(1)");
  });

  it("zooms only on Shift/ctrl wheel; a plain wheel keeps scrolling the page", async () => {
    const { container } = render(<MermaidDiagram text={"graph TD\nA-->B"} />);
    await waitFor(() => expect(container.querySelector("svg")).toBeInTheDocument());
    const viewport = container.querySelector(".mermaid-viewport") as HTMLElement;
    const pan = screen.getByRole("img", { name: "Mermaid diagram" });
    const scaleOf = () => Number(pan.style.transform.match(/scale\(([^)]+)\)/)?.[1]);

    fireEvent.wheel(viewport, { deltaY: -240 });
    expect(scaleOf()).toBe(1);

    fireEvent.wheel(viewport, { deltaY: -240, shiftKey: true });
    expect(scaleOf()).toBeGreaterThan(1);
    const shifted = scaleOf();

    // Shift+wheel arrives on the horizontal axis in some browsers; the delta still zooms.
    fireEvent.wheel(viewport, { deltaX: -240, deltaY: 0, shiftKey: true });
    expect(scaleOf()).toBeGreaterThan(shifted);
  });

  it("pins the SVG to its viewBox size so mermaid's width=100% cannot squish it", async () => {
    const { default: mermaid } = await import("mermaid");
    vi.mocked(mermaid.render).mockResolvedValueOnce({
      svg: '<svg viewBox="0 0 866 217" width="100%" style="max-width: 866px;"></svg>',
    } as Awaited<ReturnType<typeof mermaid.render>>);
    const { container } = render(<MermaidDiagram text={"graph LR\nA-->B"} />);
    // The diagram svg, not the controls' tabler glyphs (the fold chevron is also an svg).
    await waitFor(() => expect(container.querySelector(".mermaid-viewport svg")).toBeInTheDocument());
    const svg = container.querySelector(".mermaid-viewport svg") as SVGSVGElement;
    expect(svg.style.width).toBe("866px");
    expect(svg.style.height).toBe("217px");
    expect(svg.style.maxWidth).toBe("none");
  });

  it("copies the diagram source, not the rendered SVG", async () => {
    const writeText = vi.fn(async () => {});
    Object.assign(navigator, { clipboard: { writeText } });
    const source = "graph TD\nA-->B";
    const { container } = render(<MermaidDiagram text={source} />);
    await waitFor(() => expect(container.querySelector("svg")).toBeInTheDocument());

    fireEvent.click(screen.getByRole("button", { name: "Copy source" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(source));
    expect(await screen.findByRole("button", { name: "Copied" })).toBeInTheDocument();
  });

  it("zooms in and out with the control buttons", async () => {
    const { container } = render(<MermaidDiagram text={"graph TD\nA-->B"} />);
    await waitFor(() => expect(container.querySelector("svg")).toBeInTheDocument());
    const pan = screen.getByRole("img", { name: "Mermaid diagram" });
    const scaleOf = () => Number(pan.style.transform.match(/scale\(([^)]+)\)/)?.[1]);

    fireEvent.click(screen.getByRole("button", { name: "Zoom in" }));
    expect(scaleOf()).toBeCloseTo(1.3);

    fireEvent.click(screen.getByRole("button", { name: "Zoom out" }));
    expect(scaleOf()).toBeCloseTo(1);
  });

});

describe("DiagramFrame tall-diagram preview", () => {
  it("keeps text at the normal fit scale and reveals the rest through an explicit control", () => {
    const clientWidth = vi
      .spyOn(HTMLElement.prototype, "clientWidth", "get")
      .mockReturnValue(500);
    const offsetWidth = vi
      .spyOn(HTMLElement.prototype, "offsetWidth", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.classList.contains("mermaid-pan") ? 400 : 0;
      });
    const offsetHeight = vi
      .spyOn(HTMLElement.prototype, "offsetHeight", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.classList.contains("mermaid-pan") ? 2200 : 0;
      });

    const { container } = render(
      <DiagramFrame
        state={{ status: "ready", svg: '<svg viewBox="0 0 400 2200"></svg>' }}
        source="graph TD"
        sourceLang="mermaid"
        label="Tall diagram"
      />,
    );

    const viewport = container.querySelector(".mermaid-viewport") as HTMLElement;
    const pan = screen.getByRole("img", { name: "Tall diagram" });
    expect(viewport).not.toHaveAttribute("data-collapsed");
    expect(viewport.style.height).toBe("2200px");
    expect(pan.style.transform).toBe("translate(50px, 0px) scale(1)");
    expect(container.querySelector(".mermaid-continuation")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Open diagram in popup" })).toBeInTheDocument();

    const collapse = screen.getByRole("button", { name: "Collapse diagram" });
    fireEvent.click(collapse);

    expect(viewport).toHaveAttribute("data-collapsed");
    expect(viewport.style.height).toBe("320px");
    expect(screen.getByRole("button", { name: "Expand diagram" })).toHaveTextContent("Show full diagram");

    clientWidth.mockRestore();
    offsetWidth.mockRestore();
    offsetHeight.mockRestore();
  });

  it("remembers a manually collapsed diagram across remounts", () => {
    const clientWidth = vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(500);
    const offsetWidth = vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockImplementation(function (this: HTMLElement) {
      return this.classList.contains("mermaid-pan") ? 400 : 0;
    });
    const offsetHeight = vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockImplementation(function (this: HTMLElement) {
      return this.classList.contains("mermaid-pan") ? 2200 : 0;
    });
    const props = {
      state: { status: "ready" as const, svg: '<svg viewBox="0 0 400 2200"></svg>' },
      source: "graph TD\nA-->B",
      sourceLang: "mermaid",
      label: "Persistent diagram",
    };

    const first = render(<DiagramFrame {...props} />);
    fireEvent.click(screen.getByRole("button", { name: "Collapse diagram" }));
    first.unmount();
    render(<DiagramFrame {...props} />);

    expect(screen.getByRole("button", { name: "Expand diagram" })).toHaveTextContent("Show full diagram");
    expect(screen.getByRole("img", { name: "Persistent diagram" }).closest(".mermaid-viewport")).toHaveAttribute(
      "data-collapsed",
    );
    clientWidth.mockRestore();
    offsetWidth.mockRestore();
    offsetHeight.mockRestore();
  });
});

describe("DiagramFrame wide-diagram fitting and manual clipping", () => {
  // Mounts a panW×panH diagram in a 500px viewport and returns the mounted handles plus the
  // layout-mock teardown.
  function setupWide(panW = 2000, panH = 300, popupW = 500) {
    const clientWidth = vi
      .spyOn(HTMLElement.prototype, "clientWidth", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.closest("dialog") ? popupW : 500;
      });
    const offsetWidth = vi
      .spyOn(HTMLElement.prototype, "offsetWidth", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.classList.contains("mermaid-pan") ? panW : 0;
      });
    const offsetHeight = vi
      .spyOn(HTMLElement.prototype, "offsetHeight", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.classList.contains("mermaid-pan") ? panH : 0;
      });
    const { container } = render(
      <DiagramFrame
        state={{ status: "ready", svg: `<svg viewBox="0 0 ${panW} ${panH}"></svg>` }}
        source="graph LR"
        sourceLang="mermaid"
        label="Wide diagram"
      />,
    );
    const viewport = container.querySelector(".mermaid-viewport") as HTMLElement;
    const fade = (side: "left" | "right") =>
      container.querySelector(`.mermaid-continuation-${side}`);
    const restore = () => {
      clientWidth.mockRestore();
      offsetWidth.mockRestore();
      offsetHeight.mockRestore();
    };
    return { container, viewport, fade, restore };
  }

  it("fits the complete width before the reader chooses to pan or zoom", () => {
    const { viewport, fade, restore } = setupWide();

    const pan = screen.getByRole("img", { name: "Wide diagram" });
    expect(viewport).not.toHaveAttribute("data-collapsed");
    expect(screen.queryByRole("button", { name: "Collapse diagram" })).not.toBeInTheDocument();
    expect(viewport.style.height).toBe("60px");
    expect(pan.style.transform).toBe("translate(50px, 0px) scale(0.2)");
    expect(fade("left")).not.toBeInTheDocument();
    expect(fade("right")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Open diagram in popup" })).toBeInTheDocument();

    // Panning to the diagram's far end drops the fade on the side that ran out.
    fireEvent.pointerDown(viewport, { pointerId: 1, clientX: 0, clientY: 0 });
    fireEvent.pointerMove(viewport, { pointerId: 1, clientX: -600, clientY: 0 });
    expect(fade("left")).toBeInTheDocument();
    expect(fade("right")).not.toBeInTheDocument();

    restore();
  });

  it("opens the full diagram in a popup", () => {
    const callbacks: ResizeObserverCallback[] = [];
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(callback: ResizeObserverCallback) {
          callbacks.push(callback);
        }
        observe() {}
        disconnect() {}
      },
    );
    const { container, restore } = setupWide(2000, 300, 2000);

    fireEvent.click(screen.getByRole("button", { name: "Open diagram in popup" }));
    act(() => callbacks.at(-1)?.([], {} as ResizeObserver));
    const dialog = container.querySelector("dialog.diagram-lightbox") as HTMLDialogElement;
    expect(dialog).toBeInTheDocument();
    expect(dialog.open).toBe(true);
    expect(dialog.querySelector("svg")).toBeInTheDocument();
    expect(dialog.querySelector(".diagram-lightbox-controls")).toBeInTheDocument();
    expect(dialog.querySelectorAll(".diagram-lightbox-controls .mermaid-control")).toHaveLength(4);
    expect(screen.queryByRole("button", { name: "Collapse diagram" })).not.toBeInTheDocument();

    const popupViewport = dialog.querySelector(".mermaid-viewport") as HTMLElement;
    const popupPan = dialog.querySelector(".mermaid-pan") as HTMLElement;
    expect(popupPan.style.transform).toBe("translate(200px, 0px) scale(0.8)");
    fireEvent.click(within(dialog).getByRole("button", { name: "Zoom in" }));
    expect(popupPan.style.transform).toBe("translate(260px, 0px) scale(1.04)");
    fireEvent.click(within(dialog).getByRole("button", { name: "Zoom out" }));
    expect(Number(popupPan.style.transform.match(/scale\(([^)]+)\)/)?.[1])).toBeCloseTo(0.8);
    fireEvent.click(within(dialog).getByRole("button", { name: "Reset diagram view" }));
    expect(Number(popupPan.style.transform.match(/scale\(([^)]+)\)/)?.[1])).toBeCloseTo(0.8);
    fireEvent.pointerDown(popupViewport, { pointerId: 2, clientX: 0, clientY: 0 });
    fireEvent.pointerMove(popupViewport, { pointerId: 2, clientX: -100, clientY: 0 });
    expect(popupPan.style.transform).toBe("translate(100px, 0px) scale(0.8)");
    expect(container.querySelector(".mermaid-viewport > .mermaid-pan")?.getAttribute("style")).toContain(
      "scale(0.2)",
    );

    fireEvent.click(screen.getByRole("button", { name: "Close diagram popup" }));
    expect(container.querySelector("dialog.diagram-lightbox")).not.toBeInTheDocument();
    restore();
    vi.unstubAllGlobals();
  });

  it("pans on a horizontal wheel while clipped; a vertical wheel keeps scrolling the page", () => {
    const { viewport, fade, restore } = setupWide();
    const pan = screen.getByRole("img", { name: "Wide diagram" });

    // Explicit zoom can still clip the diagram and enable horizontal trackpad panning.
    fireEvent.wheel(viewport, { deltaY: -Math.log(3.75) / 0.0015, ctrlKey: true, clientX: 250 });
    const position = () => Number(pan.style.transform.match(/translate\(([^p]+)px/)?.[1]);

    // fireEvent returns false when the handler consumed (preventDefaulted) the event.
    expect(fireEvent.wheel(viewport, { deltaX: 120, deltaY: 4 })).toBe(false);
    expect(position()).toBeCloseTo(-620);

    expect(fireEvent.wheel(viewport, { deltaY: 120 })).toBe(true);
    expect(position()).toBeCloseTo(-620);

    // The pan clamps to the diagram's far end, like a native scroller, and the fades follow.
    fireEvent.wheel(viewport, { deltaX: 5000 });
    expect(position()).toBeCloseTo(-1000);
    expect(fade("right")).not.toBeInTheDocument();
    expect(fade("left")).toBeInTheDocument();

    // ...and back to the diagram's near end; a tick at an end is left unconsumed, so an edge swipe
    // falls through to the browser instead of dying on a diagram that cannot move further.
    fireEvent.wheel(viewport, { deltaX: -5000 });
    expect(position()).toBeCloseTo(50); // the range still reaches the original fit position
    expect(fireEvent.wheel(viewport, { deltaX: -100 })).toBe(true);

    restore();
  });

  it("leaves a horizontal wheel alone when the diagram fits", () => {
    const { viewport, restore } = setupWide(400, 300);
    const pan = screen.getByRole("img", { name: "Wide diagram" });
    expect(pan.style.transform).toBe("translate(50px, 0px) scale(1)");

    expect(fireEvent.wheel(viewport, { deltaX: 120, deltaY: 4 })).toBe(true);
    expect(pan.style.transform).toBe("translate(50px, 0px) scale(1)");

    restore();
  });

  it("keeps the inert collapsed preview free of side fades until expanded", () => {
    const { viewport, fade, restore } = setupWide(2000, 4000);
    fireEvent.click(screen.getByRole("button", { name: "Collapse diagram" }));
    expect(viewport).toHaveAttribute("data-collapsed");
    expect(fade("right")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Expand diagram" }));
    expect(fade("right")).not.toBeInTheDocument();

    restore();
  });
});

describe("mermaidConfig dark mode", () => {
  it("classifies theme surfaces by luminance", () => {
    expect(isDarkColor("#141618")).toBe(true); // dark theme --bg
    expect(isDarkColor("#fbfaf8")).toBe(false); // light theme --bg
    // What getPropertyValue actually returns for a registered custom property (styles.css).
    expect(isDarkColor("rgb(20, 22, 24)")).toBe(true);
    expect(isDarkColor("rgb(251, 250, 248)")).toBe(false);
    expect(isDarkColor("not-a-color")).toBe(false); // unparseable: keep light derivations
  });

  it("passes darkMode and textColor to the base theme", () => {
    const variables = mermaidConfig().themeVariables as Record<string, unknown>;
    expect(variables.darkMode).toBe(false); // jsdom resolves no tokens: light fallbacks
    expect(variables.textColor).toBe("#1a1a18");
  });

  it("uses the active theme's borders and edges for architecture diagrams", () => {
    const style = document.documentElement.style;
    style.setProperty("--muted", "rgb(162, 162, 155)");
    style.setProperty("--line-node", "rgb(110, 116, 120)");
    try {
      const variables = mermaidConfig().themeVariables as Record<string, unknown>;
      expect(variables.archEdgeColor).toBe("rgb(162, 162, 155)");
      expect(variables.archEdgeArrowColor).toBe(variables.archEdgeColor);
      expect(variables.archGroupBorderColor).toBe("rgb(110, 116, 120)");
    } finally {
      style.removeProperty("--muted");
      style.removeProperty("--line-node");
    }
  });
});

describe("mermaidConfig active colors", () => {
  it("keeps active zones off the note's own surface", () => {
    const variables = mermaidConfig().themeVariables as Record<string, unknown>;
    // The base theme derives these from secondaryColor/primaryColor — pinned to --panel above — so
    // without the pins an activation bar or an active gantt task is painted in the note's own
    // colour and vanishes on the sheet (the regression this pins: the rendered activation bar's
    // computed fill was rgb(255,255,255) on a white note).
    expect(variables.activationBkgColor).not.toBe(variables.secondaryColor);
    expect(variables.activationBorderColor).not.toBe(variables.secondaryColor);
    expect(variables.activeTaskBkgColor).not.toBe(variables.primaryColor);
    expect(variables.activeTaskBorderColor).not.toBe(variables.primaryColor);
  });

  it("washes the salient for the fill and keeps the solid mark border", () => {
    const variables = mermaidConfig().themeVariables as Record<string, unknown>;
    // jsdom resolves no tokens, so the mark falls back to the light-theme value.
    expect(variables.activationBkgColor).toBe("rgba(193, 58, 30, 0.14)");
    expect(variables.activationBorderColor).toBe("#c13a1e");
    expect(variables.activeTaskBkgColor).toBe("rgba(193, 58, 30, 0.14)");
    expect(variables.activeTaskBorderColor).toBe("#c13a1e");
  });

  it("washes a registered-property rgb() value the same way it washes hex", () => {
    // getPropertyValue on a registered custom property hands back "rgb(r, g, b)" (styles.css);
    // the dark theme's mark is the value a dark note would wash with.
    expect(markWash("rgb(244, 120, 94)", 0.14)).toBe("rgba(244, 120, 94, 0.14)");
    expect(markWash("not-a-color", 0.14)).toBe("not-a-color"); // unparseable: keep the fallback
  });
});

describe("computeFit", () => {
  it("shrinks a slightly wide diagram to 80% width and centers it", () => {
    const { transform, height } = computeFit(500, 400, 500);
    expect(transform.scale).toBeCloseTo(0.8); // 500 * 0.8 / 500
    expect(transform.x).toBeCloseTo(50); // (500 - 500 * 0.8) / 2
    expect(height).toBeCloseTo(320); // 400 * 0.8
  });

  it("keeps a small diagram at the ideal scale instead of inflating it to fill the width", () => {
    const { transform } = computeFit(100, 60, 500);
    expect(transform.scale).toBe(1);
    expect(transform.x).toBeCloseTo(200); // (500 - 100 * 1) / 2
  });

  it("scales toward a larger article font, still capped by the viewport width", () => {
    const ideal = computeFit(100, 60, 500, 1.25);
    expect(ideal.transform.scale).toBeCloseTo(1.25);

    const capped = computeFit(400, 300, 500, 1.25);
    expect(capped.transform.scale).toBeCloseTo(1); // width cap binds before the ideal scale
  });

  it("fits even very wide diagrams below the old readability and zoom floors", () => {
    const { transform, height } = computeFit(8000, 300, 500);
    expect(transform.scale).toBeCloseTo(0.05);
    expect(transform.x).toBeCloseTo(50);
    expect(height).toBeCloseTo(15);
    expect(computeFit(8000, 300, 500, 1.25).transform.scale).toBeCloseTo(0.05);
  });

  it("prefers the frame center but keeps asymmetric overviews inside visible margins", () => {
    expect(computeFit(100, 60, 500, 1, 200).transform.x).toBeCloseTo(150);
    for (const center of [0, 200, 600]) {
      const { transform } = computeFit(2000, 300, 500, 1, center);
      expect(transform.x).toBeCloseTo(50);
      expect(transform.x + 2000 * transform.scale).toBeCloseTo(450);
    }
  });
});

describe("computeCollapsedFit", () => {
  it("keeps a tall diagram readable and clips only the viewport", () => {
    // 400x2200 at 500 wide fits at scale 1; the collapsed preview shows its first 320px.
    const { transform, height } = computeCollapsedFit(400, 2200, 500);
    expect(transform.scale).toBeCloseTo(1);
    expect(height).toBeCloseTo(320);
    expect(transform.x).toBeCloseTo(50);
  });

  it("never scales wider than the normal width fit", () => {
    // A short-and-wide diagram: the height cap is not the binding constraint.
    const collapsed = computeCollapsedFit(1000, 100, 500);
    expect(collapsed.transform.scale).toBeCloseTo(0.4); // same width fit as computeFit
    expect(collapsed.height).toBeCloseTo(40);
  });
});

import { useEffect, useState } from "react";
import { useThemeVersion } from "../../hooks/useThemeVersion";
import { useVisible } from "../../hooks/useVisible";
import { DiagramFrame, type DiagramState } from "./DiagramFrame";
import { isDarkColor } from "./diagramTheme";

interface D2DiagramProps {
  text: string;
}

// D2's stock theme ids: 0 is the neutral default, 200 is the dark default ("Dark Mauve"). A theme
// declared inside the diagram (vars.d2-config) still wins — compile merges it over these.
const lightThemeID = 0;
const darkThemeID = 200;

// Tighter than D2's 100px default, sized to sit inside a note like the other diagram engines.
const padPx = 16;

// The engine (compiler + renderer on WebAssembly) is a singleton: it costs ~11MB of lazily loaded
// code and spawns a worker, so every diagram and re-render shares one instance.
let enginePromise: Promise<InstanceType<typeof import("@d2lang/d2").D2>> | null = null;
function loadEngine() {
  enginePromise ??= import("@d2lang/d2").then(({ D2 }) => new D2());
  return enginePromise;
}

// Keep compile→render pairs together on the shared WASM runtime. D2.js 0.1.34 now has request IDs;
// serialization also avoids several expensive layouts competing when a note contains many blocks.
let workerQueue: Promise<void> = Promise.resolve();
function withD2Worker<T>(operation: () => Promise<T>): Promise<T> {
  const result = workerQueue.then(operation, operation);
  workerQueue = result.then(
    () => undefined,
    () => undefined,
  );
  return result;
}

// Salts D2's element ids so several diagrams on one page stay valid HTML (same job as Mermaid's
// renderSequence).
let renderSalt = 0;

// D2Diagram renders fenced ```d2 blocks with D2 compiled to WebAssembly (@d2lang/d2). It is
// wired exactly like Mermaid/Graphviz: the engine is imported lazily so a note without a d2 block
// never loads it, and a compile error falls back to the message plus the source. D2 themes its own
// SVG, so the render picks a light/dark theme id and re-renders when the app theme flips. Off-screen
// blocks wait for the viewport before touching the WASM engine (D2 0.9 includes TALA).
export function D2Diagram({ text }: D2DiagramProps) {
  const { ref, visible } = useVisible<HTMLDivElement>();
  const [state, setState] = useState<DiagramState>({ status: "loading" });
  const themeVersion = useThemeVersion();

  useEffect(() => {
    if (!visible) return;
    let cancelled = false;
    setState({ status: "loading" });

    async function renderDiagram() {
      try {
        const d2 = await loadEngine();
        const bg = getComputedStyle(document.documentElement).getPropertyValue("--bg").trim();
        const themeID = isDarkColor(bg) ? darkThemeID : lightThemeID;
        const svg = await withD2Worker(async () => {
          // The note's vars.d2-config may choose dagre, elk, or tala and override the default theme.
          const { diagram, renderOptions } = await d2.compile({
            fs: { index: text },
            options: { themeID, pad: padPx },
          });
          return d2.render(diagram, {
            ...renderOptions,
            noXMLTag: true,
            salt: String(++renderSalt),
          });
        });
        const { sanitizeD2Svg } = await import("./d2Svg");
        if (!cancelled) setState({ status: "ready", svg: sanitizeD2Svg(svg) });
      } catch (error) {
        if (!cancelled) setState({ status: "error", message: errorMessage(error) });
      }
    }

    void renderDiagram();
    return () => {
      cancelled = true;
    };
  }, [text, themeVersion, visible]);

  return (
    <DiagramFrame visibilityRef={ref} state={state} source={text} sourceLang="d2" label="D2 diagram" />
  );
}

function errorMessage(error: unknown): string {
  if (error instanceof Error && error.message.trim() !== "") {
    return `D2 render failed: ${error.message}`;
  }
  return "D2 render failed.";
}

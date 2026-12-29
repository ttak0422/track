import { type ReactNode, useEffect, useState } from "react";
import { useThemeVersion } from "../../hooks/useThemeVersion";
import { useVisible } from "../../hooks/useVisible";
import { DiagramFrame, type DiagramState } from "./DiagramFrame";
import { mermaidConfig } from "./diagramTheme";
import { registerMermaidIcons } from "./mermaidIcons";
import { PeleDiagram, peleFallbackReason } from "./PeleDiagram";

interface MermaidDiagramProps {
  text: string;
}

let renderSequence = 0;

// Keep Mermaid source/fence compatibility while using Pele for ordinary diagrams. Both engines
// stay lazy and wait for the viewport; Mermaid loads only for unsupported sources or Pele failures.
export function MermaidDiagram({ text }: MermaidDiagramProps) {
  // A source change starts a fresh attempt and discards failures/popups from the previous source.
  return <AutomaticDiagram key={text} text={text} />;
}

function AutomaticDiagram({ text }: MermaidDiagramProps) {
  const [failure, setFailure] = useState<string | null>(null);
  const reason = peleFallbackReason(text) ?? failure;
  return reason
    ? <MermaidRenderer text={text} toolbar={<p className="diagram-renderer-notice" role="status">Using Mermaid: {reason}</p>} />
    : <PeleDiagram text={text} onFailure={setFailure} />;
}

function MermaidRenderer({ text, toolbar }: MermaidDiagramProps & { toolbar: ReactNode }) {
  const { ref, visible } = useVisible<HTMLDivElement>();
  const [state, setState] = useState<DiagramState>({ status: "loading" });
  const themeVersion = useThemeVersion();

  useEffect(() => {
    if (!visible) return;
    let cancelled = false;
    const renderID = `track-mermaid-${++renderSequence}`;
    setState({ status: "loading" });

    async function renderDiagram() {
      try {
        const { default: mermaid } = await import("mermaid");
        registerMermaidIcons(mermaid);
        mermaid.initialize(mermaidConfig());
        const { svg } = await mermaid.render(renderID, text);
        if (!cancelled) setState({ status: "ready", svg });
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
    <DiagramFrame
      visibilityRef={ref}
      state={state}
      source={text}
      sourceLang="mermaid"
      label="Mermaid diagram"
      toolbar={toolbar}
    />
  );
}

function errorMessage(error: unknown): string {
  if (error instanceof Error && error.message.trim() !== "") {
    return `Mermaid render failed: ${error.message}`;
  }
  return "Mermaid render failed.";
}

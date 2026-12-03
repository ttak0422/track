import { render, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MarkdownView } from "../MarkdownView";

describe("Mermaid fallback error rendering", () => {
  it("reports an invalid fenced diagram inline without leaving Mermaid's error SVG in the page", async () => {
    const source = "flowchart TD\nA[日本語 (補足)] --> B";
    const { container } = render(<MarkdownView markdown={`\`\`\`mermaid\n${source}\n\`\`\``} />);

    await waitFor(() => {
      expect(container.querySelector(".mermaid-diagram-error > p:last-of-type")).toHaveTextContent(
        "Mermaid render failed: Parse error on line 2",
      );
    });
    expect(container.querySelector(".mermaid-diagram-error code")?.textContent).toBe(source);
    expect(document.body.querySelector("div[id^='dtrack-mermaid-']")).toBeNull();
    expect(document.body.querySelector("svg[id^='track-mermaid-']")).toBeNull();
  });
});

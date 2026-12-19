import { render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { NoteWindow } from "./NoteWindow";

const noteQuery = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));
vi.mock("../../queries", () => ({
  useNoteQuery: () => noteQuery(),
}));
// Only the loading/body switch is under test, so the window chrome and the Markdown renderer are stubs.
vi.mock("./FloatingWindow", () => ({
  FloatingWindow: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));
vi.mock("../MarkdownView", () => ({
  MarkdownView: ({
    markdown,
    title,
    showTitle,
    copyPath,
  }: {
    markdown: string;
    title?: string;
    showTitle?: boolean;
    copyPath?: string;
  }) => (
    <div
      data-testid="body"
      data-title={title}
      data-show-title={String(showTitle)}
      data-copy-path={copyPath}
    >
      {markdown}
    </div>
  ),
}));

const controls = {
  initialBounds: { left: 0, top: 0, width: 320, height: 240 },
  pinned: false,
  stackOrder: 0,
  onActivate: () => {},
  onClose: () => {},
  onPinToggle: () => {},
};

function noteLoaded(body: string) {
  return {
    data: { note: { title: "T", body, file_kind: "note", copy_path: "notes/t.md" } },
    isPending: false,
    isError: false,
  };
}

function show() {
  render(<NoteWindow noteID="1" {...controls} />);
}

describe("NoteWindow content switch", () => {
  it("holds the spinner while the note is loading", () => {
    noteQuery.mockReturnValue({ isPending: true });
    show();
    expect(screen.getByRole("status")).toBeTruthy();
    expect(screen.queryByTestId("body")).toBeNull();
  });

  it("shows the body directly from the exported note", () => {
    noteQuery.mockReturnValue(noteLoaded("# hi"));
    show();
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.getByTestId("body").textContent).toBe("# hi");
  });

  it("passes the note title and keeps the title row out of the popup body", () => {
    noteQuery.mockReturnValue(noteLoaded("# T"));
    show();
    expect(screen.getByTestId("body")).toHaveAttribute("data-title", "T");
    expect(screen.getByTestId("body")).toHaveAttribute("data-show-title", "false");
  });

  it("hands the body the note's source path, so a selection in the window offers its copy actions", () => {
    noteQuery.mockReturnValue(noteLoaded("# hi"));
    show();
    expect(screen.getByTestId("body")).toHaveAttribute("data-copy-path", "notes/t.md");
  });

  it("does not wait on an empty note, whose render never runs", () => {
    noteQuery.mockReturnValue(noteLoaded("   "));
    show();
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.getByTestId("body")).toBeTruthy();
  });

  it("shows a load error without exposing a previous note", () => {
    noteQuery.mockReturnValue(noteLoaded("first"));
    const view = render(<NoteWindow noteID="1" {...controls} />);
    noteQuery.mockReturnValue({ isError: true, error: new Error("Missing note") });
    view.rerender(<NoteWindow noteID="2" {...controls} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Missing note");
    expect(screen.queryByTestId("body")).toBeNull();
  });
});

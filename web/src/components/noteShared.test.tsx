import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  NoteAside,
  NoteFlagBadges,
  NoteProperties,
  NoteStamps,
  dayDateHover,
  mtimeHover,
  useScrollToHash,
} from "./noteShared";

const navigate = vi.hoisted(() => vi.fn());
const localGraph = vi.hoisted(() => vi.fn());
// A default empty agenda is set in beforeEach; tests for a journal's On-this-day list override it.
const agenda = vi.hoisted(() => vi.fn());
const locationHash = vi.hoisted(() => vi.fn(() => ""));

vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
  useRouterState: () => ({ hash: locationHash(), loadedAt: 1 }),
  Link: ({ children }: { children?: ReactNode }) => <a>{children}</a>,
}));

vi.mock("../queries", () => ({
  useAgendaQuery: (date: unknown, vault: unknown) => agenda(date, vault),
  useLocalGraphQuery: (noteID: unknown) => localGraph(noteID),
}));

vi.mock("./preview/WikiLink", () => ({ WikiLink: () => null }));

// Stub the canvas (a lazy, client-only component) so the test can observe resetToken and drive
// onSelect directly.
vi.mock("./GraphCanvasLazy", () => ({
  GraphCanvas: ({ onSelect, resetToken, showTitles }: { onSelect: (id: string) => void; resetToken: number; showTitles?: boolean }) => (
    <button
      type="button"
      data-reset={resetToken}
      data-show-titles={String(showTitles ?? true)}
      onClick={() => onSelect("2")}
    >
      select-2
    </button>
  ),
}));

const linkedGraph = {
  graph: {
    center_id: "1",
    nodes: [
      { note_id: "1", file_kind: "note", title: "Center", center: true },
      { note_id: "2", file_kind: "note", title: "Neighbor" },
    ],
    edges: [{ source_id: "1", target_id: "2" }],
  },
};

beforeEach(() => {
  // Every list test starts from an empty agenda and no graph; a test overrides either for its own
  // note.
  agenda.mockReturnValue({ isPending: false, data: { notes: [] } });
  localGraph.mockReset();
  localGraph.mockReturnValue({ data: undefined });
});

describe("NoteAside Contents outline", () => {
  it("lists the leading h1 and links each entry to its rendered heading id", () => {
    localGraph.mockReturnValue({ data: undefined });
    render(
      <NoteAside backlinks={[]} noteID="1" journalDate="" markdown={"# Title\n\n## Status"} />,
    );
    const contents = screen.getByRole("region", { name: "Contents" });
    const links = within(contents).getAllByRole("link");
    expect(links.map((l) => l.textContent)).toEqual(["Title", "Status"]);
    expect(links[0]).toHaveAttribute("href", "#h-title");
    expect(links[1]).toHaveAttribute("href", "#h-status");
  });

  it("omits the Contents section while a body has a single heading", () => {
    localGraph.mockReturnValue({ data: undefined });
    render(<NoteAside backlinks={[]} noteID="1" journalDate="" markdown={"# Only"} />);
    expect(screen.queryByRole("region", { name: "Contents" })).toBeNull();
  });

  it("tracks the article section while scrolling past an include and a short final section", () => {
    function layout(reader: HTMLDivElement | null) {
      if (!reader) return;
      Object.defineProperties(reader, { clientHeight: { value: 400 }, scrollHeight: { value: 1200 } });
      reader.getBoundingClientRect = () => new DOMRect(0, 60, 800, 400);
      for (const heading of reader.querySelectorAll<HTMLElement>("[data-top]")) {
        heading.getBoundingClientRect = () =>
          new DOMRect(0, 60 + Number(heading.dataset.top) - reader.scrollTop, 500, 30);
      }
    }

    const { container } = render(
      <div className="reader" ref={layout}>
        <div className="note-layout">
          <div className="note-main">
            <div className="markdown-view">
              <h2 id="h-first" data-top="150">First</h2>
              <div className="markdown-view">
                <h2 id="h-last" data-top="320">Last in an included note</h2>
              </div>
              <h2 id="h-middle" data-top="580">Middle</h2>
              <h2 id="h-last" data-top="1130">Last</h2>
            </div>
          </div>
          <NoteAside backlinks={[]} noteID="1" journalDate="" markdown={"## First\n## Middle\n## Last"} />
        </div>
      </div>,
    );
    const reader = container.querySelector<HTMLElement>(".reader")!;
    const contents = within(screen.getByRole("region", { name: "Contents" }));
    const current = () => contents.getByRole("link", { current: "location" });

    expect(current()).toHaveTextContent("First");
    fireEvent.scroll(reader, { target: { scrollTop: 320 } });
    expect(current()).toHaveTextContent("First");
    fireEvent.scroll(reader, { target: { scrollTop: 500 } });
    expect(current()).toHaveTextContent("Middle");
    // The last heading cannot reach the top of this viewport before the end of the article.
    fireEvent.scroll(reader, { target: { scrollTop: 800 } });
    expect(current()).toHaveTextContent("Last");
    fireEvent.scroll(reader, { target: { scrollTop: 0 } });
    expect(current()).toHaveTextContent("First");
  });

  it("indents each heading level, measured from the outline's own top level", () => {
    localGraph.mockReturnValue({ data: undefined });
    // No h1: the leading "##" is this outline's top level, so it sits flush and "###" is one step in.
    render(
      <NoteAside backlinks={[]} noteID="1" journalDate="" markdown={"## Status\n### Detail"} />,
    );
    const links = within(screen.getByRole("region", { name: "Contents" })).getAllByRole("link");
    expect(links[0].style.getPropertyValue("--depth")).toBe("0");
    expect(links[1].style.getPropertyValue("--depth")).toBe("1");
  });
});

describe("useScrollToHash", () => {
  function HashTarget({ ready }: { ready: boolean }) {
    useScrollToHash(ready);
    return null;
  }

  it("waits for the main article and ignores matching lines in previews and includes", () => {
    locationHash.mockReturnValue("L4");
    const page = (ready: boolean) => (
      <div className="reader">
        <div className="markdown-view"><p data-copy-line-start="4" data-copy-line-end="4">Preview</p></div>
        <div className="note-main">
          <div className="note-surface">
            <div className="markdown-view">
              {ready && <p data-copy-line-start="3" data-copy-line-end="5">Main</p>}
              <div className="markdown-view"><p data-copy-line-start="4" data-copy-line-end="4">Include</p></div>
            </div>
          </div>
        </div>
        <HashTarget ready={ready} />
      </div>
    );
    const { container, rerender } = render(page(false));
    try {
      const reader = container.querySelector<HTMLElement>(".reader")!;
      reader.scrollTop = 200;
      expect(container.querySelector(".block-target")).toBeNull();
      rerender(page(true));
      expect(container.querySelector(".block-target")).toHaveTextContent("Main");
      locationHash.mockReturnValue("L900");
      rerender(page(true));
      expect(container.querySelector(".block-target")).toBeNull();
      expect(reader.scrollTop).toBe(0);
    } finally {
      locationHash.mockReturnValue("");
    }
  });

  it.each([
    { hash: "#test", id: "h-test", element: "h2", block: "start" },
    { hash: "#h-test", id: "h-test", element: "h2", block: "start" },
    { hash: "#block-para", id: "block-para", element: "p", block: "center" },
  ])("scrolls $hash to the $block of the reader", async ({ hash, id, element, block }) => {
    locationHash.mockReturnValue(hash);
    const target = document.createElement(element);
    target.id = id;
    target.scrollIntoView = vi.fn();
    document.body.appendChild(target);

    try {
      render(<HashTarget ready />);
      await waitFor(() => expect(target.scrollIntoView).toHaveBeenCalledWith({ block }));
      expect(target).toHaveClass("block-target");
    } finally {
      target.remove();
      locationHash.mockReturnValue("");
    }
  });
});

describe("NoteAside graph section", () => {
  // A note from a named vault carries it in its qualified id; the local graph must be asked for in
  // that vault (the api layer turns the qualified id back into ?vault=), not the launch vault.
  it("asks for the local graph in the note's own vault", () => {
    render(<NoteAside backlinks={[]} noteID="work~1" journalDate="" />);
    expect(localGraph).toHaveBeenCalledWith("work~1");
  });

  it("reads the on-this-day agenda from the note's own vault", () => {
    agenda.mockReturnValue({ isPending: false, data: { notes: [] } });
    render(<NoteAside backlinks={[]} noteID="work~20260712" journalDate="2026-07-12" />);
    expect(agenda).toHaveBeenCalledWith("2026-07-12", "work");
  });

  it("shows the always-on local graph, resets its view, and navigates on node select", () => {
    localGraph.mockReturnValue({ data: linkedGraph });
    render(<NoteAside backlinks={[]} noteID="1" journalDate="" />);

    // Labelled like the lists above it, so the aside reads as one stack of sections.
    const region = screen.getByRole("region", { name: "Graph" });
    const heading = within(region).getByRole("heading", { name: "Graph" });
    expect(heading.parentElement).toHaveClass("aside-graph-heading");

    const canvas = screen.getByText("select-2");
    expect(canvas.getAttribute("data-reset")).toBe("0");
    fireEvent.click(screen.getByRole("button", { name: "Reset graph view" }));
    expect(canvas.getAttribute("data-reset")).toBe("1");

    fireEvent.click(canvas);
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "2" } });
  });

  it("uses equally sized vector icons for the graph controls", () => {
    localGraph.mockReturnValue({ data: linkedGraph });
    render(<NoteAside backlinks={[]} noteID="1" journalDate="" />);

    const region = screen.getByRole("region", { name: "Graph" });
    const reset = within(region).getByRole("button", { name: "Reset graph view" });
    const enlarge = within(region).getByRole("button", { name: "Enlarge graph" });
    const resetIcon = reset.querySelector("svg");
    const enlargeIcon = enlarge.querySelector("svg");

    expect(resetIcon).not.toBeNull();
    expect(enlargeIcon).not.toBeNull();
    expect(resetIcon).toHaveAttribute("width", "15");
    expect(resetIcon).toHaveAttribute("height", "15");
    expect(enlargeIcon).toHaveAttribute("width", "15");
    expect(enlargeIcon).toHaveAttribute("height", "15");
  });

  it("opens the enlarged graph in a centered dialog and closes on backdrop click", () => {
    localGraph.mockReturnValue({ data: linkedGraph });
    const { container } = render(<NoteAside backlinks={[]} noteID="1" journalDate="" />);

    fireEvent.click(screen.getByRole("button", { name: "Enlarge graph" }));
    const dialog = container.querySelector("dialog.graph-lightbox");
    expect(dialog).not.toBeNull();
    // The lightbox carries its own canvas, independent of the aside's.
    expect(within(dialog! as HTMLElement).getByText("select-2")).toBeTruthy();

    // A backdrop click lands on the dialog element itself and closes (unmounts) the lightbox.
    fireEvent.click(dialog!);
    expect(container.querySelector("dialog.graph-lightbox")).toBeNull();
  });

  // The lightbox fills the window, so what is left to click past it is a few pixels of backdrop —
  // nothing a thumb can aim at, and there is no Esc key on a phone either.
  it("closes the enlarged graph from a button of its own", () => {
    localGraph.mockReturnValue({ data: linkedGraph });
    const { container } = render(<NoteAside backlinks={[]} noteID="1" journalDate="" />);

    fireEvent.click(screen.getByRole("button", { name: "Enlarge graph" }));
    const dialog = container.querySelector("dialog.graph-lightbox")!;
    fireEvent.click(within(dialog as HTMLElement).getByRole("button", { name: "Close enlarged graph" }));

    expect(container.querySelector("dialog.graph-lightbox")).toBeNull();
  });

  it("toggles note titles in the enlarged graph", () => {
    localGraph.mockReturnValue({ data: linkedGraph });
    const { container } = render(<NoteAside backlinks={[]} noteID="1" journalDate="" />);

    fireEvent.click(screen.getByRole("button", { name: "Enlarge graph" }));
    const dialog = container.querySelector("dialog.graph-lightbox")!;
    const canvas = within(dialog as HTMLElement).getByText("select-2");
    const toggle = within(dialog as HTMLElement).getByRole("button", { name: "Hide note titles" });

    expect(canvas).toHaveAttribute("data-show-titles", "true");
    fireEvent.click(toggle);
    expect(canvas).toHaveAttribute("data-show-titles", "false");
    expect(within(dialog as HTMLElement).getByRole("button", { name: "Show note titles" })).toBeInTheDocument();
  });

  it("navigates from a node selected in the enlarged graph and drops the dialog", () => {
    localGraph.mockReturnValue({ data: linkedGraph });
    const { container } = render(<NoteAside backlinks={[]} noteID="1" journalDate="" />);

    fireEvent.click(screen.getByRole("button", { name: "Enlarge graph" }));
    const dialog = container.querySelector("dialog.graph-lightbox")!;
    fireEvent.click(within(dialog as HTMLElement).getByText("select-2"));
    expect(navigate).toHaveBeenCalledWith({ to: "/notes/$noteId", params: { noteId: "2" } });
    expect(container.querySelector("dialog.graph-lightbox")).toBeNull();
  });

  it("omits the graph while it is loading or when the note links nowhere", () => {
    localGraph.mockReturnValue({
      data: {
        graph: {
          center_id: "1",
          nodes: [{ note_id: "1", file_kind: "note", title: "Center", center: true }],
          edges: [],
        },
      },
    });
    render(<NoteAside backlinks={[]} noteID="1" journalDate="" />);
    expect(screen.queryByRole("region", { name: "Graph" })).toBeNull();
  });
});

describe("NoteProperties dates", () => {
  const props = [{ key: "status", value: "draft", type: "string", line: 0 }];

  it("closes the strip with the created and updated rows", () => {
    // Built from a local date so the day the mtime formats to is the same in any timezone.
    const updated = new Date(2026, 5, 20, 12, 0, 0).getTime() / 1000;
    render(<NoteProperties props={props} created="2026-06-14" updated={updated} />);

    expect(screen.getAllByRole("term").map((dt) => dt.textContent)).toEqual([
      "status",
      "created",
      "updated",
    ]);
    // created shows verbatim; updated is the mtime at the same day precision.
    expect(screen.getByText("2026-06-14")).toBeTruthy();
    expect(screen.getByText("2026-06-20")).toBeTruthy();
  });

  it("omits a date row the note has no value for", () => {
    render(<NoteProperties props={props} created="2026-06-14" />);
    expect(screen.getAllByRole("term").map((dt) => dt.textContent)).toEqual(["status", "created"]);
  });

  // The common note has no properties of its own but does have a created date, so the strip has to
  // open for the dates alone — it is only empty when there is nothing at all to show.
  it("shows the dates on a note with no properties, and nothing at all without either", () => {
    const { unmount } = render(<NoteProperties props={[]} created="2026-06-14" />);
    expect(screen.getAllByRole("term").map((dt) => dt.textContent)).toEqual(["created"]);
    unmount();

    render(<NoteProperties props={[]} />);
    expect(screen.queryByRole("list")).toBeNull();
    expect(screen.queryAllByRole("term")).toEqual([]);
  });

  // created has only the day the sidecar stores (config date_format is day precision — no time
  // exists), so its hover is the full localized date; updated is the file mtime, precise to the
  // second, so its hover includes the local time.
  it("titles each date row with the finest truthful detail it has", () => {
    // Built from a local date so the day the mtime formats to is the same in any timezone.
    const updated = new Date(2026, 5, 20, 12, 0, 0).getTime() / 1000;
    const { container } = render(<NoteProperties props={props} created="2026-06-14" updated={updated} />);

    const rows = container.querySelectorAll<HTMLSpanElement>(".note-prop-date");
    expect(rows).toHaveLength(2);
    // The created row carries the full localized day (no invented time)…
    expect(rows[0].getAttribute("title")).toContain("2026");
    expect(rows[0].getAttribute("title")).not.toMatch(/:/);
    // …and the updated row carries the precise local time to the second.
    expect(rows[1].getAttribute("title")).toMatch(/12:00:00/);
  });
});

// The two hover-title helpers are pure so the exact wording is pinned here, locale and all.
describe("date hover titles", () => {
  it("localizes a day-precision created string into a full date", () => {
    expect(dayDateHover("2026-06-14", "en-US")).toBe("Sunday, June 14, 2026");
  });

  it("leaves a created string it cannot read as a day alone, rather than reformatting it wrongly", () => {
    // A vault configured with another date format (or a malformed sidecar) has no hover: the visible
    // string stays the only thing said about it.
    expect(dayDateHover("14/06/2026", "en-US")).toBeUndefined();
    expect(dayDateHover("", "en-US")).toBeUndefined();
  });

  it("rejects a day the calendar rolls over, so an impossible date is never shown as real", () => {
    expect(dayDateHover("2026-02-31", "en-US")).toBeUndefined();
  });

  it("shows the mtime at full local precision, seconds included", () => {
    const updated = new Date(2026, 5, 20, 12, 0, 0).getTime() / 1000;
    expect(mtimeHover(updated, "en-US")).toBe("Saturday, June 20, 2026 at 12:00:00 PM");
    // A different second is told apart, which a rounded-to-the-minute title could not do.
    const later = new Date(2026, 5, 20, 12, 0, 7).getTime() / 1000;
    expect(mtimeHover(later, "en-US")).toBe("Saturday, June 20, 2026 at 12:00:07 PM");
  });
});

describe("note flags", () => {
  it("separates both flags in repeating decorative masks with one accessible label", () => {
    const { container } = render(<NoteStamps flags={["DEPRECATED", "CONFIDENTIAL"]} />);

    const stamps = container.querySelectorAll(".stamp");
    expect(stamps).toHaveLength(2);
    expect(stamps[0]).toHaveClass("stamp-deprecated");
    expect(stamps[0]).toBeEmptyDOMElement();
    expect(stamps[1]).toHaveClass("stamp-confidential");
    expect(stamps[1]).toBeEmptyDOMElement();
    expect(screen.getByRole("img", { name: "Note flags: DEPRECATED, CONFIDENTIAL" })).toBeInTheDocument();
    const masks = [...stamps].map((stamp) => decodeURIComponent((stamp as HTMLElement).style.maskImage));
    expect(masks[0]).toContain("DEPRECATED");
    expect(masks[0]).toContain('y="165"');
    expect(masks[1]).toContain("CONFIDENTIAL");
    expect(masks[1]).toContain('y="315"');
    for (const mask of masks) {
      expect(mask).toContain('viewBox="0 0 720 480"');
      expect(mask).toContain('font-size="76"');
    }
  });

  it("stamps nothing when the note carries no flags", () => {
    const { container } = render(<NoteStamps flags={undefined} />);
    expect(container.querySelector(".note-stamps")).toBeNull();
  });

  it("replaces masks on flag changes and clears them when moving to an unflagged note", () => {
    const { container, rerender } = render(<NoteStamps flags={["DEPRECATED", "CONFIDENTIAL"]} />);
    rerender(<NoteStamps flags={["CONFIDENTIAL"]} />);
    expect(container.querySelectorAll(".stamp")).toHaveLength(1);
    expect(container.querySelector(".stamp-deprecated")).toBeNull();
    expect(screen.getByRole("img", { name: "Note flags: CONFIDENTIAL" })).toBeInTheDocument();
    expect(decodeURIComponent((container.querySelector(".stamp") as HTMLElement).style.maskImage)).toContain('y="240"');
    rerender(<NoteStamps flags={[]} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("badges a flagged note beside its title", () => {
    const { container } = render(<NoteFlagBadges flags={["CONFIDENTIAL", "DEPRECATED"]} />);

    const badges = container.querySelectorAll(".note-flag-badge");
    expect(badges).toHaveLength(2);
    expect(badges[0]).toHaveClass("note-flag-badge-confidential");
    expect(badges[0]).toHaveTextContent("CONFIDENTIAL");
    expect(badges[1]).toHaveClass("note-flag-badge-deprecated");
  });

  it("badges a flagged backlink in the aside list", () => {
    render(
      <NoteAside
        backlinks={[{ note_id: "2", file_kind: "note", title: "Flagged", flags: ["DEPRECATED"] }]}
        noteID="1"
        journalDate=""
      />,
    );

    const badge = screen.getByText("DEPRECATED");
    expect(badge).toHaveClass("note-flag-badge-deprecated");
  });

  it("badges a flagged note in the On-this-day list", () => {
    agenda.mockReturnValue({
      isPending: false,
      data: {
        notes: [{ note_id: "3", file_kind: "note", title: "That day", flags: ["CONFIDENTIAL"] }],
      },
    });
    render(<NoteAside backlinks={[]} noteID="1" journalDate="2026-07-12" />);

    expect(screen.getByText("That day")).toBeTruthy();
    expect(screen.getByText("CONFIDENTIAL")).toHaveClass("note-flag-badge-confidential");
  });
});

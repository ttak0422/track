import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FloatingProvider, useFloating } from "./floatingStore";
import { getPreviewStackOrder, previewCloseDelay } from "./stack";

const routerMock = vi.hoisted(() => ({ pathname: "/" }));

// The store reads the router location to drop unpinned windows on navigation.
vi.mock("@tanstack/react-router", () => ({
  useRouterState: () => routerMock.pathname,
}));

const bounds = { left: 0, top: 0, width: 300, height: 200 };

function wrapper({ children }: { children: ReactNode }) {
  return <FloatingProvider>{children}</FloatingProvider>;
}

describe("FloatingProvider", () => {
  beforeEach(() => {
    routerMock.pathname = "/";
  });

  it("opens, dedupes by content key, raises, and removes", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });

    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));
    expect(result.current.windows).toHaveLength(1);

    // Same note again: no new window, but it is raised to the front.
    const firstID = result.current.windows[0].id;
    const firstOrder = getPreviewStackOrder(firstID);
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));
    expect(result.current.windows).toHaveLength(1);
    expect(getPreviewStackOrder(firstID)).toBe(firstOrder);

    // A different note adds a second window.
    act(() => result.current.open({ kind: "note", noteID: "2" }, bounds, false));
    expect(result.current.windows).toHaveLength(2);
    const secondID = result.current.windows[1].id;
    act(() => result.current.bringToFront(result.current.windows[0].id));
    expect(getPreviewStackOrder(result.current.windows[0].id)).toBeGreaterThan(
      getPreviewStackOrder(result.current.windows[1].id),
    );

    act(() => result.current.remove(result.current.windows[0].id));
    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].content).toEqual({ kind: "note", noteID: "2" });
  });

  it("moves kept windows aside without capturing hover previews or letting hover restore them", () => {
    const { result, rerender } = renderHook(() => useFloating(), { wrapper });
    const note = { kind: "note", noteID: "1" } as const;
    const media = { kind: "media", src: "a.png", alt: "", noteKind: "note", vault: "" } as const;
    act(() => result.current.open(note, bounds, false, { pinned: true }));
    act(() => result.current.open(media, bounds, false));
    act(() => result.current.open({ kind: "note", noteID: "3" }, bounds, false, { transient: true }));
    act(() => result.current.moveAside());
    const parked = () => result.current.windows.filter((w) => w.parked).map((w) => w.content);
    expect(parked()).toEqual([note, media]);

    act(() => result.current.open(note, bounds, false, { transient: true }));
    expect(parked()).toEqual([note, media]);
    act(() => result.current.open(media, bounds, false));
    expect(parked()).toEqual([note]);
    expect(result.current.windows).toHaveLength(3);

    act(() => result.current.moveAside());
    routerMock.pathname = "/graph";
    rerender();
    expect(result.current.windows).toHaveLength(1);
    expect(parked()).toEqual([note]);
  });

  it("toggles pinned without closing the window", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));
    expect(result.current.windows[0].pinned).toBe(false);
    const id = result.current.windows[0].id;
    act(() => result.current.setPinned(id, true));
    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].pinned).toBe(true);
  });

  it("treats note and media as distinct content", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));
    act(() =>
      result.current.open({ kind: "media", src: "a.png", alt: "", noteKind: "note", vault: "" }, bounds, false),
    );
    expect(result.current.windows).toHaveLength(2);
  });

  it("replaces a window's content in place, keeping its id and pinning it", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));
    const id = result.current.windows[0].id;
    const order = getPreviewStackOrder(id);

    act(() => result.current.replace(id, { kind: "note", noteID: "2" }, { pinned: true }));

    // The same window keeps its slot and stack order; only the content and keeper flags changed.
    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].id).toBe(id);
    expect(result.current.windows[0].content).toEqual({ kind: "note", noteID: "2" });
    expect(result.current.windows[0].pinned).toBe(true);
    expect(result.current.windows[0].transient).toBe(false);
    expect(getPreviewStackOrder(id)).toBe(order);
  });

  it("keeps the window's bounds and settles it when swapping a transient window", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    const anchor = { linkLeft: 1, linkRight: 2, linkTop: 3, linkBottom: 4 };
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false, { transient: true, anchor }));
    const id = result.current.windows[0].id;

    act(() => result.current.replace(id, { kind: "note", noteID: "3" }));

    expect(result.current.windows[0].initialBounds).toEqual(bounds);
    // The swap is a kept gesture, not the pointer's: the window no longer follows its opener.
    expect(result.current.windows[0].transient).toBe(false);
    expect(result.current.windows[0].anchor).toBeUndefined();
  });

  it("raises the existing window for the new content instead of duplicating it", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));
    act(() => result.current.open({ kind: "note", noteID: "2" }, bounds, false));
    const firstID = result.current.windows[0].id;
    const secondID = result.current.windows[1].id;

    // Swapping the first window to the note the second already shows drops the first and raises the second.
    act(() => result.current.replace(firstID, { kind: "note", noteID: "2" }, { pinned: true }));

    // One window for the note, never two: the surviving window is the existing one, now pinned.
    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].id).toBe(secondID);
    expect(result.current.windows[0].content).toEqual({ kind: "note", noteID: "2" });
    expect(result.current.windows[0].pinned).toBe(true);
    expect(result.current.windows.some((w) => w.id === firstID)).toBe(false);
  });

  it("does nothing for an unknown window id", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));

    act(() => result.current.replace("no-such-window", { kind: "note", noteID: "9" }, { pinned: true }));

    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].content).toEqual({ kind: "note", noteID: "1" });
  });

  it("drops unpinned windows on route changes while keeping pinned windows", () => {
    const { result, rerender } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false));
    act(() => result.current.open({ kind: "note", noteID: "2" }, bounds, false, { pinned: true }));
    expect(result.current.windows).toHaveLength(2);

    routerMock.pathname = "/graph";
    rerender();

    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].content).toEqual({ kind: "note", noteID: "2" });
    expect(result.current.windows[0].pinned).toBe(true);
  });
});

// A transient window is the one the pointer opened and the pointer can take away. Everything else
// about it — where it sits in the stack, whether it survives navigation — is the same as any other
// window in the layer, which is the point: there is one kind of window and one flat order.
describe("transient windows", () => {
  beforeEach(() => {
    routerMock.pathname = "/";
    vi.useFakeTimers();
  });
  afterEach(() => vi.useRealTimers());

  function openTransient(result: { current: ReturnType<typeof useFloating> }) {
    let id = "";
    act(() => {
      id = result.current.open({ kind: "note", noteID: "1" }, bounds, false, { transient: true });
    });
    return id;
  }

  it("closes after the grace period, and holds as long as the pointer keeps it", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    const id = openTransient(result);

    act(() => result.current.scheduleClose(id));
    act(() => vi.advanceTimersByTime(previewCloseDelay - 20));
    expect(result.current.windows).toHaveLength(1); // still inside the grace period

    act(() => result.current.hold(id));
    act(() => vi.advanceTimersByTime(previewCloseDelay + 50));
    expect(result.current.windows).toHaveLength(1); // held: the pointer came back

    act(() => result.current.scheduleClose(id));
    act(() => vi.advanceTimersByTime(previewCloseDelay + 10));
    expect(result.current.windows).toHaveLength(0);
  });

  it("settles on a drag, after which leaving no longer closes it", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    const id = openTransient(result);

    act(() => result.current.settle(id));
    act(() => result.current.scheduleClose(id));
    act(() => vi.advanceTimersByTime(previewCloseDelay + 50));

    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].transient).toBe(false);
  });

  it("settles when pinned, so the pointer cannot take away what was kept", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    const id = openTransient(result);

    act(() => result.current.setPinned(id, true));
    act(() => result.current.scheduleClose(id));
    act(() => vi.advanceTimersByTime(previewCloseDelay + 50));

    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].transient).toBe(false);
  });

  // Re-hovering re-places a window the pointer still owns, and leaves a settled one where the user
  // dragged it.
  it("re-anchors while transient and stays put once settled", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    const anchor = { linkLeft: 1, linkRight: 2, linkTop: 3, linkBottom: 4 };
    const moved = { linkLeft: 9, linkRight: 9, linkTop: 9, linkBottom: 9 };
    let id = "";
    act(() => {
      id = result.current.open({ kind: "note", noteID: "1" }, bounds, false, { transient: true, anchor });
    });

    act(() => {
      result.current.open({ kind: "note", noteID: "1" }, bounds, false, { transient: true, anchor: moved });
    });
    expect(result.current.windows[0].anchor).toEqual(moved);

    act(() => result.current.settle(id));
    act(() => {
      result.current.open({ kind: "note", noteID: "1" }, bounds, false, { transient: true, anchor });
    });
    expect(result.current.windows[0].anchor).toEqual(moved);
  });
});


describe("preview origin and deduplication", () => {
  beforeEach(() => { routerMock.pathname = "/graph"; vi.useFakeTimers(); });
  afterEach(() => vi.useRealTimers());

  it.each(["link", "kept", "pinned"])("graph hover preserves an existing %s window", (source) => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false,
      { transient: source === "link", pinned: source === "pinned" }));
    const id = result.current.windows[0].id;
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false,
      { transient: true, origin: "graph" }));
    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].origin).toBeUndefined();
    expect(result.current.windows[0].pinned).toBe(source === "pinned");
    expect(result.current.windows[0].transient).toBe(source === "link");
    act(() => result.current.settle(id));
    act(() => result.current.scheduleClose(id));
    act(() => vi.advanceTimersByTime(previewCloseDelay));
    expect(result.current.windows).toHaveLength(1);
  });

  it("a note link takes over a transient graph window and keeps normal drag behavior", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false,
      { transient: true, origin: "graph" }));
    const id = result.current.windows[0].id;
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false, { transient: true }));
    expect(result.current.windows).toHaveLength(1);
    expect(result.current.windows[0].origin).toBeUndefined();
    act(() => result.current.settle(id));
    act(() => result.current.scheduleClose(id));
    act(() => vi.advanceTimersByTime(previewCloseDelay));
    expect(result.current.windows).toHaveLength(1);
  });

  it("an explicit swap clears graph origin and keeps the replacement", () => {
    const { result } = renderHook(() => useFloating(), { wrapper });
    act(() => result.current.open({ kind: "note", noteID: "1" }, bounds, false,
      { transient: true, origin: "graph" }));
    const id = result.current.windows[0].id;
    act(() => result.current.replace(id, { kind: "note", noteID: "2" }, { pinned: true }));
    expect(result.current.windows[0].origin).toBeUndefined();
    act(() => result.current.setPinned(id, false));
    expect(result.current.windows[0].transient).toBe(false);
  });
});

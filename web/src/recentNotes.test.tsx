import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RecentNotesProvider, recentsForScope, useRecentNotes } from "./recentNotes";

function mountHistory() {
  return renderHook(useRecentNotes, { wrapper: RecentNotesProvider });
}

describe("recent notes", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    window.localStorage.clear();
  });

  it("restores previous visits and moves a reopened note to the front with its latest title", () => {
    const { result, unmount } = mountHistory();
    act(() => {
      result.current.remember("a", "Alpha");
      result.current.remember("b", "Beta");
    });
    unmount();
    const next = mountHistory().result;
    expect(next.current.recent.map(({ id }) => id)).toEqual(["b", "a"]);
    act(() => next.current.remember("a"));
    expect(next.current.recent[0].title).toBe("Alpha");
    act(() => next.current.remember("a", "Renamed"));
    expect(next.current.recent).toEqual([
      { id: "a", title: "Renamed" },
      { id: "b", title: "Beta" },
    ]);
    expect(JSON.parse(localStorage.getItem("track.recent")!)).toEqual(next.current.recent);
    expect(localStorage.getItem("track.tabs")).toBeNull();
  });

  it("records a cold visit and fills in its label when the note resolves", () => {
    const { result } = mountHistory();
    act(() => result.current.remember("a"));
    expect(result.current.recent).toEqual([{ id: "a", title: "" }]);
    act(() => result.current.remember("a", "Alpha"));
    expect(result.current.recent).toEqual([{ id: "a", title: "Alpha" }]);
  });

  it("leaves saved history intact if the initial read fails", () => {
    localStorage.setItem("track.recent", "saved");
    vi.spyOn(Storage.prototype, "getItem").mockImplementationOnce(() => { throw new Error("denied"); });
    const { result } = mountHistory();
    expect(result.current.recent).toEqual([]);
    expect(localStorage.getItem("track.recent")).toBe("saved");
  });

  it("keeps only the latest 100 notes", () => {
    const { result } = mountHistory();
    act(() => {
      for (let n = 0; n < 110; n++) result.current.remember(String(n));
    });
    expect(result.current.recent).toHaveLength(100);
    expect(result.current.recent[0].id).toBe("109");
    expect(result.current.recent[99].id).toBe("10");
  });

  it("discards unusable persisted entries and keeps working when storage is unavailable", () => {
    localStorage.setItem("track.recent", JSON.stringify([null, {}, { id: "a" }, { id: "b", title: {} }]));
    const { result } = mountHistory();
    expect(result.current.recent).toEqual([{ id: "a", title: "" }, { id: "b", title: "" }]);
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => { throw new Error("denied"); });
    act(() => {
      result.current.forgetMissing("a");
      result.current.remember("c", "Gamma");
    });
    expect(result.current.recent).toEqual([{ id: "c", title: "Gamma" }, { id: "b", title: "" }]);
  });
});

describe("recentsForScope", () => {
  const recent = [
    { id: "work~1", title: "Work one" },
    { id: "work~2", title: "Work two" },
    { id: "home~3", title: "Home three" },
    { id: "4", title: "Launch vault four" },
  ];

  it("keeps everything when no scope is set", () => {
    expect(recentsForScope(recent, "")).toEqual(recent);
  });

  it("keeps the scoped vault's notes plus un-attributed history", () => {
    expect(recentsForScope(recent, "work")).toEqual([
      { id: "work~1", title: "Work one" },
      { id: "work~2", title: "Work two" },
      { id: "4", title: "Launch vault four" },
    ]);
  });

  it("keeps the launch vault's notes when it is the selected scope", () => {
    expect(recentsForScope(recent, "home")).toEqual([
      { id: "home~3", title: "Home three" },
      { id: "4", title: "Launch vault four" },
    ]);
  });

  it("keeps only un-attributed history when the scope matches nothing", () => {
    expect(recentsForScope(recent, "elsewhere")).toEqual([{ id: "4", title: "Launch vault four" }]);
  });

  it("returns the empty list for empty history", () => {
    expect(recentsForScope([], "work")).toEqual([]);
  });
});

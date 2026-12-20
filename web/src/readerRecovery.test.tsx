import { QueryClient } from "@tanstack/react-query";
import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.resetModules();
  window.history.replaceState(null, "", "/");
  localStorage.clear();
  delete window.__trackStartPage;
  delete window.__trackData;
});

it.each(["/", "/guide/help/"])("recovers from a stale History link under %s", async (base) => {
  vi.stubEnv("BASE_URL", base);
  window.__trackStartPage = "home";
  window.__trackData = "current";
  vi.resetModules();
  const { AppTree, createAppRouter } = await import("./App");
  const { queryKeys, retryRead } = await import("./queries");
  const { setStalePageHandler } = await import("./runtime");
  const reload = vi.fn();
  setStalePageHandler(reload);
  const saved = JSON.stringify([{ id: "gone", title: "Retired note" }]);
  localStorage.setItem("track.recent", saved);
  localStorage.setItem("track.tabs", saved);
  const request = vi.fn(async (url: string) =>
    new Response(null, { status: url === base + "data/current/site.bin" ? 200 : 404 }));
  vi.stubGlobal("fetch", request);
  window.history.replaceState(null, "", base);
  const client = new QueryClient({ defaultOptions: { queries: { retry: retryRead, retryDelay: 0, staleTime: Infinity } } });
  client.setQueryData(queryKeys.site(), { root: "home", title: "Help" });
  client.setQueryData(queryKeys.note("home"), {
    note: { note_id: "home", title: "Home", body: "Welcome back", tags: [] }, backlinks: [],
  });
  client.setQueryData(queryKeys.localGraph("home"), { graph: { nodes: [], edges: [] } });
  const router = createAppRouter();
  await router.load();
  const mounted = render(<AppTree queryClient={client}><RouterProvider router={router} /></AppTree>);
  try {
    const rail = within(await screen.findByRole("navigation", { name: "Workspace views" }));
    fireEvent.click(rail.getByRole("button", { name: "Recently opened notes" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Retired note" }));
    const error = await screen.findByRole("alert");
    expect(error).toHaveTextContent("This note is no longer available.");
    expect(reload).not.toHaveBeenCalled();
    expect(request.mock.calls.filter(([url]) => url.endsWith("/note/gone.bin"))).toHaveLength(1);
    const home = within(error).getByRole("link", { name: "Return to the start page" });
    expect(home).toHaveAttribute("href", base);
    await waitFor(() => {
      const entries = JSON.parse(localStorage.getItem("track.recent")!);
      expect(entries.map((entry: { id: string }) => entry.id)).toEqual(["home"]);
    });
    expect(screen.queryByRole("list", { name: "Open notes" })).toBeNull();
    expect(localStorage.getItem("track.tabs")).toBe(saved);
    fireEvent.click(base === "/" ? rail.getByRole("link", { name: "Start page" }) : home);
    await waitFor(() => expect(mounted.container.querySelector(".note-preview")).toHaveTextContent("Welcome back"));
  } finally {
    mounted.unmount();
    router.history.destroy();
    client.clear();
  }
});

it("keeps the reader and History in sync with Back and Forward", async () => {
  window.__trackStartPage = "home";
  vi.resetModules();
  const { AppTree, createAppRouter } = await import("./App");
  const { queryKeys } = await import("./queries");
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } });
  client.setQueryData(queryKeys.site(), { root: "home", title: "Help" });
  for (const id of ["home", "graph"]) {
    client.setQueryData(queryKeys.note(id), {
      note: { note_id: id, title: id, body: "Reading " + id, tags: [] }, backlinks: [],
    });
    client.setQueryData(queryKeys.localGraph(id), { graph: { nodes: [], edges: [] } });
  }

  const history = createMemoryHistory({ initialEntries: ["/"] });
  const router = createAppRouter(history);
  await router.load();
  const mounted = render(<AppTree queryClient={client}><RouterProvider router={router} /></AppTree>);
  const expectNote = async (id: string, ordered: string[]) => {
    await waitFor(() => {
      expect(mounted.container.querySelector(".note-preview")).toHaveTextContent("Reading " + id);
      expect(screen.queryByRole("list", { name: "Open notes" })).toBeNull();
      const recent = JSON.parse(localStorage.getItem("track.recent")!);
      expect(recent.map((entry: { id: string }) => entry.id)).toEqual(ordered);
    });
  };
  try {
    await expectNote("home", ["home"]);
    const reader = mounted.container.querySelector<HTMLElement>(".reader")!;
    reader.scrollTop = 622;
    // A note slug can share the name of a view without colliding with that route.
    await act(() => router.navigate({ to: "/notes/$noteId", params: { noteId: "graph" } }));
    await expectNote("graph", ["graph", "home"]);
    expect(reader.scrollTop).toBe(0);
    act(() => history.back());
    await expectNote("home", ["home", "graph"]);
    act(() => history.forward());
    await expectNote("graph", ["graph", "home"]);
  } finally {
    mounted.unmount();
    history.destroy();
    client.clear();
  }
});

it("opens a body hit at its passage by mouse, keyboard, direct URL and Back", async () => {
  window.__trackStartPage = "home";
  vi.resetModules();
  const { AppTree, createAppRouter } = await import("./App");
  const { queryKeys } = await import("./queries");
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } });
  client.setQueryData(queryKeys.site(), { root: "home", title: "Help" });
  for (const id of ["home", "other"]) {
    client.setQueryData(queryKeys.localGraph(id), { graph: { nodes: [], edges: [] } });
  }
  client.setQueryData(queryKeys.note("home"), {
    note: { note_id: "home", title: "Home", body: "\n# Home\n\n- first\n- needle\n\n![[Another]]", tags: [],
      includes: [{ line: 6, caption: "Another", lines: ["one", "two", "three", "four", "five"] }] },
    backlinks: [],
  });
  client.setQueryData(queryKeys.note("other"), {
    note: { note_id: "other", title: "Other", body: "## Intro\n\nOther text\ncontinues\nneedle", tags: [] },
    backlinks: [],
  });
  client.setQueryData(queryKeys.search("needle", 100), {
    results: [
      { note_id: "home", title: "Home", match: "body", line: 5 },
      { note_id: "other", title: "Other", match: "body", line: 5 },
    ],
  });
  const history = createMemoryHistory({ initialEntries: ["/notes/home#L2"] });
  const router = createAppRouter(history);
  await router.load();
  const mounted = render(<AppTree queryClient={client}><RouterProvider router={router} /></AppTree>);
  const target = () => mounted.container.querySelector(".block-target");
  const search = async (mobile = false) => {
    const trigger = mobile ? screen.getByRole("button", { name: "Open note menu" }) : null;
    if (trigger) {
      fireEvent.pointerDown(trigger);
      fireEvent.pointerUp(trigger);
    }
    const controls = trigger?.parentElement ?? screen.getByRole("navigation", { name: "Workspace views" });
    fireEvent.click(within(controls).getByRole("button", { name: "Search notes" }));
    const panel = within(await screen.findByRole("dialog", { name: "Search notes" }));
    const field = panel.getByRole("searchbox");
    fireEvent.change(field, { target: { value: "needle" } });
    const other = await panel.findByRole("link", { name: "Other" });
    await waitFor(() => expect(field).toHaveAttribute("aria-activedescendant", "search-result-home"));
    return { field, other, home: panel.getByRole("link", { name: "Home" }) };
  };
  try {
    await waitFor(() => expect(target()).toHaveClass("note-title"));
    fireEvent.keyDown((await search()).field, { key: "Enter" });
    await waitFor(() => expect(history.location.href).toBe("/notes/home#L5"));
    await waitFor(() => expect(target()?.tagName).toBe("LI"));
    expect(target()).toHaveTextContent("needle");
    const { other } = await search();
    expect(other).toHaveAttribute("href", "/notes/other#L5");
    fireEvent.click(other);
    await waitFor(() => expect(target()).toHaveTextContent("Other text"));
    expect(target()?.tagName).toBe("P");
    act(() => history.back());
    await waitFor(() => expect(target()?.tagName).toBe("LI"));
    const scroll = vi.spyOn(target()!, "scrollIntoView");
    const { home } = await search(true);
    fireEvent.mouseDown(home);
    expect(home).toBeInTheDocument();
    fireEvent.click(home);
    await waitFor(() => expect(scroll).toHaveBeenCalledWith({ block: "center" }));
    act(() => history.back());
    await waitFor(() => expect(target()).toHaveClass("note-title"));
  } finally {
    mounted.unmount();
    history.destroy();
    client.clear();
  }
});

it("moves a preview aside only for a plain click on the note and restores it in place", async () => {
  window.__trackStartPage = "home";
  vi.resetModules();
  const { AppTree, createAppRouter } = await import("./App");
  const { queryKeys } = await import("./queries");
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } });
  client.setQueryData(queryKeys.site(), { root: "home", title: "Help" });
  const body = "Read this paragraph.\n\n[Reference](https://example.com/)\n\n![Bay map](assets/bay.png)";
  client.setQueryData(queryKeys.note("home"), {
    note: { note_id: "home", title: "Field notes", body, tags: [] }, backlinks: [],
  });
  client.setQueryData(queryKeys.localGraph("home"), { graph: { nodes: [], edges: [] } });
  const history = createMemoryHistory({ initialEntries: ["/"] });
  const router = createAppRouter(history);
  await router.load();
  const mounted = render(<AppTree queryClient={client}><RouterProvider router={router} /></AppTree>);
  const selection = window.getSelection()!;
  const copy = vi.spyOn(await import("./components/markdown/clipboard"), "copyText").mockResolvedValue(false);
  try {
    const note = within(await screen.findByRole("region", { name: "Rendered note" }));
    const paragraph = note.getByText("Read this paragraph.");
    fireEvent.click(note.getByRole("button", { name: "Preview" }));
    const preview = mounted.container.querySelector<HTMLElement>(".wiki-preview")!;
    const map = within(preview).getByRole("img", { name: "Bay map" });
    const expectOpen = () => {
      expect(map).toBeInTheDocument();
      expect(preview).not.toHaveAttribute("inert");
      expect(screen.queryByRole("button", { name: "Restore Bay map" })).toBeNull();
    };
    expectOpen();
    fireEvent.click(note.getByRole("button", { name: "Copy title" }));
    expect(copy).toHaveBeenCalledWith("Field notes");
    expectOpen();
    fireEvent.click(note.getByRole("link", { name: "Reference" }));
    expectOpen();
    fireEvent.click(note.getByRole("img", { name: "Bay map" }));
    expectOpen();
    fireEvent.click(paragraph, { ctrlKey: true });
    expectOpen();
    selection.selectAllChildren(paragraph);
    expect(selection.isCollapsed).toBe(false);
    fireEvent.click(paragraph);
    expectOpen();
    selection.removeAllRanges();

    fireEvent.click(paragraph);
    expect(preview).toHaveAttribute("inert");
    const restore = screen.getByRole("button", { name: "Restore Bay map" });
    expect(restore).toHaveClass("preview-restore");
    fireEvent.click(restore);
    expectOpen();
  } finally {
    copy.mockRestore();
    selection.removeAllRanges();
    mounted.unmount();
    history.destroy();
    client.clear();
  }
});

import { EditorView } from "@codemirror/view";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRootRoute, createRoute, createRouter, Link, Outlet, RouterProvider } from "@tanstack/react-router";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { APIError, getNote, saveNote } from "../api";
import { NoteControlsProvider, useNoteControls } from "../noteControls";
import { queryKeys } from "../queries";
import type { NoteResponse } from "../types";
import { StorageNotice } from "../storage";
import { NoteRailControls } from "./NoteRailControls";
import { NoteEditor } from "./NoteEditor";
import { TabsProvider, useTabs } from "./tabs/tabsStore";

function changeBody(node: HTMLElement, insert: string) {
  const view = EditorView.findFromDOM(node)!;
  act(() => view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert } }));
}

vi.mock("../api", async (original) => ({
  ...(await original<typeof import("../api")>()),
  getNote: vi.fn(),
  saveNote: vi.fn(),
  renderMarkdown: vi.fn(async (body: string) => ({ markdown: body })),
}));
vi.mock("./MarkdownView", () => ({ MarkdownView: ({ markdown }: { markdown: string }) => <div data-testid="preview">{markdown}</div> }));
vi.mock("./noteShared", () => ({
  journalDateFromNote: () => "", useScrollToHash: () => {},
  LoadingIndicator: ({ label }: { label: string }) => <p role="status">{label}</p>,
  NoteAside: () => null, NoteBreadcrumbs: () => null, NoteProperties: () => null, NoteStamps: () => null,
}));
vi.mock("./LineHint", () => ({ LineHint: () => null }));
vi.mock("../reading", () => ({ markSeen: () => {}, recordView: () => {}, VIEW_TICK_SEC: 1000 }));

function note(id = "a", body = `Saved ${id}`, etag = "original"): NoteResponse {
  return { note: { note_id: id, title: `Note ${id}`, body, etag, file_kind: "note", path: `${id}.md`, copy_path: `${id}.md` }, backlinks: [] };
}

const failure = () => new APIError(500, "SQL logic error: no such table: body_keywords (1)");

function Navigation() {
  const { activeID, close } = useTabs();
  const { setMode } = useNoteControls();
  return <nav>
    <button onClick={() => setMode("edit")}>Edit</button>
    <button onClick={() => { if (activeID) close(activeID); }}>Close active tab</button>
    <Link to="/notes/$noteId" params={{ noteId: "b" }}>Open B</Link>
  </nav>;
}

const disposals: (() => void)[] = [];
function mount({ path = "/notes/a", homeNote = false, storageReady = false }: { path?: string; homeNote?: boolean; storageReady?: boolean } = {}) {
  const root = createRootRoute({ component: () => <TabsProvider><NoteControlsProvider>{storageReady && <StorageNotice />}<NoteRailControls /><Navigation /><Outlet /></NoteControlsProvider></TabsProvider> });
  const home = createRoute({ getParentRoute: () => root, path: "/", component: () => homeNote ? <NoteEditor noteID="home" /> : <p>Home</p> });
  const empty = createRoute({ getParentRoute: () => root, path: "/empty", component: () => <p>Workspace</p> });
  const reader = createRoute({ getParentRoute: () => root, path: "/notes/$noteId", component: () => {
    const { noteId } = reader.useParams();
    return <NoteEditor noteID={noteId} />;
  } });
  const history = createMemoryHistory({ initialEntries: [path] });
  const router = createRouter({ routeTree: root.addChildren([home, empty, reader]), history, defaultPendingMinMs: 0 });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity }, mutations: { retry: false } } });
  if (storageReady) client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 1 });
  const view = render(<QueryClientProvider client={client}><RouterProvider router={router} /></QueryClientProvider>);
  disposals.push(() => { view.unmount(); history.destroy(); client.clear(); });
  return { client, router, history };
}

async function failRefresh(client: QueryClient) {
  vi.mocked(getNote).mockRejectedValue(failure());
  await act(async () => { await client.invalidateQueries({ queryKey: queryKeys.note("a") }); });
  expect(await screen.findByRole("alert")).toHaveTextContent("body_keywords");
}

beforeEach(() => {
  window.localStorage.clear();
  vi.mocked(getNote).mockReset().mockImplementation(async (id) => note(id));
  vi.mocked(saveNote).mockReset();
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  vi.spyOn(window, "confirm").mockReturnValue(true);
});
afterEach(() => {
  disposals.splice(0).forEach((dispose) => dispose());
  vi.restoreAllMocks();
});

describe("note load recovery", () => {
  it("retains a cached preview through failed retries, then refreshes without reloading", async () => {
    const { client } = mount();
    await screen.findByText("Saved a");
    const preview = screen.getByTestId("preview");
    await failRefresh(client);
    expect(screen.getByTestId("preview")).toBe(preview);
    expect(preview).toHaveTextContent("Saved a");
    expect(screen.getByRole("alert")).toHaveTextContent("last loaded version");
    expect(screen.queryByRole("button", { name: "Close tab" })).toBeNull();

    const beforeRetry = vi.mocked(getNote).mock.calls.length;
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(getNote).toHaveBeenCalledTimes(beforeRetry + 1));
    await waitFor(() => expect(screen.getByRole("button", { name: "Retry" })).toBeEnabled());
    expect(preview).toHaveTextContent("Saved a");

    let recover!: (value: NoteResponse) => void;
    vi.mocked(getNote).mockImplementation(() => new Promise((resolve) => { recover = resolve; }));
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("button", { name: "Retrying…" })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Retrying…" }));
    expect(getNote).toHaveBeenCalledTimes(beforeRetry + 2);
    await act(async () => recover(note("a", "Recovered a", "new")));
    await screen.findByText("Recovered a");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(window.__trackNativeEditorState?.()).toBe(false);
    expect(saveNote).not.toHaveBeenCalled();
  });

  it("keeps the draft and original ETag through refresh failure, recovery and a rejected save", async () => {
    const { client, router } = mount();
    await screen.findByText("Saved a");
    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    const editor = screen.getByRole("textbox", { name: "Note body" });
    changeBody(editor, "Unsaved draft");
    await failRefresh(client);
    expect(screen.getByRole("textbox", { name: "Note body" })).toBe(editor);
    expect(editor).toHaveTextContent("Unsaved draft");
    expect(window.__trackNativeEditorState?.()).toBe(true);

    vi.mocked(window.confirm).mockReturnValue(false);
    fireEvent.click(screen.getByRole("button", { name: "Close active tab" }));
    expect(router.state.location.pathname).toBe("/notes/a");
    expect(editor).toHaveTextContent("Unsaved draft");
    expect(JSON.parse(localStorage.getItem("track.tabs")!)).toEqual([expect.objectContaining({ id: "a" })]);

    vi.mocked(getNote).mockResolvedValue(note("a", "Changed on disk", "external"));
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await screen.findByText("This note changed on disk while you were editing.");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(editor).toHaveTextContent("Unsaved draft");
    expect(saveNote).not.toHaveBeenCalled();
    vi.mocked(saveNote).mockRejectedValue(new APIError(409, "Save conflict"));
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Save conflict");
    expect(saveNote).toHaveBeenCalledExactlyOnceWith("a", { body: "Unsaved draft", etag: "original" });
    expect(editor).toHaveTextContent("Unsaved draft");
    expect(screen.queryByText("Saved.")).toBeNull();
    expect(window.__trackNativeEditorState?.()).toBe(true);
  });

  it("allows an initial load to fail again and then recover with Retry", async () => {
    vi.mocked(getNote).mockRejectedValue(failure());
    mount();
    await screen.findByRole("alert");
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(getNote).toHaveBeenCalledTimes(2));
    await screen.findByRole("alert");
    vi.mocked(getNote).mockResolvedValue(note());
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await screen.findByText("Saved a");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("closes failed tabs to the actual neighbor, then home, without waiting for the server", async () => {
    localStorage.setItem("track.tabs", JSON.stringify([{ id: "a", title: "A" }, { id: "b", title: "B" }]));
    vi.mocked(getNote).mockRejectedValue(failure());
    const { router } = mount();
    fireEvent.click(await screen.findByRole("button", { name: "Close tab" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/notes/b"));
    fireEvent.click(await screen.findByRole("button", { name: "Close tab" }));
    await screen.findByText("Home");
    expect(router.state.location.pathname).toBe("/");
    expect(JSON.parse(localStorage.getItem("track.tabs")!)).toEqual([]);
    expect(window.confirm).not.toHaveBeenCalled();
  });

  it("can dismiss a pending first-load retry without its late response reopening the note", async () => {
    vi.mocked(getNote).mockRejectedValue(failure());
    const { router } = mount();
    await screen.findByRole("alert");
    let recover!: (value: NoteResponse) => void;
    vi.mocked(getNote).mockImplementation(() => new Promise((resolve) => { recover = resolve; }));
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await screen.findByRole("status");
    fireEvent.click(screen.getByRole("button", { name: "Close tab" }));
    await screen.findByText("Home");
    await act(async () => recover(note()));
    expect(router.state.location.pathname).toBe("/");
    expect(screen.getByText("Home")).toBeInTheDocument();
    expect(JSON.parse(localStorage.getItem("track.tabs")!)).toEqual([]);
  });

  it("leaves a failed configured home note for the workspace, with working Back and Forward", async () => {
    vi.mocked(getNote).mockRejectedValue(failure());
    const { router, history } = mount({ path: "/", homeNote: true });
    expect(await screen.findByRole("button", { name: "Go to workspace" })).toBeEnabled();
    expect(screen.queryByRole("button", { name: "Close tab" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Go to workspace" }));
    await screen.findByText("Workspace");
    expect(router.state.location.pathname).toBe("/empty");
    await act(async () => history.back());
    await screen.findByRole("button", { name: "Go to workspace" });
    expect(router.state.location.pathname).toBe("/");
    await act(async () => history.forward());
    await screen.findByText("Workspace");
  });

  it("does not let a late retry replace a newer note after navigation", async () => {
    const { client, router } = mount();
    await screen.findByText("Saved a");
    await failRefresh(client);
    let recover!: (value: NoteResponse) => void;
    vi.mocked(getNote).mockImplementation((id) => id === "a"
      ? new Promise((resolve) => { recover = resolve; }) : Promise.resolve(note(id)));
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await screen.findByRole("button", { name: "Retrying…" });
    fireEvent.click(screen.getByRole("link", { name: "Open B" }));
    await screen.findByText("Saved b");
    await act(async () => recover(note("a", "Late a", "late")));
    expect(router.state.location.pathname).toBe("/notes/b");
    expect(screen.getByTestId("preview")).toHaveTextContent("Saved b");
    expect(screen.queryByText("Late a")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

it("allows read-only layout controls while retaining save protection", async () => {
  const response = note(); response.note.read_only = true;
  vi.mocked(getNote).mockResolvedValue(response);
  mount();
  fireEvent.click(await screen.findByRole("button", { name: "Display mode: Preview" }));
  fireEvent.click(screen.getByRole("menuitemradio", { name: "Edit" }));
  expect(await screen.findByRole("textbox", { name: "Note body" })).toHaveAttribute("aria-readonly", "true");
  expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  expect(saveNote).not.toHaveBeenCalled();
});

it("revalidates a read-only response arriving after storage's ready invalidation", async () => {
  let complete!: (response: NoteResponse) => void;
  vi.mocked(getNote).mockImplementationOnce(() => new Promise(resolve => { complete = resolve; }))
    .mockResolvedValue(note());
  const { client } = mount({ storageReady: true });
  await waitFor(() => expect(getNote).toHaveBeenCalledTimes(1));
  const snapshot = note(); snapshot.note.read_only = true;
  await act(async () => complete(snapshot));
  await screen.findByText("Reading remains available. Editing is disabled until the index recovers.");
  // A fresh verified poll, rather than another phase transition, must release the late snapshot.
  await act(async () => { client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 1 },
    { updatedAt: Date.now() + 1 }); });
  await waitFor(() => expect(screen.queryByText("Reading remains available. Editing is disabled until the index recovers.")).toBeNull());
  expect(getNote).toHaveBeenCalledTimes(2);
  const oldSnapshot = note("a", "Older cached source", "older"); oldSnapshot.note.read_only = true;
  vi.mocked(getNote).mockResolvedValue(oldSnapshot);
  await act(async () => { await client.invalidateQueries({ queryKey: queryKeys.note("a") }); });
  await screen.findByRole("button", { name: "Retry note" });
  expect(await screen.findByTestId("preview")).toHaveTextContent("Saved a");
  expect(saveNote).not.toHaveBeenCalled();
});

it("bounds automatic read-only recovery and retains an explicit retry", async () => {
  const snapshot = note(); snapshot.note.read_only = true;
  vi.mocked(getNote).mockResolvedValue(snapshot);
  const { client } = mount();
  await screen.findByRole("button", { name: "Retry note" });
  for (const offset of [1000, 2000]) {
    await act(async () => { client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 1 },
      { updatedAt: Date.now() + offset }); });
    await waitFor(() => expect(getNote).toHaveBeenCalledTimes(offset === 1000 ? 2 : 3));
  }
  await act(async () => { client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 1 },
    { updatedAt: Date.now() + 3000 }); });
  expect(getNote).toHaveBeenCalledTimes(3);
  await act(async () => { client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 2 },
    { updatedAt: Date.now() + 4000 }); });
  await waitFor(() => expect(getNote).toHaveBeenCalledTimes(4));
  fireEvent.click(screen.getByRole("button", { name: "Retry note" }));
  await waitFor(() => expect(getNote).toHaveBeenCalledTimes(5));
  expect(saveNote).not.toHaveBeenCalled();
});

it("preserves a successful save across late reads and older read-only snapshots", async () => {
  const { client } = mount(); await screen.findByText("Saved a");
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  changeBody(await screen.findByRole("textbox", { name: "Note body" }), "Saved final body");
  let late!: (response: NoteResponse) => void;
  const oldSnapshot = note("a", "Old startup body", "startup"); oldSnapshot.note.read_only = true;
  vi.mocked(getNote).mockImplementationOnce(() => new Promise(resolve => { late = resolve; })).mockResolvedValue(oldSnapshot);
  void client.invalidateQueries({ queryKey: queryKeys.note("a") });
  await waitFor(() => expect(getNote).toHaveBeenCalledTimes(2));
  vi.mocked(saveNote).mockResolvedValue({ note_id: "a", etag: "saved", saved: true });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(saveNote).toHaveBeenCalledTimes(1));
  await screen.findByRole("button", { name: "Retry note" });
  await act(async () => late(note("a", "Late old body", "old")));
  expect(screen.getByRole("textbox", { name: "Note body" })).toHaveTextContent("Saved final body");
  expect(client.getQueryData<NoteResponse>(queryKeys.note("a"))?.note.etag).not.toBe("old");
  fireEvent.click(screen.getByRole("button", { name: "Display mode: Edit" }));
  fireEvent.click(screen.getByRole("menuitemradio", { name: "Preview" }));
  fireEvent.click(screen.getByRole("button", { name: "Display mode: Preview" }));
  fireEvent.click(screen.getByRole("menuitemradio", { name: "Edit" }));
  expect(screen.getByRole("textbox", { name: "Note body" })).toHaveTextContent("Saved final body");
  expect(saveNote).toHaveBeenCalledTimes(1);
});

it("preserves a typed draft and keeps it locked until the note itself is verified", async () => {
  const { client } = mount(); await screen.findByText("Saved a");
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  const input = await screen.findByRole("textbox", { name: "Note body" });
  changeBody(input, "My typed draft 日本語");
  const snapshot = note("a", "Older uncertain source", "uncertain"); snapshot.note.read_only = true;
  vi.mocked(getNote).mockResolvedValue(snapshot);
  await act(async () => { await client.invalidateQueries({ queryKey: queryKeys.note("a") }); });
  await waitFor(() => expect(screen.getByRole("textbox", { name: "Note body" })).toHaveAttribute("aria-readonly", "true"));
  expect(screen.getByRole("textbox", { name: "Note body" })).toHaveTextContent("My typed draft 日本語");
  await act(async () => { client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 1 }, { updatedAt: Date.now() + 1000 }); });
  await waitFor(() => expect(getNote).toHaveBeenCalledTimes(3));
  expect(screen.getByRole("textbox", { name: "Note body" })).toHaveAttribute("aria-readonly", "true"); expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  expect(screen.getByRole("textbox", { name: "Note body" })).toHaveTextContent("My typed draft 日本語"); expect(saveNote).not.toHaveBeenCalled();
  vi.mocked(getNote).mockResolvedValue(note("a", "External verified source", "external"));
  await act(async () => { client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 1 }, { updatedAt: Date.now() + 2000 }); });
  await waitFor(() => expect(screen.getByRole("textbox", { name: "Note body" })).toHaveAttribute("aria-readonly", "false"));
  expect(screen.getByRole("textbox", { name: "Note body" })).toHaveTextContent("My typed draft 日本語"); expect(saveNote).not.toHaveBeenCalled();
});

it("keeps draft focus, selection and scroll through unchanged background storage checks", async () => {
  const { client } = mount();
  await screen.findByText("Saved a");
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame"] });
  try {
    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    const editor = screen.getByRole<HTMLElement>("textbox", { name: "Note body" });
    changeBody(editor, "Unsaved draft 日本語");
    editor.focus();
    const view = EditorView.findFromDOM(editor)!;
    view.dispatch({ selection: { anchor: 2, head: 6 } });
    // Drain selection events and their intentional caret-reveal frames before establishing
    // the background-only scroll position. A wall-clock sleep races those frames under load.
    await act(async () => { await vi.runAllTimersAsync(); });
    view.scrollDOM.scrollTop = 42;
    for (let tick = 1; tick <= 3; tick++) {
      await act(async () => {
        client.setQueryData(["storage-status"], { phase: "ready", read_only: false, generation: 1 }, { updatedAt: Date.now() + tick * 1000 });
        await vi.runAllTimersAsync();
      });
    }
    expect(screen.getByRole("textbox", { name: "Note body" })).toBe(editor);
    expect(editor).toHaveTextContent("Unsaved draft 日本語");
    expect(document.activeElement).toBe(editor);
    expect([view.state.selection.main.from, view.state.selection.main.to, view.scrollDOM.scrollTop]).toEqual([2, 6, 42]);
    expect(saveNote).not.toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
  }
});

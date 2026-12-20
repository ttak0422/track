import { QueryClient } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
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
      for (const key of ["track.tabs", "track.recent"]) {
        const entries = JSON.parse(localStorage.getItem(key)!);
        expect(entries.map((entry: { id: string }) => entry.id)).toEqual(["home"]);
      }
    });
    fireEvent.click(base === "/" ? rail.getByRole("link", { name: "Start page" }) : home);
    await waitFor(() => expect(mounted.container.querySelector(".note-preview")).toHaveTextContent("Welcome back"));
  } finally {
    mounted.unmount();
    router.history.destroy();
    client.clear();
  }
});

import { fetchAssetText, getOgp, searchNotes } from "./api";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// The published chart options the static export generates are locked (ADR 0069), so the reader fetches
// "<name>.echarts.bin" and opens it, while the reference in the note body keeps naming the kind
// (".echarts.json"). Both fixtures come from
// internal/track/site/lock.go — see lock.test.ts for the same key.
const KEY = "LG4/Bc9q+UaWD+sEC9s/LpmC3x1KBuBGmFh/NsbBdAA=";
const BLOB =
  "1a2npt5isSpeSoXgXTbocf/S/NLInRT/FleFYxGj1ckLCZAwtp3vBN/eA82UQeCt8CytLWpeo9rEznAFlv/eY3UkLCHtMvGXUgGHrBTAldexOM30k5PgrLFtOHU=";

const fetched: string[] = [];

beforeEach(() => {
  window.__trackLock = KEY;
  fetched.length = 0;
  vi.stubGlobal("fetch", async (url: string) => {
    fetched.push(url);
    return url.endsWith(".bin")
      ? new Response(Uint8Array.from(atob(BLOB), (c) => c.charCodeAt(0)))
      : new Response("plain text");
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.resetModules();
});

it("reads a note from the published bundle with a GET and exposes no writes", async () => {
  const request = vi.spyOn(globalThis, "fetch");
  const api = await import("./api");
  await api.getNote("abc");
  expect(request).toHaveBeenCalledExactlyOnceWith("/data/note/abc.bin");
  expect(Object.keys(api).filter(name => /^(save|create|delete|update|set|upload)/.test(name))).toEqual([]);
});

it.each([404, 503])("checks the generation before treating a note as missing (site %i)", async (status) => {
  const { getNote } = await import("./api");
  const { setStalePageHandler } = await import("./runtime");
  const reload = vi.fn();
  setStalePageHandler(reload);
  const request = vi.fn()
    .mockResolvedValueOnce(new Response(null, { status: 404 }))
    .mockResolvedValueOnce(new Response(null, { status }));
  vi.stubGlobal("fetch", request);

  const error = await getNote("old").catch((err: unknown) => err);
  expect(error).toBeInstanceOf(Error);
  expect(error).not.toMatchObject({ status: 404 });
  expect(request).toHaveBeenLastCalledWith("/data/site.bin", { method: "HEAD", cache: "no-store" });
  expect(reload).toHaveBeenCalledTimes(status === 404 ? 1 : 0);
});

describe("searchNotes", () => {
  it("ignores the vault on the published site, whose search is one vault baked into the bundle", async () => {
    await searchNotes("alpha", 100, "work");
    expect(fetched).toEqual(["/data/notes.bin", "/data/search.bin"]);
  });
});

describe("fetchAssetText", () => {
  it("opens the locked chart option on a published site", async () => {
    const text = await fetchAssetText("assets/abc.echarts.json");
    expect(fetched).toEqual(["assets/abc.echarts.bin"]);
    expect(JSON.parse(text)).toEqual({ notes: [{ note_id: "abc", title: "Home" }] });
  });

  it("leaves an author's own attachment alone", async () => {
    expect(await fetchAssetText("assets/abc.mermaid")).toBe("plain text");
    expect(fetched).toEqual(["assets/abc.mermaid"]);
  });

});

describe("published graph data", () => {
  // Locks a graph payload with the page's key (see lock.test.ts) and stubs fetch to serve it as the
  // .bin file staticData asks for.
  async function serveGraph(graph: unknown) {
    const { lock } = await import("./lock");
    const locked = await lock(JSON.stringify({ graph }));
    vi.stubGlobal("fetch", async (url: string) => {
      fetched.push(String(url));
      return new Response(Uint8Array.from(atob(locked), (c) => c.charCodeAt(0)));
    });
  }

  const wholeGraph = {
    center_id: "",
    nodes: [
      { note_id: "1fBExGozUeXAXNB324DsDk", file_kind: "note", title: "Babel", size: 3 },
      { note_id: "5bsKWpzrLcdY0SkLtwsCr9", file_kind: "note", title: "Foreign" },
    ],
    edges: [{ source_id: "1fBExGozUeXAXNB324DsDk", target_id: "5bsKWpzrLcdY0SkLtwsCr9" }],
  };

  it("reads the whole-vault graph from the locked graph.bin", async () => {
    vi.stubEnv("VITE_TRACK_STATIC", "1");
    vi.resetModules();
    const { getGraph } = await import("./api");
    await serveGraph(wholeGraph);

    // The published bundle holds a single vault, so the scope a live caller would name is ignored.
    const data = await getGraph("work");
    expect(fetched).toEqual(["/data/graph.bin"]);
    expect(data.graph).toEqual(wholeGraph);
  });

  it("derives a note's local graph from the bundle and marks the centre", async () => {
    vi.stubEnv("VITE_TRACK_STATIC", "1");
    vi.resetModules();
    const { getLocalGraph } = await import("./api");
    await serveGraph(wholeGraph);

    const data = await getLocalGraph("1fBExGozUeXAXNB324DsDk");
    expect(fetched).toEqual(["/data/graph.bin"]);
    expect(data.graph.center_id).toBe("1fBExGozUeXAXNB324DsDk");
    expect(data.graph.nodes).toContainEqual({
      note_id: "1fBExGozUeXAXNB324DsDk",
      file_kind: "note",
      title: "Babel",
      size: 3,
      center: true,
    });
    // The 1-hop neighbourhood: the centre plus its direct neighbours, never the whole vault.
    expect(data.graph.nodes.map((node) => node.note_id).sort()).toEqual([
      "1fBExGozUeXAXNB324DsDk",
      "5bsKWpzrLcdY0SkLtwsCr9",
    ]);
    expect(data.graph.edges).toEqual(wholeGraph.edges);
  });
});

describe("parseOgp", () => {
  it("reads the Open Graph tags and resolves a relative image", async () => {
    const { parseOgp } = await import("./api");
    const html = `<html><head>
      <title>ignored when og:title is present</title>
      <meta property="og:title" content="A linked page">
      <meta property="og:description" content="What the page says about itself.">
      <meta property="og:image" content="/images/card.png">
      <meta property="og:site_name" content="Example">
    </head><body><meta property="og:title" content="body tags are not metadata"></body></html>`;
    expect(parseOgp(html, "https://example.com/post", "https://example.com/post")).toEqual({
      url: "https://example.com/post",
      title: "A linked page",
      description: "What the page says about itself.",
      image: "https://example.com/images/card.png",
      site_name: "Example",
    });
  });

  it("falls back to <title> and the host, and drops an unsafe image", async () => {
    const { parseOgp } = await import("./api");
    const html = `<html><head>
      <title>  Untagged page  </title>
      <meta name="description" content="Only a plain description tag.">
      <meta property="og:image" content="javascript:alert(1)">
    </head></html>`;
    expect(parseOgp(html, "https://example.org/page", "https://example.org/page")).toEqual({
      url: "https://example.org/page",
      title: "Untagged page",
      description: "Only a plain description tag.",
      site_name: "example.org",
    });
  });
});

describe("getOgp on a published site", () => {
  it("fetches and parses the linked page directly", async () => {
    const fetch = vi.fn(async () => new Response("<title>Published link</title>", { headers: { "content-type": "text/html" } }));
    vi.stubGlobal("fetch", fetch);
    const url = "https://example.com/post";
    expect(await getOgp(url)).toEqual({ url, title: "Published link", site_name: "example.com" });
    expect(fetch).toHaveBeenCalledExactlyOnceWith(url);
  });

  it("degrades to the bare card when the host refuses the cross-origin read", async () => {
    vi.stubGlobal("fetch", async () => {
      throw new TypeError("Failed to fetch");
    });
    expect(await getOgp("https://example.net/strict")).toEqual({ url: "https://example.net/strict" });
  });

  it("degrades to the bare card when the response is not HTML", async () => {
    vi.stubGlobal("fetch", async () => new Response("{}", { headers: { "content-type": "application/json" } }));
    expect(await getOgp("https://example.com/data.json")).toEqual({ url: "https://example.com/data.json" });
  });
});

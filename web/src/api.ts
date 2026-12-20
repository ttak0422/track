import { browserOgp } from "./ogp";
import { unlock } from "./lock";
import { dataURL, reportStalePage } from "./runtime";
import { bodyHits, titleHits, type SearchCorpus, type SearchDoc } from "./staticSearch";
import type {
  AgendaResponse,
  Graph,
  GraphResponse,
  HierarchyResponse,
  NoteID,
  NoteResponse,
  NotesResponse,
  OgpResponse,
  ResolveResponse,
  SearchResponse,
  SearchResult,
  SiteResponse,
  TaskListResponse,
} from "./types";

export class APIError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "APIError";
  }
}

// staticData fetches one file from the exported data bundle. It is only used in static mode; the file is
// a plain static asset, so an ordinary fetch works without a server — but it is locked (ADR 0069), so
// what comes back is bytes, not JSON, until unlock() opens it with the site's key. Callers name the file
// by what it holds ("notes.json"); the published file is "<name>.bin", the same swap export-site makes.
async function staticData<T>(path: string): Promise<T> {
  const response = await fetch(dataURL(path.replace(/\.json$/, ".bin")));
  if (!response.ok) {
    if (response.status === 404) {
      // History and tabs can outlive a note. Reloading its URL would lose the
      // reader itself. Check the generation only on this exceptional path.
      if (path.startsWith("note/")) {
        const site = await fetch(dataURL("site.bin"), { method: "HEAD", cache: "no-store" });
        if (site.ok) throw new APIError(404, "This note is no longer available.");
        if (site.status !== 404) throw new APIError(site.status, "Could not check the current site.");
      }
      reportStalePage();
    }
    throw new Error(`${response.status} ${response.statusText}`);
  }
  return JSON.parse(await unlock(await response.arrayBuffer())) as T;
}

export function searchNotes(query: string, limit = 100, vault = ""): Promise<SearchResponse> {
  return staticSearch(query, limit);
}

// A published bundle never changes under the page, so both files a search reads are fetched once and
// held as the promise, not the value — several keystrokes in flight share the one request. The
// corpus is fetched on the first search that needs it and never as part of first paint, so a reader
// who does not search never downloads it. The link dictionary (resolve.json) is shared the same way:
// one note renders one useResolveQuery per link term, and without sharing the same dictionary was
// fetched, decrypted, and parsed once per term (18 fetches observed on the help top page).
let notesFile: Promise<SearchResult[]> | null = null;
let corpus: Promise<{ docs: SearchDoc[]; unavailable?: boolean }> | null = null;
let resolveFile: Promise<Record<string, ResolveResponse["note"]>> | null = null;

function staticNotes(): Promise<SearchResult[]> {
  notesFile ??= staticData<NotesResponse>("notes.json").then(
    (data) => data.notes,
    (err: unknown) => {
      notesFile = null;
      throw err;
    },
  );
  return notesFile;
}

function searchCorpus(): Promise<{ docs: SearchDoc[]; unavailable?: boolean }> {
  corpus ??= staticData<SearchCorpus>("search.json").then(
    (data) => ({ docs: data.docs ?? [] }),
    () => {
      // A bundle built before search.json existed has no corpus, and the site should still answer
      // title-and-tag rather than fail a search it can half-answer. Drop the cache on the way out
      // so a transient failure costs one search rather than the whole session.
      corpus = null;
      return { docs: [], unavailable: true };
    },
  );
  return corpus;
}

// The published site's search composes exactly like the engine's (internal/track/search): title hits
// first, then body hits for the notes the titles did not already name, sharing one budget.
async function staticSearch(query: string, limit: number): Promise<SearchResponse> {
  const notes = await staticNotes();
  const titles = titleHits(notes, query).slice(0, limit);
  if (titles.length >= limit) {
    return { results: titles };
  }
  const skip = new Set(titles.map((note) => String(note.note_id)));
  const corpus = await searchCorpus();
  return {
    results: [...titles, ...bodyHits(notes, corpus.docs, query, limit - titles.length, skip)],
    ...(corpus.unavailable
      ? {
          read_state: {
            partial: true,
            cache_used: false,
            checked_at: Date.now(),
            issues: [{ path: dataURL("search.bin"), reason: "Full-text index unavailable" }],
          },
        }
      : {}),
  };
}

// The hierarchy menu fetches the published tree when opened.
export function getHierarchy(): Promise<HierarchyResponse> {
  return staticData<HierarchyResponse>("hierarchy.json");
}
export function listNotes(): Promise<NotesResponse> {
  return staticData<NotesResponse>("notes.json");
}
export function listDatedTasks(): Promise<TaskListResponse> {
  return staticData<TaskListResponse>("tasks.json");
}

function staticResolveMap(): Promise<Record<string, ResolveResponse["note"]>> {
  resolveFile ??= staticData<Record<string, ResolveResponse["note"]>>("resolve.json").then(
    (map) => map,
    (err: unknown) => {
      resolveFile = null;
      throw err;
    },
  );
  return resolveFile;
}

export function resolveTerm(term: string, vault = ""): Promise<ResolveResponse> {
  return staticResolveMap().then((map) => {
    const note = map[term];
    return note ? { found: true, note } : { found: false, note: { note_id: "", file_kind: "note", title: term } };
  });
}
export function getAgenda(date: string, vault = ""): Promise<AgendaResponse> {
  return staticData<NotesResponse>("notes.json").then((data) => ({
    date,
    notes: data.notes.filter((note) => (note.days ?? []).includes(date)),
  }));
}
export function getNote(noteID: NoteID): Promise<NoteResponse> {
  return staticData<NoteResponse>(`note/${encodeURIComponent(noteID)}.json`);
}
export function getLocalGraph(noteID: NoteID): Promise<GraphResponse> {
  return staticData<GraphResponse>("graph.json").then((data) => ({
    graph: localGraph(data.graph, noteID),
  }));
}
export function getGraph(vault = ""): Promise<GraphResponse> {
  return staticData<GraphResponse>("graph.json");
}
export function getOgp(url: string): Promise<OgpResponse> {
  return browserOgp(url);
}
export { parseOgp } from "./ogp";

// getSite returns the published site's entry note. Static mode only.
export function getSite(): Promise<SiteResponse> {
  return staticData<SiteResponse>("site.json");
}

// Text embeds load their source from the exported attachment.
// One kind of asset is locked (ADR 0069): the ".echarts.json" chart options the export generates, which
// are a chart's data in machine shape rather than a file the author attached. The reference keeps naming
// the kind while the published file is "<name>.echarts.bin", the same swap the data bundle makes.
export async function fetchAssetText(href: string): Promise<string> {
  const locked = /\.echarts\.json$/i.test(href);
  const response = await fetch(locked ? href.replace(/\.json$/i, ".bin") : href);
  if (!response.ok) {
    throw new Error(`${response.status} ${response.statusText}`);
  }
  return locked ? unlock(await response.arrayBuffer()) : response.text();
}

// localGraph derives the 1-hop neighbourhood of a note from the full graph, marking the center, so the
// static site does not need a separate file per note.
function localGraph(graph: Graph, noteID: NoteID): Graph {
  const keep = new Set<NoteID>([noteID]);
  for (const edge of graph.edges) {
    if (edge.source_id === noteID) keep.add(edge.target_id);
    if (edge.target_id === noteID) keep.add(edge.source_id);
  }
  return {
    center_id: noteID,
    nodes: graph.nodes.filter((n) => keep.has(n.note_id)).map((n) => ({ ...n, center: n.note_id === noteID })),
    edges: graph.edges.filter((e) => keep.has(e.source_id) && keep.has(e.target_id)),
  };
}

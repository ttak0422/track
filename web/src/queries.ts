import { useQuery } from "@tanstack/react-query";
import {
  APIError,
  fetchAssetText,
  getAgenda,
  getGraph,
  getHierarchy,
  getLocalGraph,
  getNote,
  getOgp,
  getSite,
  listDatedTasks,
  listNotes,
  resolveTerm,
  searchNotes,
} from "./api";
import type { NoteID } from "./types";

export const queryKeys = {
  site: () => ["site"] as const,
  agenda: (date: string, vault = "") => ["agenda", vault, date] as const,
  graph: (vault = "") => ["graph", vault] as const,
  hierarchy: () => ["hierarchy"] as const,
  localGraph: (noteID: NoteID) => ["graph", "local", noteID] as const,
  note: (noteID: NoteID) => ["note", noteID] as const,
  notes: () => ["notes"] as const,
  datedTasks: () => ["tasks", "dated"] as const,
  resolve: (term: string, vault = "") => ["resolve", vault, term] as const,
  search: (query: string, limit: number, vault = "") => ["search", vault, query, limit] as const,
  ogp: (url: string) => ["ogp", url] as const,
  assetText: (href: string) => ["assetText", href] as const,
};
export function useAgendaQuery(date: string, vault = "", options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: queryKeys.agenda(date, vault),
    queryFn: () => getAgenda(date, vault),
    enabled: (options?.enabled ?? true) && date !== "",
  });
}

export function useOgpQuery(url: string, enabled = true) {
  return useQuery({
    queryKey: queryKeys.ogp(url),
    queryFn: () => getOgp(url),
    enabled: enabled && url !== "",
    // Link metadata is effectively static for a session, so never refetch.
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
  });
}

export function useAssetTextQuery(href: string, enabled = true) {
  return useQuery({
    queryKey: queryKeys.assetText(href),
    queryFn: () => fetchAssetText(href),
    enabled: enabled && href !== "",
    // The reader re-fetches a note when it changes, so caching an asset's text for the session is enough.
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
  });
}

// useSearchQuery searches within the working vault when one is selected ("" is
// the launch vault), and federates across every served vault when scope is the
// launch one. The vault rides in the key, so switching scope refetches instead
// of reusing another vault's results.
export function useSearchQuery(query: string, limit = 100, vault = "", options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: queryKeys.search(query, limit, vault),
    queryFn: () => searchNotes(query, limit, vault),
    enabled: options?.enabled ?? true,
  });
}

export function useNotesQuery() {
  return useQuery({
    queryKey: queryKeys.notes(),
    queryFn: listNotes,
  });
}

export function useDatedTasksQuery() {
  return useQuery({
    queryKey: queryKeys.datedTasks(),
    queryFn: listDatedTasks,
  });
}

export function useHierarchyQuery(enabled: boolean) {
  return useQuery({
    queryKey: queryKeys.hierarchy(),
    queryFn: getHierarchy,
    enabled,
    staleTime: Infinity,
  });
}
export function useSiteQuery() {
  return useQuery({
    queryKey: queryKeys.site(),
    queryFn: getSite,
    staleTime: Infinity,
  });
}

export function useResolveQuery(term: string, vault = "") {
  return useQuery({
    queryKey: queryKeys.resolve(term, vault),
    queryFn: () => resolveTerm(term, vault),
    enabled: term.trim() !== "",
  });
}

export function retryRead(failureCount: number, error: Error): boolean {
  if (error instanceof APIError && error.status >= 400 && error.status < 500) return false;
  return failureCount < 1;
}

export function useNoteQuery(noteID: NoteID, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: queryKeys.note(noteID),
    queryFn: () => getNote(noteID),
    enabled: options.enabled ?? true,
  });
}

export function useGraphQuery(enabled = true, vault = "") {
  return useQuery({
    queryKey: queryKeys.graph(vault),
    queryFn: () => getGraph(vault),
    enabled,
  });
}

export function useLocalGraphQuery(noteID: NoteID | undefined, enabled = noteID !== undefined) {
  return useQuery({
    queryKey: queryKeys.localGraph(noteID ?? ""),
    queryFn: () => {
      if (noteID === undefined) {
        throw new Error("note id is required for local graph");
      }
      return getLocalGraph(noteID);
    },
    enabled,
  });
}

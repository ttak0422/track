import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { NoteID } from "./types";
import { vaultOf } from "./vaultId";

interface RecentNote {
  id: NoteID;
  title: string;
}

interface RecentNotes {
  recent: RecentNote[];
  remember: (id: NoteID, title?: string) => void;
  forgetMissing: (id: NoteID) => void;
}

const RecentNotesContext = createContext<RecentNotes | null>(null);
const RECENT_KEY = "track.recent";
const RECENT_LIMIT = 100;

// Keep bare IDs visible in every scope. They identify the launch vault or predate qualification.
export function recentsForScope(recent: RecentNote[], scope: string): RecentNote[] {
  if (scope === "") return recent;
  return recent.filter((entry) => {
    const vault = vaultOf(entry.id);
    return vault === "" || vault === scope;
  });
}

function loadRecent(): RecentNote[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.localStorage.getItem(RECENT_KEY);
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((entry) => typeof entry?.id === "string" && entry.id !== "")
      .slice(0, RECENT_LIMIT)
      .map(({ id, title }) => ({ id, title: typeof title === "string" ? title : "" }));
  } catch {
    return [];
  }
}

export function RecentNotesProvider({ children }: { children: ReactNode }) {
  // Only the History panels render these entries. Both stay closed during prerender and hydration.
  const [recent, setRecent] = useState(loadRecent);

  // Only persist a change. Opening an unrelated route must leave stored history alone.
  const previous = useRef(recent);
  useEffect(() => {
    if (recent === previous.current) return;
    previous.current = recent;
    try {
      window.localStorage.setItem(RECENT_KEY, JSON.stringify(recent));
    } catch {
      // Keep navigation and the in-memory history working when storage is unavailable.
    }
  }, [recent]);

  // The reader records visits directly, including the start note and browser Back/Forward.
  // Keep a cached label while a revisited note is loading.
  const remember = useCallback((id: NoteID, title?: string) => {
    setRecent((entries) => {
      const label = title ?? entries.find((entry) => entry.id === id)?.title ?? "";
      if (entries[0]?.id === id && entries[0].title === label) return entries;
      return [{ id, title: label }, ...entries.filter((entry) => entry.id !== id)].slice(0, RECENT_LIMIT);
    });
  }, []);

  const forgetMissing = useCallback((id: NoteID) => {
    setRecent((entries) => entries.some((entry) => entry.id === id)
      ? entries.filter((entry) => entry.id !== id)
      : entries);
  }, []);

  const value = useMemo(() => ({ recent, remember, forgetMissing }), [recent, remember, forgetMissing]);
  return <RecentNotesContext.Provider value={value}>{children}</RecentNotesContext.Provider>;
}

export function useRecentNotes(): RecentNotes {
  const value = useContext(RecentNotesContext);
  if (!value) throw new Error("useRecentNotes requires RecentNotesProvider");
  return value;
}

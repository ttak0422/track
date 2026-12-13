import "./workspace.css";
import { useEffectEvent, useEffect, useImperativeHandle, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { idParams } from "../vaultId";
import { nativeReadingEnabled, requestReadingFocus } from "../keybindings/useReadingKeybindings";
import { hasReadingOverlay } from "../keybindings/readingContext";
import { prose, type Passage } from "./passage";
import { NoteDesk } from "./NoteDesk";

interface Thread {
  id: string;
  passage: Passage;
  messages: { id: string; body: string; at: string }[];
  resolved: boolean;
}
interface Comments {
  revision: number;
  threads: Thread[];
}
export interface CommentControl {
  start: (range: Range) => void;
}
interface Props {
  id: string;
  etag: string;
  control: RefObject<CommentControl | null>;
  article: RefObject<HTMLElement | null>;
  writable: boolean;
}

export function NoteWorkspace({ id, etag, control, article, writable }: Props) {
  const native = nativeReadingEnabled();
  const [view, setView] = useState<"desk" | "list" | null>(null);
  const client = useQueryClient();
  const url = "/api/note/comments?" + idParams(id);
  const query = useQuery({ queryKey: ["comments", id], queryFn: () => api<Comments>(url), retry: false });
  const [active, setActive] = useState<string | null>(null);
  const [draft, setDraft] = useState<Passage | null>(null);
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [missing, setMissing] = useState<string[]>([]);
  const panel = useRef<HTMLElement>(null);
  const threads = query.data?.threads;
  const selected = threads?.find((t) => t.id === active);
  const passage = draft ?? selected?.passage;
  const root = () => article.current?.querySelector<HTMLElement>(".note-preview .markdown-view");
  function open(thread: Thread | null, next: Passage | null = null) {
    if (busy || (text.trim() && !window.confirm("Discard the unsent comment?"))) return;
    setText("");
    setError("");
    setActive(thread?.id ?? null);
    setDraft(next);
    if (!thread && !next) requestAnimationFrame(() => requestReadingFocus());
  }
  const onHighlight = useEffectEvent((t: Thread) => open(t));
  useImperativeHandle(control, () => ({
    start(range) {
      const el = root();
      const p = el && prose(el).capture(range, etag);
      if (!p) {
        setError("Select continuous note text without embedded controls.");
        return;
      }
      open(null, p);
    },
  }));
  useEffect(() => {
    if (!threads?.length && !draft) return;
    const a = article.current;
    if (!a) return;
    const ranges = new Map<Range, Thread>();
    const registry = globalThis.CSS?.highlights;
    function update() {
      const el = root();
      if (!el) return;
      const doc = prose(el);
      ranges.clear();
      const lost: string[] = [];
      for (const t of threads ?? []) {
        const r = doc.locate(t.passage, etag);
        if (!r) lost.push(t.id);
        else if (!t.resolved) ranges.set(r, t);
      }
      setMissing((old) => (old.join() === lost.join() ? old : lost));
      if (!registry || typeof Highlight === "undefined") return;
      const highlight = new Highlight(...ranges.keys());
      const pending = draft && doc.locate(draft, etag);
      if (pending) highlight.add(pending);
      registry.set("track-comment", highlight);
    }
    function click(e: MouseEvent) {
      if (!window.getSelection()?.isCollapsed || (e.target as Element).closest("a,button")) return;
      for (const [r, t] of ranges) {
        if (
          [...r.getClientRects()].some(
            (b) => b.left <= e.clientX && b.right >= e.clientX && b.top <= e.clientY && b.bottom >= e.clientY,
          )
        ) {
          onHighlight(t);
          return;
        }
      }
    }
    update();
    const observer = new MutationObserver(update);
    observer.observe(a, { childList: true, subtree: true, characterData: true });
    a.addEventListener("click", click);
    return () => {
      observer.disconnect();
      a.removeEventListener("click", click);
      registry?.delete("track-comment");
    };
  }, [threads, draft, etag]);
  useEffect(() => {
    if (!passage) return;
    const el = root();
    if (el && !draft) {
      const r = prose(el).locate(passage, etag);
      const reader = el.closest(".reader");
      if (reader && r && typeof r.getBoundingClientRect === "function") {
        const box = reader.getBoundingClientRect(),
          line = r.getBoundingClientRect();
        if (line.top < box.top || line.bottom > box.bottom - 80)
          reader.scrollTop += line.top - box.top - box.height / 3;
      }
    }
    panel.current?.querySelector<HTMLElement>(draft ? "textarea" : "button")?.focus({ preventScroll: true });
  }, [passage]);
  useEffect(() => {
    if (view) return;
    function key(e: KeyboardEvent) {
      if (
        e.isComposing ||
        e.keyCode === 229 ||
        e.defaultPrevented ||
        e.metaKey ||
        e.altKey ||
        e.ctrlKey ||
        e.shiftKey ||
        e.repeat
      )
        return;
      if (
        passage &&
        e.key === "Escape" &&
        (panel.current?.contains(e.target as Node) || e.target === article.current?.closest(".reader"))
      ) {
        e.preventDefault();
        open(null);
        return;
      }
      if (
        !native ||
        e.target !== article.current?.closest(".reader") ||
        hasReadingOverlay(document) ||
        !window.getSelection()?.isCollapsed
      )
        return;
      if (e.key === "d") setView("desk");
      else if (e.key === "f") setView("list");
      else if (e.key === "c" && threads?.length) open(threads[0]);
      else return;
      e.preventDefault();
    }
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  });
  async function save(resolved?: boolean) {
    if (!query.data || busy || !writable) return;
    setBusy(true);
    setError("");
    try {
      const result = await api<Comments>(url, {
        method: "POST",
        body: {
          revision: query.data.revision,
          id: active ?? "",
          passage: draft,
          body: resolved === undefined ? text : "",
          resolved,
        },
      });
      client.setQueryData(["comments", id], result);
      if (draft) setActive(result.threads.at(-1)!.id);
      setDraft(null);
      setText("");
      if (resolved) {
        setActive(null);
        requestAnimationFrame(() => requestReadingFocus());
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not save comment");
      void query.refetch();
    } finally {
      setBusy(false);
    }
  }
  return createPortal(
    <>
      <nav className="work-dock" aria-label="Note workspace">
        <button onClick={() => setView("list")}>{native ? "F · " : ""}Notes</button>
        <button onClick={() => setView("desk")}>{native ? "D · " : ""}Desk</button>
        {!!threads?.length && (
          <button onClick={() => open(passage ? null : threads[0])}>
            {native ? "C · " : ""}Comments ({threads.length})
          </button>
        )}
        {query.isError && <button onClick={() => void query.refetch()}>Retry comments</button>}
        {error && !passage && (
          <button role="alert" onClick={() => setError("")}>
            {error} ×
          </button>
        )}
      </nav>
      {view && (
        <NoteDesk
          id={id}
          initial={view}
          native={native}
          close={() => {
            setView(null);
            requestAnimationFrame(() => requestReadingFocus());
          }}
        />
      )}
      {passage && (
        <aside ref={panel} role="dialog" aria-label="Inline comment" className="work-comments">
          <nav>
            <strong>{draft ? "Add comment" : selected?.resolved ? "Resolved" : "Comment"}</strong>
            {selected && threads && threads.length > 1 && (
              <button onClick={() => open(threads[(threads.indexOf(selected) + 1) % threads.length])}>
                Next ({threads.indexOf(selected) + 1}/{threads.length})
              </button>
            )}
            <button onClick={() => open(null)}>Close</button>
          </nav>
          <blockquote>{passage.quote}</blockquote>
          {active && missing.includes(active) && <p>Original passage could not be identified.</p>}
          {selected?.messages.map((m) => (
            <p key={m.id}>{m.body}</p>
          ))}
          {error && <p role="alert">{error}</p>}
          {!selected?.resolved && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void save();
              }}
            >
              <textarea
                aria-label={draft ? "Comment" : "Reply"}
                rows={4}
                value={text}
                onChange={(e) => setText(e.target.value)}
              />
              <button disabled={!writable || busy || !text.trim() || !query.data}>
                {draft ? "Add comment" : "Reply"}
              </button>
            </form>
          )}
          {selected && (
            <button
              disabled={!writable || busy || !!text.trim()}
              onClick={() => void save(!selected.resolved)}
            >
              {selected.resolved ? "Reopen" : "Resolve"}
            </button>
          )}
        </aside>
      )}
    </>,
    document.body,
  );
}

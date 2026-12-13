import "./workspace.css";
import { useEffectEvent, useEffect, useImperativeHandle, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useRenderQuery } from "../queries";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { idParams } from "../vaultId";
import { nativeReadingEnabled, requestReadingFocus } from "../keybindings/useReadingKeybindings";
import { hasReadingOverlay } from "../keybindings/readingContext";
import { prose, literalSpan, type Passage } from "./passage";
import { InlineEdit, replacement, type Replacement } from "./InlineEdit";
import { MarkdownView } from "./MarkdownView";
import { vaultOf } from "../vaultId";
import { NoteDesk } from "./NoteDesk";

interface Thread {
  id: string;
  passage: Passage;
  history?: Passage[];
  messages: { id: string; body: string; at: string }[];
  resolved: boolean;
}
interface Comments {
  revision: number;
  threads: Thread[];
}
export interface CommentControl {
  edit: (range: Range) => void;
  start: (range: Range) => void;
}
interface Props {
  id: string;
  etag: string;
  control: RefObject<CommentControl | null>;
  article: RefObject<HTMLElement | null>;
  writable: boolean;
  body: string;
  dirty?: boolean;
  embedded?: boolean;
}

function MessageBody({ body, id }: { body: string; id: string }) {
  const vault = vaultOf(id);
  const render = useRenderQuery(body, vault);
  return render.data?.sourceBody === body ? (
    <MarkdownView title="" showTitle={false} vault={vault} markdown={render.data.markdown} />
  ) : (
    <p>{body}</p>
  );
}

export function NoteWorkspace({ id, etag, control, article, writable, body, dirty, embedded }: Props) {
  const native = nativeReadingEnabled();
  const [editing, setEditing] = useState<Replacement | null>(null);
  const [reattach, setReattach] = useState<string | null>(null);
  const [overlaps, setOverlaps] = useState<Thread[]>([]);
  const pending = useRef<{ key: string; operation: string; revision: number } | null>(null);
  const draftBody = useRef<string | null>(null);
  const highlightName = embedded ? "track-desk-" + id.replace(/[^a-zA-Z0-9_-]/g, "_") : "track-comment";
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
  const root = () =>
    article.current?.querySelector<HTMLElement>(
      embedded ? ":scope > .markdown-view" : ".note-preview .markdown-view",
    );
  function open(thread: Thread | null, next: Passage | null = null) {
    if (busy || (text.trim() && !window.confirm("Discard the unsent comment?"))) return;
    if (!next) setReattach(null);
    setText("");
    setError("");
    setActive(thread?.id ?? null);
    setDraft(next);
    if (!thread && !next) requestAnimationFrame(() => requestReadingFocus());
  }
  const onHighlight = useEffectEvent((t: Thread) => open(t));
  useImperativeHandle(control, () => ({
    edit(range) {
      const target = replacement(range, body, etag);
      if (!target) {
        setError("Select a single literal text run. Use source editing for generated or ambiguous text.");
        return;
      }
      setEditing(target);
    },
    start(range) {
      const el = root();
      const p = el && prose(el).capture(range, etag);
      if (!p) {
        setError("Select continuous note text without embedded controls.");
        return;
      }
      const span = literalSpan(range, body);
      if (span) {
        const bytes = (end: number) => new TextEncoder().encode(body.slice(0, end)).length;
        p.start = bytes(span.start);
        p.end = bytes(span.end);
      }
      draftBody.current = body;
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
      const doc = prose(el, body);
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
      registry.set(highlightName, highlight);
    }
    function click(e: MouseEvent) {
      if (!window.getSelection()?.isCollapsed || (e.target as Element).closest("a,button")) return;
      const hits: Thread[] = [];
      for (const [r, t] of ranges) {
        if (
          [...r.getClientRects()].some(
            (b) => b.left <= e.clientX && b.right >= e.clientX && b.top <= e.clientY && b.bottom >= e.clientY,
          )
        ) {
          hits.push(t);
        }
      }
      if (hits.length) {
        setOverlaps(hits);
        onHighlight(hits[0]);
      }
    }
    update();
    const observer = new MutationObserver(update);
    observer.observe(a, { childList: true, subtree: true, characterData: true });
    a.addEventListener("click", click);
    return () => {
      observer.disconnect();
      a.removeEventListener("click", click);
      registry?.delete(highlightName);
    };
  }, [threads, draft, etag, body]);
  useEffect(() => {
    if (!passage) return;
    const el = root();
    if (el && !draft) {
      const r = prose(el, body).locate(passage, etag);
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
        native &&
        e.key === "c" &&
        !window.getSelection()?.isCollapsed &&
        !(e.target as Element)?.closest?.("input,textarea,[contenteditable]")
      ) {
        const action = article.current?.querySelector<HTMLButtonElement>("[data-comment-action]");
        if (action) {
          e.preventDefault();
          action.click();
          return;
        }
      }
      if (
        embedded ||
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
      if (draft && draftBody.current !== body)
        throw new Error("Note text changed. Select the passage again.");
      const change = {
        id: reattach ?? active ?? "",
        passage: draft ? { ...draft, etag } : null,
        body: resolved === undefined && !reattach ? text : "",
        resolved,
      };
      const key = JSON.stringify(change);
      if (pending.current?.key !== key)
        pending.current = { key, operation: crypto.randomUUID(), revision: query.data.revision };
      const result = await api<Comments>(url, {
        method: "POST",
        body: { ...change, revision: pending.current.revision, operation: pending.current.operation },
      });
      pending.current = null;
      client.setQueryData(["comments", id], result);
      if (draft) setActive(reattach ?? result.threads.at(-1)!.id);
      setReattach(null);
      setDraft(null);
      setText("");
      if (resolved) {
        setActive(null);
        requestAnimationFrame(() => requestReadingFocus());
      }
    } catch (e) {
      if ((e as { status?: number }).status === 409) pending.current = null;
      setError(e instanceof Error ? e.message : "Could not save comment");
      void query.refetch();
    } finally {
      setBusy(false);
    }
  }
  const content = (
    <>
      <style>{`::highlight(${highlightName}) { background-color: color-mix(in srgb, var(--comment-highlight) 47%, transparent); }`}</style>
      {editing && <InlineEdit id={id} target={editing} close={() => setEditing(null)} />}
      {reattach && !draft && (
        <button className="work-reattach" onClick={() => setReattach(null)}>
          Select new text and choose Add comment · Cancel
        </button>
      )}
      <nav className={embedded ? "work-inner" : "work-dock"} aria-label="Note workspace">
        {!embedded && (
          <>
            <button onClick={() => setView("list")}>{native ? "F · " : ""}Notes</button>
            <button onClick={() => setView("desk")}>{native ? "D · " : ""}Desk</button>
          </>
        )}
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
            <strong>
              {reattach ? "Reattach" : draft ? "Add comment" : selected?.resolved ? "Resolved" : "Comment"}
            </strong>
            {selected && threads && threads.length > 1 && (
              <button onClick={() => open(threads[(threads.indexOf(selected) + 1) % threads.length])}>
                Next ({threads.indexOf(selected) + 1}/{threads.length})
              </button>
            )}
            <button
              onClick={() => {
                setReattach(null);
                open(null);
              }}
            >
              Close
            </button>
          </nav>
          <blockquote>{passage.quote}</blockquote>
          {overlaps.length > 1 && selected && overlaps.some((t) => t.id === active) && (
            <nav>
              {overlaps.map((t, i) => (
                <button type="button" key={t.id} onClick={() => open(t)}>
                  Thread {i + 1}
                </button>
              ))}
            </nav>
          )}
          {dirty && <p>Save this note version to submit the comment.</p>}
          {selected && (
            <button
              type="button"
              disabled={busy || !!text}
              onClick={() => {
                open(null);
                setReattach(selected.id);
              }}
            >
              Reattach
            </button>
          )}
          {active && missing.includes(active) && <p>Original passage could not be identified.</p>}
          {selected?.history?.length ? (
            <details>
              <summary>Previous selections</summary>
              {selected.history.map((p, i) => (
                <blockquote key={i}>{p.quote}</blockquote>
              ))}
            </details>
          ) : null}
          {selected?.messages.map((m) => (
            <div className="thread-message" key={m.id}>
              <MessageBody body={m.body} id={id} />
            </div>
          ))}
          {error && <p role="alert">{error}</p>}
          {!selected?.resolved && (
            <div>
              {!reattach && (
                <textarea
                  aria-label={draft ? "Comment" : "Reply"}
                  rows={4}
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                />
              )}
              <button
                type="button"
                onClick={() => void save()}
                disabled={!writable || busy || (!reattach && !text.trim()) || !query.data}
              >
                {reattach ? "Reattach" : draft ? "Add comment" : "Reply"}
              </button>
            </div>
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
    </>
  );
  return embedded ? content : createPortal(content, document.body);
}

import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import { useDebouncedValue } from "../hooks/useDebouncedValue";
import { keys, step } from "../keys";
import { useSearchQuery } from "../queries";
import { useSearchState } from "../searchState";
import { highlightSearchText } from "../searchHighlight";
import { useVaultScope } from "../vaultScope";
import type { SearchResult } from "../types";
import { NoteFlagBadges } from "./noteShared";
import { FloatNoteButton } from "./preview/FloatNoteButton";
import { START_PAGE_ID } from "../runtime";

interface SearchPanelProps {
  // Called when a result is chosen (click or Enter), so a host like the sidebar popup can close itself.
  onNavigate?: () => void;
  autoFocus?: boolean;
}

function resultLocation(note: SearchResult, readingHash?: string) {
  const line = note.line;
  const hasLine = note.match === "body" && line !== undefined && Number.isSafeInteger(line) && line > 0;
  const hash = hasLine ? `L${line}` : undefined;
  return {
    to: "/notes/$noteId" as const,
    params: { noteId: String(note.note_id) },
    hash,
    // Repeating the jump should still let Back return to the previous passage.
    ...(hash && hash === readingHash ? { replace: true } : {}),
  };
}

export function SearchPanel({ onNavigate, autoFocus }: SearchPanelProps = {}) {
  const { query, setQuery } = useSearchState();
  const debouncedQuery = useDebouncedValue(query, 180);
  // With no query the home should stay empty rather than listing every note, so the search only runs
  // once something is typed.
  const trimmedQuery = debouncedQuery.trim();
  const hasQuery = trimmedQuery !== "";
  // A selected working vault narrows the search to that vault; the launch vault ("") keeps the
  // federated search across every served vault. The switcher already shows the scope, so the
  // panel itself stays silent about it.
  const { scope } = useVaultScope();
  const search = useSearchQuery(trimmedQuery, 100, scope, { enabled: hasQuery });
  const navigate = useNavigate();
  // A body hit can jump within the current note. Repeating the same jump reuses its history entry.
  const { pathname, hash } = useRouterState({ select: (state) => state.location });
  // Prerendered sites also serve each route with a trailing slash.
  const reading = pathname === "/" ? START_PAGE_ID : pathname.match(/^\/notes\/([^/]+)\/?$/)?.[1];
  const readingHash = (note: SearchResult) => note.note_id === reading ? hash : undefined;
  const results = hasQuery ? (search.data?.results ?? []) : [];
  // The server tags each hit with the search that found it; a body hit can carry no snippet (its
  // terms straddled lines), so the tag is the discriminator, not the snippet.
  const titleHits = results.filter((note) => note.match !== "body" && note.match !== "path");
  const bodyHits = results.filter((note) => note.match === "body");
  // A note the query named by its file rather than by anything it says. The published site never has
  // these — its bundle carries no source paths — so the group simply never appears there.
  const pathHits = results.filter((note) => note.match === "path");
  // Vaults the server could not read. Saying so is the point: otherwise a search that reached only
  // half the vaults looks exactly like one that found nothing in the other half.
  const unavailable = hasQuery ? (search.data?.unavailable ?? []) : [];
  const partial = hasQuery && (search.data?.read_state?.partial || search.data?.partial?.some((vault) => vault.read_state.partial));
  // Keyboard order is what the reader sees: titles, then full text, then the file name.
  const ordered = [...titleHits, ...bodyHits, ...pathHits];
  const [active, setActive] = useState(0);
  const listRef = useRef<HTMLDivElement>(null);

  // A new result set invalidates the old cursor, so start from the top rather than land somewhere
  // arbitrary. The top hit is the one Enter has always taken.
  useEffect(() => {
    setActive(ordered.length > 0 ? 0 : -1);
    // Reset per result set, not per render: the ids are what actually changed.
  }, [ordered.map((note) => note.note_id).join(",")]);

  // Keep the cursor in view when it walks past the edge of the scrolling list.
  useEffect(() => {
    if (active < 0) return;
    listRef.current?.querySelector<HTMLElement>(`[data-index="${active}"]`)?.scrollIntoView({ block: "nearest" });
  }, [active]);

  // Choosing a result ends the search, so the field goes back to empty and the host closes. The query
  // is shared state, so leaving it set kept the palette (and the home hero behind it) showing the last
  // search's hits — reopening search looked like it had never been used.
  function chooseResult() {
    setQuery("");
    onNavigate?.();
  }

  // A tag narrows the search in place: the engine reads "#tag" as a hierarchical tag filter (#a matches
  // a/b, never ab) beside the words already typed, so clicking one adds a term rather than starting over.
  function filterByTag(tag: string) {
    const term = `#${tag}`;
    const terms = query.split(/\s+/).filter(Boolean);
    if (terms.includes(term)) return;
    setQuery([...terms, term].join(" "));
  }

  function onKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (keys.next(event)) {
      event.preventDefault();
      setActive((index) => step(index, 1, ordered.length));
      return;
    }
    if (keys.prev(event)) {
      event.preventDefault();
      setActive((index) => step(index, -1, ordered.length));
      return;
    }
    if (keys.accept(event)) {
      const note = ordered[active];
      if (!note) return;
      event.preventDefault();
      void navigate(resultLocation(note, readingHash(note)));
      chooseResult();
    }
  }

  return (
    <section className="search-panel" aria-label="Search notes">
      <label className="searchbox">
        <span className="sr-only">Search notes</span>
        <input
          type="search"
          placeholder="Search notes"
          value={query}
          onChange={(event) => setQuery(event.currentTarget.value)}
          onKeyDown={onKeyDown}
          autoFocus={autoFocus}
          aria-activedescendant={active >= 0 && ordered[active] ? `search-result-${ordered[active].note_id}` : undefined}
        />
      </label>
      <div className="results" aria-live="polite" ref={listRef}>
        {hasQuery && search.isPending ? <p className="muted">Loading notes...</p> : null}
        {hasQuery && search.isError ? <p className="error">{search.error.message}</p> : null}
        {partial ? <p className="muted search-unavailable">Some files could not be checked. Results may include cached information and may be incomplete.</p> : null}
        {/* Title matches first, then full-text — the ordering the engine composed, kept visible.
            The captions only appear once there is a second group to tell apart, so an ordinary
            title-only search looks exactly as it always has. */}
        {bodyHits.length > 0 && titleHits.length > 0 ? <h3 className="results-group">Titles</h3> : null}
        {titleHits.map((note, index) => (
          <SearchResultItem
            key={note.note_id}
            note={note}
            index={index}
            active={index === active}
            query={trimmedQuery}
            readingHash={readingHash(note)}
            onNavigate={chooseResult}
            onFilterTag={filterByTag}
          />
        ))}
        {bodyHits.length > 0 ? (
          <>
            {titleHits.length > 0 ? <h3 className="results-group">Full text</h3> : null}
            {bodyHits.map((note, index) => (
              <SearchResultItem
                key={note.note_id}
                note={note}
                index={titleHits.length + index}
                active={titleHits.length + index === active}
                query={trimmedQuery}
                readingHash={readingHash(note)}
                onNavigate={chooseResult}
                onFilterTag={filterByTag}
              />
            ))}
          </>
        ) : null}
        {pathHits.length > 0 ? (
          <>
            {titleHits.length + bodyHits.length > 0 ? (
              <h3 className="results-group">File name</h3>
            ) : null}
            {pathHits.map((note, index) => (
              <SearchResultItem
                key={note.note_id}
                note={note}
                index={titleHits.length + bodyHits.length + index}
                active={titleHits.length + bodyHits.length + index === active}
                query={trimmedQuery}
                readingHash={readingHash(note)}
                onNavigate={chooseResult}
                onFilterTag={filterByTag}
              />
            ))}
          </>
        ) : null}
        {unavailable.map((vault) => (
          <p key={vault.name} className="muted search-unavailable">
            ⚠ vault “{vault.name}” could not be searched{vault.error ? `: ${vault.error}` : ""}
          </p>
        ))}
      </div>
    </section>
  );
}

interface SearchResultItemProps {
  note: SearchResult;
  index: number;
  active: boolean;
  query: string;
  // The open note carries its current fragment ("" for the top). Other notes can be floated.
  readingHash?: string;
  onNavigate?: () => void;
  onFilterTag: (tag: string) => void;
}

function SearchResultItem({ note, index, active, query, readingHash, onNavigate, onFilterTag }: SearchResultItemProps) {
  return (
    <>
      {/* The float button cannot sit inside the link it stands beside, so the row is the pair's
          container: the result opens the note, the button pops it into the floating layer instead —
          reading a hit without spending the search. */}
      <div className="result-row">
        <Link
          className={`result${active ? " is-active" : ""}`}
          id={`search-result-${note.note_id}`}
          data-index={index}
          {...resultLocation(note, readingHash)}
          onClick={() => onNavigate?.()}
        >
          <span className="result-title">
            {note.icon ? (
              <span className="note-icon" aria-hidden="true">
                {note.icon}
              </span>
            ) : null}
            <HighlightedSearchText text={note.title} query={query} />
            <NoteFlagBadges flags={note.flags} />
          </span>
          {note.snippet ? (
            <p className="result-snippet">
              <HighlightedSearchText text={note.snippet} query={query} />
            </p>
          ) : null}
        </Link>
        {readingHash !== undefined ? null : (
          <FloatNoteButton noteID={note.note_id} className="result-float" label={`Float ${note.title}`} />
        )}
      </div>
      {/* The tags narrow the search rather than open the note, so they are controls beside the result,
          not part of the link — which also keeps them out of an anchor they cannot legally sit in. */}
      {note.tags && note.tags.length > 0 ? (
        <div className="tag-list result-tags" aria-label={`${note.title} tags`}>
          {note.tags.map((tag) => (
            <button key={tag} type="button" onClick={() => onFilterTag(tag)} title={`Filter by #${tag}`}>
              <HighlightedSearchText text={`#${tag}`} query={query} />
            </button>
          ))}
        </div>
      ) : null}
    </>
  );
}

function HighlightedSearchText({ text, query }: { text: string; query: string }) {
  return highlightSearchText(text, query).map((part, index) =>
    part.highlighted ? (
      <mark className="search-highlight" key={index}>
        {part.text}
      </mark>
    ) : (
      part.text
    ),
  );
}

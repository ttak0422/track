import type { EditorView } from "@codemirror/view";
import { LiveMarkdown } from "./LiveMarkdown";
import { NoteWorkspace, type CommentControl } from "./NoteWorkspace";
import { TaskTimelinePanel } from "./TaskTimelinePanel";
import { ReadingPositionBoundary } from "./ReadingPositionBoundary";
import { RenderFailure, RetainedRecoveryNotices } from "./RenderFailure";
import { useBlocker, useNavigate } from "@tanstack/react-router";
import { FormEvent, useEffect, useMemo, useRef, useState } from "react";
import { DrawioEditorDialog } from "./DrawioEditorDialog";
import { replaceDrawioFence } from "./markdown/drawioEditing";
import type { DrawioFence } from "../types";
import { LineHint } from "./LineHint";
import { MarkdownView } from "./MarkdownView";
import { TaskBoardContext } from "./markdown/context";
import {
  LoadingIndicator,
  NoteAside,
  NoteBreadcrumbs,
  NoteProperties,
  NoteStamps,
  journalDateFromNote,
  useScrollToHash,
} from "./noteShared";
import { getFollowState, normalizeIDs } from "../api";
import { NoteMetaDialog } from "./NoteMetaDialog";
import { useNoteControls, type EditorMode } from "../noteControls";
import { markSeen, recordView, VIEW_TICK_SEC } from "../reading";
import {
  useDeleteNoteMutation,
  useNoteQuery,
  useRenderQuery,
  useSaveNoteMutation,
} from "../queries";
import { useTabs } from "./tabs/tabsStore";
import type { FollowState, NoteID } from "../types";
import { vaultOf } from "../vaultId";
import { unsavedChangesMessage, useNativeEditorState } from "../nativeNavigation";

interface NoteEditorProps {
  noteID: NoteID;
}

// NoteEditor is the live workspace's editable note view — read, edit (live/split), save, delete,
// follow. NoteReader renders it only when !__TRACK_STATIC__, so it and its editing dependencies are
// tree-shaken from the read-only static bundle (which uses NoteReaderStatic instead).
export function NoteEditor({ noteID }: NoteEditorProps) {
  // Poll so the note reflects edits made elsewhere; we still guard against
  // clobbering unsaved local edits below.
  const noteQuery = useNoteQuery(noteID, { live: true });
  const readOnly = noteQuery.isError || noteQuery.data?.note.read_only === true;
  const saveNote = useSaveNoteMutation(noteID);
  const deleteNote = useDeleteNoteMutation(noteID);
  const {
    setTitle: setTabTitle,
    setDirty: setTabDirty,
    close: closeTab,
    activeID,
  } = useTabs();
  const navigate = useNavigate();
  // For a journal, surface the notes worked on that day. The day comes from the journal id (yyyyMMdd).
  const journalDate = journalDateFromNote(noteQuery.data?.note);
  // Seed the editor body from the note if it is already in cache at mount (prerender/hydration, or a
  // warm query cache) so the very first render shows content instead of an empty preview waiting on the
  // adopt effect below. When the note is not cached yet (a cold live load) this is "" and the effect
  // adopts it once it arrives — unchanged behavior.
  const cachedNote = noteQuery.data?.note;
  const [body, setBody] = useState(() => cachedNote?.body ?? "");
  const [diagram, setDiagram] = useState<{ id: string; noteID: NoteID; source: string; fence: DrawioFence } | null>(null);
  // Updated during render so even a message arriving before effects cannot act
  // on a previous route or on a superseded draft.
  const currentDraft = useRef({ noteID, body, diagram });
  currentDraft.current = { noteID, body, diagram };
  // Mode and follow are drawn in the floating rail (NoteRailControls), so their state sits above both
  // views rather than here. setActions is how this note tells the rail what it can act on.
  const {
    mode: editorMode,
    setMode: setEditorMode,
    follow: followEnabled,
    setActions,
  } = useNoteControls();
  // Delete confirmation: the user must retype the title (GitHub-style) before the note can be removed.
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  // Page-metadata dialog (description / cover image for the published og: tags).
  const [metaOpen, setMetaOpen] = useState(false);
  const [deleteConfirmText, setDeleteConfirmText] = useState("");
  // Set just before the post-delete navigation so the unsaved-changes blocker does not fire on the way
  // out (the note no longer exists, so any pending edits are moot).
  const deletedRef = useRef(false);
  // The preview renders server-sanitized Markdown (action links flattened, wiki links kept) rather than
  // the raw body, so track-specific rules live only in the engine. The body is posted as you type.
  // Everything this body refers to lives in the note's own vault.
  const noteVault = vaultOf(noteID);
  const renderQuery = useRenderQuery(body, noteVault, 200);
  // The note/body/etag last adopted from disk. Edits are "dirty" relative to this, and
  // saves use this etag so a background reload cannot mask a conflicting change. noteID is
  // tracked so switching notes always reloads, even with unsaved edits to the previous note.
  // Initialized to match the seeded body so a cache-warm first render is not falsely "dirty".
  const loadedRef = useRef({
    noteID,
    body: cachedNote?.body ?? "",
    etag: cachedNote?.etag ?? "",
    verified: !!cachedNote && cachedNote.read_only !== true,
  });
  // The task controls' writable data, updated on the same adopt as the body. See TaskBoardData:
  // the ref keeps a disk refresh from re-rendering the controls (and closing their pickers).
  const tasksRef = useRef({
    tasks: cachedNote?.tasks ?? { items: [] },
    etag: cachedNote?.etag ?? "",
  });
  const noteIDRef = useRef(noteID);
  const editorModeRef = useRef(editorMode);
  const pendingFollowRef = useRef<FollowState | null>(null);
  const comments = useRef<CommentControl>(null);
  const articleRef = useRef<HTMLElement>(null);
  const previewRef = useRef<HTMLElement>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const liveEditor = useRef<EditorView>(null);
  useNativeEditorState({
    liveEditor,
    body,
    textarea: textareaRef,
    savedBody: () => loadedRef.current.body,
    pending: saveNote.isPending,
    auxiliaryDirty: diagram !== null,
    isDeleted: () => deletedRef.current,
  });

  useEffect(() => {
    noteIDRef.current = noteID;
  }, [noteID]);

  // Reading time accrues while the note is open, so the workspace can tell "read here" from
  // "never opened" (NEW) and mark short reports read after a real look. One coarse interval per
  // open note (VIEW_TICK_SEC, so no timer storm), paused while the document is hidden, and the
  // tail is flushed when the note changes or the view unmounts. The body is read through a ref so
  // keystrokes do not restart the timer.
  const readBodyRef = useRef(body);
  useEffect(() => {
    readBodyRef.current = body;
  }, [body]);

  useEffect(() => {
    if (noteQuery.isPending || readOnly || !noteQuery.data?.note) return;
    markSeen(noteID);
    let last = Date.now();
    const flush = () => {
      const now = Date.now();
      if (!document.hidden) recordView(noteID, (now - last) / 1000, readBodyRef.current);
      last = now;
    };
    const timer = window.setInterval(flush, VIEW_TICK_SEC * 1000);
    const onVisibility = () => {
      if (!document.hidden) flush();
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisibility);
      flush();
    };
  }, [noteID, noteQuery.isPending, readOnly, !!noteQuery.data?.note]);

  useEffect(() => {
    editorModeRef.current = editorMode;
  }, [editorMode]);

  // What the rail's note group acts on. Registered once — this view is not remounted when the route
  // moves to another note — and read through refs, so neither a keystroke nor a new mutation object
  // re-registers anything. Cleared on unmount, which is what makes the group disappear when the
  // reader leaves the note behind.
  const railBodyRef = useRef(body);
  const railMetaRef = useRef(() => {});
  const railDeleteRef = useRef(() => {});
  useEffect(() => {
    railBodyRef.current = body;
    railMetaRef.current = () => setMetaOpen(true);
    railDeleteRef.current = () => {
      setDeleteConfirmText("");
      deleteNote.reset();
      setConfirmDeleteOpen(true);
    };
  });

  useEffect(() => {
    if (!noteQuery.data?.note) { setActions(null); return; }
    setActions({
      readOnly,
      getBody: () => railBodyRef.current,
      onMeta: () => railMetaRef.current(),
      onDelete: () => railDeleteRef.current(),
    });
    return () => setActions(null);
  }, [setActions,readOnly,!!noteQuery.data?.note]);

  useEffect(() => {
    const incoming = noteQuery.data?.note;
    if (!incoming) return;
    // Adopt the incoming note when switching to a different note (discarding any unsaved edits to
    // the previous one — otherwise the dirty guard below would block the switch entirely), or when
    // the current note changed on disk and the user has no unsaved edits.
    const switchedNote = noteID !== loadedRef.current.noteID;
    const discardedUnsavedEdit =
      switchedNote && body !== loadedRef.current.body;
    if (switchedNote || (body === loadedRef.current.body && !diagram &&
        !(incoming.read_only === true && loadedRef.current.verified))) {
      if (switchedNote) setDiagram(null);
      loadedRef.current = { noteID, body: incoming.body, etag: incoming.etag, verified: incoming.read_only !== true };
      tasksRef.current = { tasks: incoming.tasks ?? { items: [] }, etag: incoming.etag };
      setBody(incoming.body);
      if (discardedUnsavedEdit) {
        setEditorMode("preview");
      }
    }
  }, [noteID, noteQuery.data?.note.etag, noteQuery.data?.note.read_only, diagram]);

  const dirty = body !== loadedRef.current.body;
  // Keep a successful sanitized rendering of this exact source during a failed
  // background refresh. Never retain a placeholder from another body or route.
  const retainPreview = renderQuery.data?.sourceBody === body && renderQuery.data?.markdown !== undefined && loadedRef.current.noteID === noteID && !renderQuery.isPlaceholderData;
  const currentRender = renderQuery.data?.sourceBody === body && loadedRef.current.noteID === noteID && !renderQuery.isError && !renderQuery.isPlaceholderData;
  const protectedDraft = dirty || diagram !== null;
  // Memoized so a disk refresh (which swaps only tasksRef.current) does not re-render the controls:
  // the value identity is what the consumers re-render on, and noteID is the only part of it that
  // changes their rendered output (the inert/read-only blanking while the buffer is dirty).
  const taskBoardValue = useMemo(
    () => ({ noteID: dirty || readOnly || !currentRender ? "" : noteID, tasksRef }),
    [dirty, readOnly, currentRender, noteID, tasksRef],
  );

  useBlocker({
    shouldBlockFn: ({ current, next }) => {
      if (deletedRef.current || current.pathname === next.pathname ||
          !(window.__trackNativeEditorState?.() ?? dirty))
        return false;
      return !window.confirm(unsavedChangesMessage);
    },
    enableBeforeUnload: () => protectedDraft && !deletedRef.current,
  });

  // The tab bar owns the note's title and unsaved-edit indicator (the reader no longer renders its own
  // header), so keep its tab in sync. Only the active note can be dirty, so dirtiness is a single id.
  const noteTitle = noteQuery.data?.note.title;
  useEffect(() => {
    if (noteTitle) setTabTitle(noteID, noteTitle);
  }, [noteID, noteTitle, setTabTitle]);

  useEffect(() => {
    setTabDirty(protectedDraft ? noteID : null);
  }, [protectedDraft, noteID, setTabDirty]);

  // Leaving the reader entirely (home/graph) drops the dirty marker; a closed tab discards its edits.
  useEffect(() => () => setTabDirty(null), [setTabDirty]);

  // A [[Note#^block]] link arrives with the block's element id as the URL hash; scroll the preview
  // to it once the rendered body is in the DOM.
  useScrollToHash(
    !noteQuery.isPending && renderQuery.data?.markdown !== undefined,
  );

  useEffect(() => {
    if (!followEnabled || typeof EventSource === "undefined") return;
    let closed = false;

    getFollowState()
      .then((response) => {
        if (!closed && response.active && response.state) {
          applyFollowState(response.state);
        }
      })
      .catch(() => {
        // Follow is best-effort: the button can stay active while the Neovim side has not published yet.
      });

    const source = new EventSource("/api/events");
    source.addEventListener("follow", (event) => {
      try {
        // Normalize like a fetched response: the event carries (vault, note_id), and a raw parse
        // would leave a bare id that resolves against the launch vault.
        applyFollowState(normalizeIDs(JSON.parse(event.data)) as FollowState);
      } catch {
        // Ignore malformed events from an older or interrupted server.
      }
    });
    return () => {
      closed = true;
      source.close();
    };
  }, [followEnabled]);

  useEffect(() => {
    if (!followEnabled || noteQuery.isPending) return;
    const state = pendingFollowRef.current;
    if (state && state.note_id === noteID) {
      window.requestAnimationFrame(() => scrollToFollowState(state));
    }
  }, [
    body,
    editorMode,
    followEnabled,
    noteID,
    noteQuery.isPending,
    renderQuery.data?.markdown,
  ]);

  function applyFollowState(state: FollowState) {
    pendingFollowRef.current = state;
    if (state.note_id !== noteIDRef.current) {
      void navigate({
        to: "/notes/$noteId",
        params: { noteId: String(state.note_id) },
      });
      return;
    }
    window.requestAnimationFrame(() => scrollToFollowState(state));
  }

  function scrollToFollowState(state: FollowState) {
    const target = followScrollTarget();
    if (!target) return;
    const maxScroll = target.scrollHeight - target.clientHeight;
    if (maxScroll <= 0) return;
    const sourceTop = Math.max(1, state.top_line || state.line || 1);
    const sourceLines = Math.max(sourceTop, state.line_count || 1);
    const ratio = sourceLines <= 1 ? 0 : (sourceTop - 1) / (sourceLines - 1);
    target.scrollTo({ top: maxScroll * ratio });
  }

  function followScrollTarget(): HTMLElement | null {
    if (editorModeRef.current === "edit") {
      return liveEditor.current?.scrollDOM ?? null;
    }
    const preview = previewRef.current;
    if (!preview) return null;
    if (preview.scrollHeight > preview.clientHeight) {
      return preview;
    }
    return preview.closest<HTMLElement>(".reader");
  }

  function revealTextareaCaret(textarea: HTMLTextAreaElement) {
    window.requestAnimationFrame(() => {
      const position = textarea.selectionStart ?? 0;
      const line = textarea.value.slice(0, position).split("\n").length;
      const styles = window.getComputedStyle(textarea);
      const lineHeight = Number.parseFloat(styles.lineHeight) || 22;
      const paddingTop = Number.parseFloat(styles.paddingTop) || 0;
      const caretTop = paddingTop + (line - 1) * lineHeight;
      const visibleTop = textarea.scrollTop;
      const visibleBottom = visibleTop + textarea.clientHeight - lineHeight;
      if (caretTop < visibleTop) {
        textarea.scrollTop = Math.max(0, caretTop - lineHeight);
      } else if (caretTop > visibleBottom) {
        textarea.scrollTop = caretTop - textarea.clientHeight + lineHeight * 2;
      }
    });
  }

  const loadError = noteQuery.isError ? (
    <div className="note-error" role="alert">
      <p className="error">{noteQuery.error.message}</p>
      {noteQuery.data ? (
        <p className="muted">Could not refresh this note. Showing the last loaded version; unsaved edits are kept.</p>
      ) : null}
      <button type="button" className="note-recovery-action" disabled={noteQuery.isFetching}
        onClick={() => { void noteQuery.refetch({ cancelRefetch: false }); }}>
        {noteQuery.isFetching ? "Retrying…" : "Retry"}
      </button>
    </div>
  ) : null;

  if (!noteQuery.data) {
    // A failed first load has no content to retain. The live home note is not a tab, so closing its
    // id would do nothing; leave it for the empty workspace instead, keeping navigation guards.
    return (
      <div>
        {noteQuery.isPending ? <LoadingIndicator label="Loading note" /> : loadError}
        <button type="button" className="note-recovery-action" onClick={() => {
          if (activeID === noteID) closeTab(noteID);
          else void navigate({ to: "/empty" });
        }}>
          {activeID === noteID ? "Close tab" : "Go to workspace"}
        </button>
      </div>
    );
  }

  const data = noteQuery.data;
  const note = data.note;
  const changedOnDisk = note.etag !== loadedRef.current.etag;
  const tags = note.tags ?? [];

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!dirty || readOnly || saveNote.isPending || diagram) return;
    try {
      const response = await saveNote.mutateAsync({
        body,
        etag: loadedRef.current.etag,
      });
      loadedRef.current = { noteID, body, etag: response.etag, verified: true };
    } catch {
      // Conflict/errors surface via saveNote.isError below.
    }
  }

  const deleteConfirmed = deleteConfirmText.trim() === note.title.trim();

  async function confirmDelete() {
    if (!deleteConfirmed || readOnly || deleteNote.isPending) return;
    try {
      await deleteNote.mutateAsync();
      // Skip the unsaved-changes guard, drop the dirty marker, then close this note's tab — which moves
      // to a neighbouring tab (or home when none remain).
      deletedRef.current = true;
      setTabDirty(null);
      closeTab(noteID);
    } catch {
      // Errors surface via deleteNote.isError in the dialog.
    }
  }

  return (
    <ReadingPositionBoundary root={articleRef} scope={`${noteID}:${editorMode}`} revision={JSON.stringify([noteQuery.isError, noteQuery.error?.message, noteQuery.isError && noteQuery.isFetching, data.read_state?.partial, readOnly, renderQuery.isError, renderQuery.isError && renderQuery.isFetching])}>
    <article ref={articleRef}
      className={`note-reader${editorMode === "split" ? " note-reader-split" : ""}`}
    >

      {editorMode !== "edit" && note.copy_path && (
        <NoteWorkspace key={noteID} control={comments} article={articleRef} id={noteID}
          body={body} etag={note.etag} dirty={dirty} writable={currentRender && !readOnly && !dirty && !changedOnDisk} />
      )}
      {diagram && diagram.noteID === noteID ? (
        <DrawioEditorDialog key={diagram.id} xml={diagram.fence.xml}
          onClose={() => {
            if (currentDraft.current.diagram?.id !== diagram.id) return;
            currentDraft.current = { ...currentDraft.current, diagram: null };
            setDiagram(null);
          }}
          onApply={(xml) => {
            const current = currentDraft.current;
            if (current.noteID !== diagram.noteID || current.diagram?.id !== diagram.id) return false;
            const next = replaceDrawioFence(current.body, diagram.source, diagram.fence, xml);
            if (next === null) return false;
            currentDraft.current = { noteID, body: next, diagram: null };
            setBody(next);
            setDiagram(null);
            setEditorMode("split");
            return true;
          }} />
      ) : null}
      {metaOpen ? (
        <NoteMetaDialog noteID={noteID} onClose={() => setMetaOpen(false)} />
      ) : null}

      {confirmDeleteOpen ? (
        <div
          className="modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-labelledby="delete-note-title"
          onClick={() => setConfirmDeleteOpen(false)}
        >
          {/* Stop backdrop clicks inside the card from dismissing the dialog. */}
          <div
            className="modal-card"
            onClick={(event) => event.stopPropagation()}
          >
            <h3 id="delete-note-title">Delete note</h3>
            <p>
              This permanently deletes <strong>{note.title}</strong> and cannot
              be undone.
            </p>
            <label className="modal-field">
              <span className="muted">Type the note title to confirm:</span>
              <input
                className="modal-input"
                value={deleteConfirmText}
                /* eslint-disable-next-line jsx-a11y/no-autofocus */
                autoFocus
                onChange={(event) =>
                  setDeleteConfirmText(event.currentTarget.value)
                }
                onKeyDown={(event) => {
                  if (event.key === "Enter" && deleteConfirmed)
                    void confirmDelete();
                  if (event.key === "Escape") setConfirmDeleteOpen(false);
                }}
              />
            </label>
            {deleteNote.isError ? (
              <p className="error">{deleteNote.error.message}</p>
            ) : null}
            <div className="modal-actions">
              <button type="button" onClick={() => setConfirmDeleteOpen(false)}>
                Cancel
              </button>
              <button
                type="button"
                className="danger-button"
                disabled={!deleteConfirmed || readOnly || deleteNote.isPending}
                onClick={confirmDelete}
              >
                {deleteNote.isPending ? "Deleting..." : "Delete note"}
              </button>
            </div>
          </div>
        </div>
      ) : null}
      {/* Same shape as the static reader: the rail rules dock .note-aside from inside .note-layout. */}
      <div className="note-layout">
        <div className="note-main">
          {loadError || (editorMode !== "edit" && renderQuery.isError && retainPreview) ? (
            <RetainedRecoveryNotices>
              {loadError}
              {editorMode !== "edit" && renderQuery.isError && retainPreview ? (
                <RenderFailure retained source={body} retry={() => { void renderQuery.refetch(); }} retrying={renderQuery.isFetching} />
              ) : null}
            </RetainedRecoveryNotices>
          ) : null}
          <NoteBreadcrumbs trail={data.trail ?? []} />
          {/* Properties are read-only here: sidecar values are edited via `track meta --set`, inline
            fields by editing the body itself. */}
          <NoteProperties
            props={data.note.props ?? []}
            created={data.note.created}
            updated={data.note.updated}
          />

          <form className="note-editor" onSubmit={submit}>
            {data.read_state?.partial ? <p className="muted">Some information is unavailable or cached. Results may be incomplete.</p> : null}
            {data.note.read_only ? <div>
              <p className="muted">Reading remains available. Editing is disabled until the index recovers.</p>
              <button type="button" className="note-recovery-action" disabled={noteQuery.isFetching}
                onClick={() => { void noteQuery.refetch({ cancelRefetch: false }); }}>Retry note</button>
            </div> : null}
            <div className={`editor-grid editor-grid-${editorMode}`}>
              {editorMode !== "preview" ? (
                <div className="note-surface note-source">
                  <NoteStamps flags={note.flags} />
                  {editorMode === "edit" ? (
                    <LiveMarkdown key={noteID} body={body} onChange={setBody} readOnly={readOnly} editor={liveEditor} />
                  ) : (
                    <textarea
                      aria-label="Note body"
                      ref={textareaRef}
                      value={body}
                      readOnly={readOnly}
                      onChange={(event) => {
                        setBody(event.currentTarget.value);
                        revealTextareaCaret(event.currentTarget);
                      }}
                      onClick={(event) => revealTextareaCaret(event.currentTarget)}
                      onKeyUp={(event) => revealTextareaCaret(event.currentTarget)}
                      onSelect={(event) => revealTextareaCaret(event.currentTarget)}
                    />
                  )}
                </div>
              ) : null}
              {editorMode !== "edit" ? (
                <section
                  className="note-preview"
                  ref={previewRef}
                  aria-label="Rendered note preview"
                >
                  <div className="note-surface">
                    <NoteStamps flags={note.flags} />
                    {/* The rough source-line marker is a reading aid, so it rides the reading mode
                      alone — split keeps its editing surface marker-free. */}
                    {editorMode === "preview" ? <LineHint /> : null}
                    {/* A non-empty body with no render yet is still loading — show a spinner rather than let
                      MarkdownView flash "Empty note." for a body that is not actually empty. */}
                    {renderQuery.isError && !retainPreview ? <RenderFailure source={body} retry={() => { void renderQuery.refetch(); }} retrying={renderQuery.isFetching} /> : body.trim() !== "" &&
                    renderQuery.data?.markdown === undefined ? (
                      <LoadingIndicator label="Loading note" />
                    ) : (
                      // The board reads the saved note's tasks (line numbers must match the file on disk
                      // for the state-set API), not the live textarea buffer. While the buffer is dirty
                      // the two disagree, so the controls go inert rather than write to a stale line.
                      //
                      // A note changed on disk is not the same situation: the tasks/etag stay on the
                      // adopted state (tasksRef) until the body catches up in the same tick, so a sync
                      // landing re-renders nothing the controls care about — an open native picker
                      // survives it.
                      <TaskBoardContext.Provider value={taskBoardValue}>
                        <MarkdownView
                          markdown={renderQuery.data?.markdown ?? ""}
                          title={note.title}
                          noteId={noteID}
                          kind={note.file_kind}
                          vault={noteVault}
                          includes={renderQuery.data?.includes}
                          copyPath={note.copy_path}
                          onEditText={currentRender && !readOnly && !dirty && !changedOnDisk ? range=>comments.current?.edit(range):undefined}
                          onComment={currentRender && !readOnly && !changedOnDisk
                            ? range => comments.current?.start(range) : undefined}
                          drawioEditing={currentRender && !readOnly && !saveNote.isPending ? {
                            fences: renderQuery.data?.drawio_fences ?? [],
                            open: (fence) => setDiagram({ id: crypto.randomUUID(), noteID, source: body, fence }),
                          } : null}
                        />
                      </TaskBoardContext.Provider>
                    )}
                  </div>
                </section>
              ) : null}
            </div>
            {editorMode !== "preview" ? (
              <div className="editor-actions">
                {dirty && changedOnDisk ? (
                  <p className="error">
                    This note changed on disk while you were editing.
                  </p>
                ) : null}
                {saveNote.isError ? (
                  <p className="error">{saveNote.error.message}</p>
                ) : null}
                {saveNote.isSuccess && !dirty ? (
                  <p className="muted">Saved.</p>
                ) : null}
                <button
                  className="primary-button"
                  type="submit"
                  disabled={!dirty || readOnly || saveNote.isPending || diagram !== null}
                >
                  {saveNote.isPending ? "Saving..." : "Save"}
                </button>
              </div>
            ) : null}
          </form>
          <TaskTimelinePanel key={noteID} noteID={noteID} />
        </div>

        <NoteAside
          tags={tags}
          markdown={renderQuery.data?.markdown ?? ""}
          backlinks={data.backlinks}
          external={data.external}
          unavailable={data.unavailable}
          childNotes={data.children ?? []}
          noteID={noteID}
          journalDate={journalDate}
        />
      </div>
    </article>
    </ReadingPositionBoundary>
  );
}

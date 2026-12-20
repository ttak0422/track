import { MarkdownView } from "./MarkdownView";
import { LineHint } from "./LineHint";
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
import { useNoteQuery, useSiteQuery } from "../queries";
import { APIError } from "../api";
import { Link } from "@tanstack/react-router";
import { useTabs } from "./tabs/tabsStore";
import { useEffect } from "react";
import type { NoteID } from "../types";
import { ShareActions } from "./ShareActions";

// Local and published pages share a single read-only view.
export function NoteReaderStatic({ noteID }: { noteID: NoteID }) {
  const noteQuery = useNoteQuery(noteID);
  const siteQuery = useSiteQuery();
  const { setTitle: setTabTitle, forgetMissing } = useTabs();
  const note = noteQuery.data?.note;
  const missing = noteQuery.error instanceof APIError && noteQuery.error.status === 404;
  useEffect(() => {
    if (missing) forgetMissing(noteID);
  }, [missing, noteID, forgetMissing]);

  // Keep the tab strip's label in sync once the note resolves.
  const noteTitle = note?.title;
  useEffect(() => {
    if (noteTitle) setTabTitle(noteID, noteTitle);
  }, [noteID, noteTitle, setTabTitle]);

  // A [[Note#^block]] link arrives with the block's element id as the URL hash; scroll to it once
  // the body has rendered.
  useScrollToHash(!!note);

  if (noteQuery.isPending) {
    return <LoadingIndicator label="Loading note" />;
  }
  if (noteQuery.isError) {
    return (
      <p className="error" role="alert">
        {noteQuery.error.message} {missing && <Link to="/" replace>Return to the start page</Link>}
      </p>
    );
  }

  const data = noteQuery.data;
  const body = data.note.body;
  const journalDate = journalDateFromNote(data.note);

  return (
    <article className="note-reader">
      <div className="note-layout">
        <div className="note-main">
          <NoteBreadcrumbs trail={data.trail ?? []} />
          <NoteProperties props={data.note.props ?? []} created={data.note.created} updated={data.note.updated} />

          <section className="note-preview" aria-label="Rendered note">
            <div className="note-surface">
              <NoteStamps flags={data.note.flags} />
              {/* The published site reads only, so the rough source-line marker is always live. */}
              <LineHint />
              <TaskBoardContext.Provider value={data.note.tasks}>
                <MarkdownView
                  markdown={body}
                  title={data.note.title}
                  noteId={noteID}
                  kind={data.note.file_kind}
                  includes={data.note.includes}
                  copyPath={data.note.copy_path}
                />
              </TaskBoardContext.Provider>
            </div>
          </section>

          {/* At the end of the note it belongs to, not stuck to the foot of the window: a bar that
              never leaves covers a line of the note for the whole read, and on a phone it stacked
              on top of the dock. Here it closes the note column, so it is the last thing before the
              aside's own sections. */}
          {siteQuery.data?.share ? (
            <ShareActions noteID={noteID} title={data.note.title} baseURL={siteQuery.data.base_url} />
          ) : null}
        </div>

        <NoteAside
          tags={data.note.tags ?? []}
          markdown={body}
          backlinks={data.backlinks}
          childNotes={data.children ?? []}
          noteID={noteID}
          journalDate={journalDate}
        />
      </div>
    </article>
  );
}

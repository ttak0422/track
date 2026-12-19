import { useNavigate } from "@tanstack/react-router";
import type { NoteID } from "../../types";
import { useNoteQuery } from "../../queries";
import { vaultOf } from "../../vaultId";
import { MarkdownView } from "../MarkdownView";
import { LoadingIndicator } from "../noteShared";
import { FloatingWindow, type FloatingWindowControls } from "./FloatingWindow";

interface NoteWindowProps extends FloatingWindowControls {
  noteID: NoteID;
}

// NoteWindow frames a note's body in a FloatingWindow, used both for the inline hover preview and for a
// pinned window in the floating layer. It re-fetches by id, so a pinned window survives its link.
export function NoteWindow({ noteID, ...controls }: NoteWindowProps) {
  const navigate = useNavigate();
  const note = useNoteQuery(noteID);
  const vault = vaultOf(noteID);
  const body = note.data?.note.body ?? "";
  const title = note.data?.note.title ?? "Preview";
  return (
    <FloatingWindow
      readingScope={noteID}
      readingRevision={JSON.stringify([note.isError, note.error?.message])}
      title={title}
      copyTitle={note.data?.note.title}
      {...controls}
      onJump={() => navigate({ to: "/notes/$noteId", params: { noteId: String(noteID) } })}
    >
      {note.isPending ? <LoadingIndicator label="Loading note" /> : null}
      {note.isError ? (
        <p role="alert" className="error">
          {note.error.message}
        </p>
      ) : null}
      {note.data ? (
        <MarkdownView
          markdown={body}
          title={note.data.note.title}
          showTitle={false}
          kind={note.data.note.file_kind}
          vault={vault}
          includes={note.data.note.includes}
          copyPath={note.data.note.copy_path}
        />
      ) : null}
    </FloatingWindow>
  );
}

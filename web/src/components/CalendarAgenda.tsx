import { Link } from "@tanstack/react-router";
import type { NoteID, NoteRef } from "../types";

export function DayNotes({ notes }: { notes: readonly NoteRef[] }) {
  if (notes.length === 0) return <p className="muted">No notes were worked on this day.</p>;
  return (
    <div className="backlink-list day-list">
      {notes.map((note) => (
        <Link className="backlink" key={note.note_id} to="/notes/$noteId" params={{ noteId: note.note_id }}>
          {note.title}
        </Link>
      ))}
    </div>
  );
}

interface CalendarAgendaProps {
  days: string[];
  today: string;
  notesByDay: ReadonlyMap<string, readonly NoteRef[]>;
  journals: ReadonlyMap<string, NoteID>;
}

export function CalendarAgenda({ days, today, notesByDay, journals }: CalendarAgendaProps) {
  return (
    <div className="calendar-agenda">
      {days.map((date) => {
        const notes = notesByDay.get(date) ?? [];
        const journal = journals.get(date.replaceAll("-", ""));
        return (
          <section key={date} aria-label={`Notes on ${date}`}>
            {days.length > 1 ? (
              <header className="activity-header">
                <h2>
                  {/* Only days with published activity have a generated day page. */}
                  {notes.length > 0 ? <Link to="/day/$date" params={{ date }}>{date}</Link> : date}
                  {date === today ? " · Today" : ""}
                </h2>
              </header>
            ) : null}
            {journal ? (
              <Link className="backlink" to="/notes/$noteId" params={{ noteId: journal }}>
                Journal
              </Link>
            ) : null}
            <DayNotes notes={notes} />
          </section>
        );
      })}
    </div>
  );
}

import { Link, useNavigate } from "@tanstack/react-router";
import { useAgendaQuery, useResolveQuery } from "../queries";
import { shiftCivilDay, isCalendarDay } from "../calendarDates";
import { CalendarDisplaySettings } from "./CalendarDisplaySettings";
import { DayNotes } from "./CalendarAgenda";

export function DayView({ date }: { date: string }) {
  const valid = isCalendarDay(date);
  const agendaQuery = useAgendaQuery(date, "", { enabled: valid });
  // Journal titles are the day's yyyyMMdd, so resolving that term finds the published journal.
  const journalQuery = useResolveQuery(valid ? date.replaceAll("-", "") : "");
  const navigate = useNavigate();

  if (!valid) {
    return <p className="error">Invalid date: {date}</p>;
  }

  const journal = journalQuery.data?.found && journalQuery.data.note.file_kind === "journal"
    ? journalQuery.data.note
    : undefined;

  return (
    <div className="day-view" aria-label={`Notes on ${date}`}>
      <header className="day-head">
        <h1 className="day-title">{date}</h1>
        <div className="calendar-nav">
          <button type="button" onClick={() => navigate({ to: "/day/$date", params: { date: shiftCivilDay(date, -1) } })}>
            Previous day
          </button>
          <button type="button" onClick={() => navigate({ to: "/day/$date", params: { date: shiftCivilDay(date, 1) } })}>
            Next day
          </button>
          {journal ? (
            <Link to="/notes/$noteId" params={{ noteId: String(journal.note_id) }} title="Open this day's journal">
              Journal
            </Link>
          ) : null}
        </div>
      </header>
      <CalendarDisplaySettings />
      {agendaQuery.isPending ? <p className="muted">Loading...</p> : null}
      {agendaQuery.isError ? <p className="error">{agendaQuery.error.message}</p> : null}
      {agendaQuery.data ? <DayNotes notes={agendaQuery.data.notes} /> : null}
    </div>
  );
}

import { fireEvent, render, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CalendarPreferencesProvider } from "../calendarPreferences";
import { CalendarFullView } from "./CalendarFullView";
const runtime = vi.hoisted(() => ({ static: false }));
vi.mock("../runtime", () => ({ get STATIC_MODE() { return runtime.static; } }));

// The calendar derives everything from the notes list's activity days. Journals carry no days (the
// engine excludes them); the month summary journal only feeds the title link.
const loadedNotes = {
  isPending: false,
  isError: false,
  error: null as Error | null,
  data: {
    notes: [
      { note_id: "a", file_kind: "note", title: "Alpha", days: ["2026-07-03", "2026-07-15"] },
      { note_id: "b", file_kind: "note", title: "Beta", days: ["2026-07-03"] },
      { note_id: "c", file_kind: "note", title: "Gamma", days: ["2026-07-03"] },
      { note_id: "d", file_kind: "note", title: "Delta", days: ["2026-07-03"] },
      { note_id: "m7", file_kind: "journal", title: "202607" },
    ],
  } as { notes: unknown[] } | undefined,
};

const notesQuery = vi.hoisted(() => ({ current: {} as Record<string, unknown> }));

vi.mock("../queries", () => ({
  useNotesQuery: () => notesQuery.current,
}));

// Link renders as a plain anchor carrying the resolved route path, so hrefs are assertable without a
// router context.
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    params,
    children,
    ...rest
  }: {
    to: string;
    params?: Record<string, string>;
    children: React.ReactNode;
  } & Record<string, unknown>) => (
    <a href={to.replace(/\$(\w+)/g, (_, key: string) => params?.[key] ?? "")} {...rest}>
      {children}
    </a>
  ),
}));

describe("CalendarFullView", () => {
  beforeEach(() => {
    runtime.static = false;
    notesQuery.current = { ...loadedNotes };
    vi.useFakeTimers();
    // A Sunday mid-month, so leading blanks and the today marker are both exercised.
    vi.setSystemTime(new Date(2026, 6, 5));
  });
  afterEach(() => vi.useRealTimers());

  it("renders the current month with active days linking to their day page", () => {
    const { container, getByText } = render(<CalendarFullView />);

    expect(getByText("2026 / 07")).toBeTruthy();
    // July 2026 starts on a Wednesday: three leading blanks, then 31 day cells.
    expect(container.querySelectorAll(".calendar-day-blank")).toHaveLength(3);
    expect(container.querySelectorAll(".calendar-day:not(.calendar-day-blank)")).toHaveLength(31);

    const links = [...container.querySelectorAll("a.calendar-day")];
    expect(links.map((a) => a.getAttribute("href"))).toEqual(["/day/2026-07-03", "/day/2026-07-15"]);
  });

  it("lists the top notes in a cell and collapses the rest into a count", () => {
    const { container } = render(<CalendarFullView />);

    const busy = container.querySelector('a[href="/day/2026-07-03"]')!;
    const titles = [...busy.querySelectorAll(".calendar-day-note")].map((n) => n.textContent);
    // Four notes on the 3rd: three titles shown, the fourth collapsed into "+1".
    expect(titles).toEqual(["Alpha", "Beta", "Gamma"]);
    expect(busy.querySelector(".calendar-day-more")?.textContent).toBe("+1");

    const light = container.querySelector('a[href="/day/2026-07-15"]')!;
    expect([...light.querySelectorAll(".calendar-day-note")].map((n) => n.textContent)).toEqual(["Alpha"]);
    expect(light.querySelector(".calendar-day-more")).toBeNull();
  });

  it("marks today and links the month title to the month journal", () => {
    const { container } = render(<CalendarFullView />);

    expect(container.querySelector('[aria-current="date"] .calendar-day-number')?.textContent).toBe("5");
    expect(container.querySelector("a.calendar-title")?.getAttribute("href")).toBe("/notes/m7");
  });

  it("navigates months and comes back with Today", () => {
    const { container, getByText, getByLabelText, queryByText } = render(<CalendarFullView />);

    fireEvent.click(getByLabelText("Previous month"));
    expect(getByText("2026 / 06")).toBeTruthy();
    // June 2026 has no activity and no month note: no day links, plain title.
    expect(container.querySelectorAll("a.calendar-day")).toHaveLength(0);
    expect(container.querySelector("a.calendar-title")).toBeNull();
    // Today's marker belongs to July, not June.
    expect(container.querySelector('[aria-current="date"]')).toBeNull();

    fireEvent.click(getByText("Current month"));
    expect(getByText("2026 / 07")).toBeTruthy();
    expect(queryByText("2026 / 06")).toBeNull();
  });

  it("opens a day's journal when there is one, and the day page when there is not", () => {
    notesQuery.current = {
      ...loadedNotes,
      data: {
        notes: [
          ...(loadedNotes.data as { notes: unknown[] }).notes,
          { note_id: "j3", file_kind: "journal", title: "20260703", days: [] },
        ],
      },
    };
    const { container } = render(<CalendarFullView />);
    // A journal exists for the 3rd: the date opens it, since the day is what the journal is about.
    expect(container.querySelector('a.calendar-day[href="/notes/j3"]')).toBeTruthy();
    // No journal for the 15th, so the day page — clicking a date must never create a note.
    expect(container.querySelector('a.calendar-day[href="/day/2026-07-15"]')).toBeTruthy();
    expect(container.querySelector('a.calendar-day[href="/day/2026-07-03"]')).toBeNull();
  });

  it("shows the same recorded activity by day and by week", () => {
    const ui = render(<CalendarFullView />);
    fireEvent.click(ui.getByRole("button", { name: "Today" }));
    expect(ui.getByRole("heading", { level: 1, name: "2026-07-05" })).toBeVisible();
    expect(ui.getByText("No notes were worked on this day.")).toBeVisible();
    fireEvent.click(ui.getByRole("button", { name: "Previous day" }));
    fireEvent.click(ui.getByRole("button", { name: "Previous day" }));
    expect(ui.getByRole("heading", { level: 1, name: "2026-07-03" })).toBeVisible();
    expect(ui.getAllByRole("link").map((item) => item.textContent)).toEqual(["Alpha", "Beta", "Gamma", "Delta"]);

    fireEvent.click(ui.getByRole("button", { name: "This week" }));
    expect(ui.getByRole("heading", { level: 1, name: "2026-07-05 – 2026-07-11" })).toBeVisible();
    expect(ui.getByRole("heading", { name: "2026-07-05 · Today" })).toBeVisible();
    fireEvent.click(ui.getByRole("button", { name: "Next week" }));
    const active = within(ui.getByRole("region", { name: "Notes on 2026-07-15" }));
    expect(active.getByRole("link", { name: "2026-07-15" })).toHaveAttribute("href", "/day/2026-07-15");
    expect(active.getByRole("link", { name: "Alpha" })).toHaveAttribute("href", "/notes/a");
    fireEvent.click(ui.getByRole("button", { name: "This week" }));
    expect(ui.getByRole("heading", { level: 1, name: "2026-07-05 – 2026-07-11" })).toBeVisible();
  });

  it("distinguishes loading and failed note requests from an empty day", () => {
    notesQuery.current = { isPending: true };
    const ui = render(<CalendarFullView />);
    fireEvent.click(ui.getByRole("button", { name: "Today" }));
    expect(ui.getByRole("status")).toHaveTextContent("Loading calendar...");
    expect(ui.queryByText("No notes were worked on this day.")).toBeNull();
    notesQuery.current = { isError: true, error: new Error("notes unavailable") };
    ui.rerender(<CalendarFullView />);
    expect(ui.getByRole("alert")).toHaveTextContent("notes unavailable");
    expect(ui.queryByText("No notes were worked on this day.")).toBeNull();
  });

  it("only links to published days with notes, even when an existing journal is available", () => {
    runtime.static = true;
    notesQuery.current = { data: { notes: [
      { note_id: "j", file_kind: "journal", title: "20260705" },
      { note_id: "a", file_kind: "note", title: "Published note", days: ["2026-07-06"] },
    ] } };
    const ui = render(<CalendarFullView />);
    fireEvent.click(ui.getByRole("button", { name: "This week" }));
    expect(ui.getByRole("link", { name: "Journal" })).toHaveAttribute("href", "/notes/j");
    expect(ui.getByRole("link", { name: "Published note" })).toHaveAttribute("href", "/notes/a");
    expect(ui.getByRole("link", { name: "2026-07-06" })).toHaveAttribute("href", "/day/2026-07-06");
    expect(ui.container.querySelectorAll("a[href^='/day/']")).toHaveLength(1);
    expect(ui.queryByText(/^Calendar display/)).toBeNull();
  });

  it("crosses year boundaries and refreshes the relative date after midnight", () => {
    vi.setSystemTime(new Date(2026, 11, 31, 23, 59, 59));
    const { getByRole } = render(<CalendarFullView />);
    fireEvent.click(getByRole("button", { name: "Tomorrow" }));
    expect(getByRole("heading", { level: 1, name: "2027-01-01" })).toBeTruthy();
    fireEvent.click(getByRole("button", { name: "Previous day" }));
    expect(getByRole("heading", { level: 1, name: "2026-12-31" })).toBeTruthy();
    vi.setSystemTime(new Date(2027, 0, 1, 0, 0, 1));
    fireEvent.focus(window);
    expect(getByRole("heading", { level: 1, name: "2027-01-01" })).toBeTruthy();
  });

  it("shows the pending state before the notes list resolves", () => {
    notesQuery.current = { ...loadedNotes, isPending: true, data: undefined };
    const { container, getByText } = render(<CalendarFullView />);
    expect(getByText("Loading calendar...")).toBeTruthy();
    expect(container.querySelector(".calendar-grid")).toBeNull();
  });
});

it("shares Monday/display-zone settings across month, today, tomorrow and week", () => {
  notesQuery.current = { ...loadedNotes };
  localStorage.removeItem("track.calendar-display.v1");
  vi.useFakeTimers(); vi.setSystemTime(new Date("2026-11-01T00:30:00Z"));
  const {getByRole, getByLabelText, getByText, container} = render(<CalendarPreferencesProvider><CalendarFullView /></CalendarPreferencesProvider>);
  fireEvent.click(getByText(/^Calendar display ·/));
  fireEvent.change(getByLabelText("Week starts on"), {target:{value:"1"}});
  fireEvent.change(getByLabelText("Display time zone"), {target:{value:"America/Los_Angeles"}});
  fireEvent.submit(getByRole("button", {name:"Apply display"}).closest("form")!);
  fireEvent.click(getByRole("button", {name:"Today"}));
  expect(getByRole("heading", {level:1,name:"2026-10-31"})).toBeVisible();
  fireEvent.click(getByRole("button", {name:"Tomorrow"}));
  expect(getByRole("heading", {level:1,name:"2026-11-01"})).toBeVisible();
  fireEvent.click(getByRole("button", {name:"This week"}));
  expect(getByRole("heading", {level:1,name:"2026-10-26 – 2026-11-01"})).toBeVisible();
  fireEvent.click(getByRole("button", {name:"Month"}));
  fireEvent.click(getByRole("button", {name:"Current month"}));
  expect(container.querySelector(".calendar-title")?.textContent).toBe("2026 / 10");
  expect([...container.querySelectorAll(".calendar-weekday")].map(e=>e.textContent)).toEqual(["Mon","Tue","Wed","Thu","Fri","Sat","Sun"]);
  expect(container.querySelectorAll(".calendar-day-blank")).toHaveLength(3);
  localStorage.removeItem("track.calendar-display.v1"); vi.useRealTimers();
});

it("uses the current instant when changing zones after the calendar has been open for hours", () => {
  localStorage.removeItem("track.calendar-display.v1");
  vi.useFakeTimers();vi.setSystemTime(new Date("2026-11-01T00:30:00Z"));
  const ui=render(<CalendarPreferencesProvider><CalendarFullView/></CalendarPreferencesProvider>);
  vi.setSystemTime(new Date("2026-11-01T08:30:00Z"));
  fireEvent.click(ui.getByText(/^Calendar display ·/));
  fireEvent.change(ui.getByLabelText("Display time zone"),{target:{value:"America/Los_Angeles"}});
  fireEvent.submit(ui.getByRole("button",{name:"Apply display"}).closest("form")!);
  fireEvent.click(ui.getByRole("button",{name:"Today"}));
  expect(ui.getByRole("heading",{level:1,name:"2026-11-01"})).toBeVisible();
  localStorage.removeItem("track.calendar-display.v1");vi.useRealTimers();
});

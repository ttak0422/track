import { fireEvent, render } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DayView } from "./DayView";

const agendaQuery = vi.hoisted(() => ({ current: {} as Record<string, unknown> }));
const navigate = vi.hoisted(() => vi.fn());
const journalQuery = vi.hoisted(() => ({ current: {} as Record<string, unknown> }));

vi.mock("../queries", () => ({
  useAgendaQuery: () => agendaQuery.current,
  useResolveQuery: () => journalQuery.current,
}));
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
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

const loadedAgenda = {
  isPending: false,
  isError: false,
  error: null as Error | null,
  data: {
    date: "2026-07-03",
    notes: [
      { note_id: "a", file_kind: "note", title: "Alpha" },
      { note_id: "b", file_kind: "note", title: "Beta" },
    ],
  } as { date: string; notes: unknown[] } | undefined,
};

describe("DayView", () => {
  beforeEach(() => {
    agendaQuery.current = { ...loadedAgenda };
    journalQuery.current = {};
    navigate.mockClear();
  });

  it("lists the day's notes as plain links under the date heading", () => {
    const { container, getByText } = render(<DayView date="2026-07-03" />);

    expect(getByText("2026-07-03")).toBeTruthy();
    const links = [...container.querySelectorAll("a.backlink")];
    expect(links.map((a) => a.getAttribute("href"))).toEqual(["/notes/a", "/notes/b"]);
    expect(links.map((a) => a.textContent)).toEqual(["Alpha", "Beta"]);
  });

  it("shows an empty state when nothing was worked on", () => {
    agendaQuery.current = { ...loadedAgenda, data: { date: "2026-07-03", notes: [] } };
    const { getByText } = render(<DayView date="2026-07-03" />);
    expect(getByText("No notes were worked on this day.")).toBeTruthy();
  });

  it("offers adjacent days on an empty day without creating a journal", () => {
    agendaQuery.current = { ...loadedAgenda, data: { date: "2026-12-31", notes: [] } };
    const { getByRole, queryByRole } = render(<DayView date="2026-12-31" />);
    fireEvent.click(getByRole("button", { name: "Next day" }));
    expect(navigate).toHaveBeenLastCalledWith({ to: "/day/$date", params: { date: "2027-01-01" } });
    fireEvent.click(getByRole("button", { name: "Previous day" }));
    expect(navigate).toHaveBeenLastCalledWith({ to: "/day/$date", params: { date: "2026-12-30" } });
    expect(queryByRole("link", { name: "Journal" })).toBeNull();
  });

  it("only offers the Journal link for an existing journal", () => {
    journalQuery.current = { data: { found: true, note: { note_id: "page", file_kind: "note" } } };
    const ui = render(<DayView date="2026-07-03" />);
    expect(ui.queryByRole("link", { name: "Journal" })).toBeNull();
    journalQuery.current = { data: { found: true, note: { note_id: "j", file_kind: "journal" } } };
    ui.rerender(<DayView date="2026-07-03" />);
    expect(ui.getByRole("link", { name: "Journal" })).toHaveAttribute("href", "/notes/j");
  });

  it("rejects a malformed date", () => {
    const { getByText } = render(<DayView date="20260703" />);
    expect(getByText(/Invalid date/)).toBeTruthy();
  });
});

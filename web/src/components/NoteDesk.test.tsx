import { render, screen, fireEvent } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { NoteDesk } from "./NoteDesk";

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));
vi.mock("./tabs/tabsStore", () => ({
  useTabs: () => ({
    tabs: ["1", "2", "view", "3", "4", "5"].map((id) => ({ id, title: "Page " + id })),
    deskPositions: new Map(),
  }),
  isViewTab: (id: string) => id === "view",
  tabRoute: (id: string) => ({ id }),
}));
vi.mock("../queries", () => ({
  useNoteQuery: () => ({ data: { note: { body: "Text" } } }),
  useRenderQuery: () => ({ data: { markdown: "Text" } }),
}));
vi.mock("./MarkdownView", () => ({ MarkdownView: () => null }));
beforeEach(() => {
  navigate.mockReset();
  vi.spyOn(HTMLDialogElement.prototype, "showModal").mockImplementation(function (this: HTMLDialogElement) {
    this.open = true;
  });
  vi.spyOn(HTMLDialogElement.prototype, "close").mockImplementation(() => {});
});
afterEach(() => vi.restoreAllMocks());
it("leaves browser letters to extensions and focuses a choice with arrows", () => {
  render(<NoteDesk native={false} id="1" initial="list" close={() => {}} />);
  const dialog = screen.getByRole("dialog");
  for (const key of "fjkasdg") fireEvent.keyDown(dialog, { key });
  expect(navigate).not.toHaveBeenCalled();
  expect(screen.getByText("1–4 / 5")).toBeTruthy();
  fireEvent.keyDown(dialog, { key: "ArrowRight" });
  expect(document.activeElement?.textContent).toContain("Page 2");
  fireEvent.keyDown(dialog, { key: "PageDown" });
  fireEvent.click(screen.getByText("Page 5"));
  expect(navigate).toHaveBeenCalledWith({ id: "5" });
});
it("assigns native hints per page, including the last partial group", () => {
  render(<NoteDesk native id="1" initial="list" close={() => {}} />);
  const dialog = screen.getByRole("dialog");
  fireEvent.keyDown(dialog, { key: "j" });
  fireEvent.keyDown(dialog, { key: "s" });
  expect(navigate).not.toHaveBeenCalled();
  fireEvent.keyDown(dialog, { key: "a" });
  expect(navigate).toHaveBeenCalledWith({ id: "5" });
});

it("filters non-adjacent title characters and handles an empty result", () => {
  render(<NoteDesk native id="1" initial="list" close={() => {}} />);
  const input = screen.getByRole("searchbox");
  fireEvent.change(input, { target: { value: "absent" } });
  expect(screen.getByRole("status").textContent).toMatch(/No matching/);
  fireEvent.keyDown(input, { key: "Enter" });
  expect(navigate).not.toHaveBeenCalled();
  fireEvent.change(input, { target: { value: "Ｐg5" } });
  fireEvent.keyDown(input, { key: "Enter" });
  expect(navigate).toHaveBeenCalledWith({ id: "5" });
});

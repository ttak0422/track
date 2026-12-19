import { within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderPage } from "../entry-server";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  getSite: async () => ({ root: "sidebar-fixture", title: "Sidebar fixture" }),
  getNote: async (id: string) => ({
    note: { note_id: id, title: "Sidebar fixture", body: "Synthetic test note.", tags: [] },
    backlinks: [],
  }),
}));

describe("sidebar actions", () => {
  it("only offers navigation and reading tools", async () => {
    const { html } = await renderPage("/notes/sidebar-fixture");
    const container = document.createElement("div");
    container.innerHTML = html;
    const rail = within(container).getByRole("navigation", { name: "Workspace views" });
    expect(within(rail).queryByRole("button", { name: "Recently created notes" })).toBeNull();
    expect(within(rail).queryByRole("link", { name: "Voice input" })).toBeNull();
    expect(within(rail).getByRole("link", { name: "Full graph" })).toBeTruthy();
    expect(within(rail).queryByRole("button", { name: "Agent requests" })).toBeNull();
    expect(container.querySelector("textarea, [contenteditable=true], input[type=file]")).toBeNull();
    expect(within(container).queryByRole("button", { name: /^(edit|delete|save|new note)$/i })).toBeNull();
  });
});

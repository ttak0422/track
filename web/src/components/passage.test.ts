import { describe, it, expect } from "vitest";
import { prose } from "./passage";

describe("passage anchors", () => {
  it("follows the second Japanese phrase across a preceding edit, never across an ambiguous duplication", () => {
    const root = document.createElement("div");
    root.innerHTML = "<p>導入</p><p>採用する、こちらも<strong>採用する</strong>。</p>";
    const target = root.querySelector("strong")!.firstChild!;
    const r = new Range();
    r.selectNodeContents(target);
    const p = prose(root).capture(r, "old")!;
    expect(p.quote).toBe("採用する");
    root.firstChild!.textContent = "はじめに🗒️";
    expect(prose(root).locate(p, "changed")?.startContainer).toBe(target);
    root.appendChild(root.lastChild!.cloneNode(true));
    expect(prose(root).locate(p, "changed")).toBeNull();
    root.textContent = "採用する";
    expect(prose(root).locate(p, "removed")).toBeNull();
  });
  it("keeps a selection that crosses emphasis and emoji", () => {
    const root = document.createElement("div");
    root.innerHTML = "<p>前<strong>保存形式</strong>を確認👀</p>";
    const r = new Range();
    r.setStart(root.querySelector("strong")!.firstChild!, 2);
    r.setEnd(root.querySelector("p")!.lastChild!, 5);
    const p = prose(root).capture(r, "v")!;
    expect(prose(root).locate(p, "v")?.toString()).toBe("形式を確認👀");
  });
});

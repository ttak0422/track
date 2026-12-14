import { EditorView } from "@codemirror/view";
import { undo, redo } from "@codemirror/commands";
import { createRef } from "react";
import { act, render } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { LiveMarkdown } from "./LiveMarkdown";

function mount(body: string) {
  const editor = createRef<EditorView>();
  const onChange = vi.fn();
  const { container, rerender } = render(
    <LiveMarkdown editor={editor} body={body} onChange={onChange} readOnly={false} />,
  );
  const view = editor.current!;
  const lines = () => Array.from(container.querySelectorAll(".cm-line"), (line) => line.textContent);
  const select = (row: number) =>
    act(() => {
      view.focus();
      view.dispatch({ selection: { anchor: view.state.doc.line(row).from } });
    });
  return {
    view,
    lines,
    select,
    onChange,
    update: (next: string, readOnly = false) =>
      rerender(<LiveMarkdown editor={editor} body={next} onChange={onChange} readOnly={readOnly} />),
  };
}

it("reveals only the cursor line and keeps exact source including aliases", () => {
  const raw = ["# Title", "~foo~", "**太字** and [[123|表示名]]", "~~bar~~", "[label](url) and *italic*"];
  const { lines, select, onChange, view } = mount(raw.join("\n"));
  select(2);
  expect(lines()).toEqual(["Title", "~foo~", "太字 and 表示名", "bar", "label and italic"]);
  select(3);
  expect(lines()).toEqual(["Title", "foo", raw[2], "bar", "label and italic"]);
  expect(view.state.sliceDoc()).toEqual(raw.join("\n"));
  expect(onChange).not.toHaveBeenCalled();
});

it("leaves examples, escaped text and incomplete syntax literal", () => {
  const { lines, select } = mount("~~~md\n~literal~ **code**\n~~~\n\\~word~\n`[[id|label]]`\n**unfinished\n");
  select(7);
  expect(lines()).toEqual([
    "~~~md",
    "~literal~ **code**",
    "~~~",
    "\\~word~",
    "[[id|label]]",
    "**unfinished",
    "",
  ]);
});

it("preserves edits, history, read-only state and line endings through React updates", () => {
  const { view, select, onChange, update, lines } = mount("~foo~\r\nnext");
  select(1);
  act(() => view.dispatch({ changes: { from: 3, to: 4, insert: "あ" } }));
  const draft = "~foあ~\r\nnext";
  expect(onChange).toHaveBeenCalledWith(draft);
  update(draft, true);
  expect(view.state.readOnly).toBe(true);
  update(draft);
  select(2);
  expect(lines()[0]).toBe("foあ");
  act(() => {
    undo(view);
  });
  expect(view.state.sliceDoc()).toBe("~foo~\r\nnext");
  act(() => {
    redo(view);
  });
  expect(view.state.sliceDoc()).toBe(draft);
  update("New disk version");
  expect(undo(view)).toBe(false);
});

import { useLayoutEffect, useRef, type RefObject } from "react";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { markdown } from "@codemirror/lang-markdown";
import { syntaxTree } from "@codemirror/language";
import { Compartment, EditorState, type Range } from "@codemirror/state";
import { Decoration, EditorView, keymap, ViewPlugin, type ViewUpdate } from "@codemirror/view";
import { GFM, type MarkdownConfig } from "@lezer/markdown";
import "./liveMarkdown.css";

// Parse Track links and single tildes in the inline parser so fenced code,
// escapes and backtick spans retain their literal source.
const trackSyntax: MarkdownConfig = {
  defineNodes: ["WikiLink", "SingleStrike"],
  parseInline: [
    {
      name: "WikiLink",
      before: "Link",
      parse(cx, next, pos) {
        if (next !== 91 || cx.char(pos + 1) !== 91) return -1;
        const end = cx.text.indexOf("]]", pos - cx.offset + 2) + cx.offset;
        if (end <= pos + 2 || /[\n[\]]/.test(cx.slice(pos + 2, end))) return -1;
        return cx.addElement(cx.elt("WikiLink", pos, end + 2));
      },
    },
    {
      name: "SingleStrike",
      before: "Strikethrough",
      parse(cx, next, pos) {
        if (next !== 126 || cx.char(pos - 1) === 126 || cx.char(pos + 1) === 126) return -1;
        const end = cx.text.indexOf("~", pos - cx.offset + 1) + cx.offset;
        if (end <= pos + 1 || cx.char(end + 1) === 126) return -1;
        const inner = cx.slice(pos + 1, end);
        if (inner.trim() !== inner || /[\n\\]/.test(inner)) return -1;
        return cx.addElement(cx.elt("SingleStrike", pos, end + 1));
      },
    },
  ],
};

const marks: Record<string, string> = {
  StrongEmphasis: "strong",
  Emphasis: "em",
  Strikethrough: "strike",
  SingleStrike: "strike",
  InlineCode: "code",
  WikiLink: "link",
  Link: "link",
  Blockquote: "quote",
};

function decorate(view: EditorView) {
  const { state } = view;
  const { doc, selection } = state;
  const active = view.hasFocus ? doc.lineAt(selection.main.head).number : -1;
  const ranges: Range<Decoration>[] = [];
  function hide(from: number, to: number) {
    if (to > from && doc.lineAt(from).number === doc.lineAt(to).number)
      ranges.push(Decoration.replace({}).range(from, to));
  }
  const tree = syntaxTree(state);
  tree.iterate({
    from: view.viewport.from,
    to: view.viewport.to,
    enter(ref) {
      const { name, from, to } = ref;
      const line = doc.lineAt(from);
      if (name === "FencedCode" || name === "CodeBlock" || name === "HTMLBlock") return false;
      if (line.number === active) return;
      if (/^ATXHeading[1-6]$/.test(name)) {
        ranges.push(Decoration.line({ class: "live-h" + name.slice(-1) }).range(line.from));
      }
      if (name === "HeaderMark" || name === "QuoteMark") {
        hide(from, to + (doc.sliceString(to, to + 1) === " " ? 1 : 0));
      } else if (name === "EmphasisMark" || name === "StrikethroughMark" || name === "CodeMark") {
        hide(from, to);
      } else if (name === "WikiLink") {
        const pipe = doc.sliceString(from, to).indexOf("|");
        hide(from, from + (pipe < 0 ? 2 : pipe + 1));
        hide(to - 2, to);
      } else if (name === "SingleStrike") {
        hide(from, from + 1);
        hide(to - 1, to);
      } else if (name === "Link" && line.to >= to) {
        const close = ref.node.getChildren("LinkMark")[1];
        if (close && close.from > from + 1) {
          hide(from, from + 1);
          hide(close.from, to);
        }
      }
      if (marks[name] && to > from && line.to >= to)
        ranges.push(Decoration.mark({ class: "live-" + marks[name] }).range(from, to));
    },
  });
  return Decoration.set(ranges, true);
}

const livePreview = ViewPlugin.fromClass(
  class {
    decorations;
    constructor(view: EditorView) {
      this.decorations = decorate(view);
    }
    update(update: ViewUpdate) {
      if (
        update.docChanged ||
        update.viewportChanged ||
        update.selectionSet ||
        update.focusChanged ||
        syntaxTree(update.startState) !== syntaxTree(update.state)
      )
        this.decorations = decorate(update.view);
    }
  },
  { decorations: (plugin) => plugin.decorations },
);

const access = new Compartment();
function permissions(readOnly: boolean) {
  return [
    EditorState.readOnly.of(readOnly),
    EditorView.editable.of(!readOnly),
    EditorView.contentAttributes.of({ "aria-label": "Note body", "aria-readonly": String(readOnly) }),
  ];
}

interface Props {
  body: string;
  onChange: (body: string) => void;
  readOnly: boolean;
  editor: RefObject<EditorView | null>;
}

export function LiveMarkdown({ body, onChange, readOnly, editor }: Props) {
  const host = useRef<HTMLDivElement>(null);
  const syncBody = useRef<((body: string) => void) | null>(null);
  useLayoutEffect(() => {
    const extensions = [
      EditorView.lineWrapping,
      markdown({ extensions: [GFM, trackSyntax] }),
      history(),
      keymap.of([...defaultKeymap, ...historyKeymap]),
      livePreview,
      EditorView.updateListener.of((update) => {
        if (update.docChanged) onChange(update.state.sliceDoc());
      }),
    ];
    const makeState = (source: string, locked: boolean) =>
      EditorState.create({
        doc: source,
        extensions: [
          extensions,
          access.of(permissions(locked)),
          EditorState.lineSeparator.of(source.includes("\r\n") ? "\r\n" : "\n"),
        ],
      });
    const view = new EditorView({ parent: host.current!, state: makeState(body, readOnly) });
    editor.current = view;
    syncBody.current = (next: string) => {
      if (view.state.sliceDoc() !== next) view.setState(makeState(next, view.state.readOnly));
    };
    return () => {
      editor.current = null;
      syncBody.current = null;
      view.destroy();
    };
  }, [editor, onChange]);
  useLayoutEffect(() => {
    syncBody.current?.(body);
  }, [body]);
  useLayoutEffect(() => {
    const view = editor.current;
    if (view && view.state.readOnly !== readOnly)
      view.dispatch({ effects: access.reconfigure(permissions(readOnly)) });
  }, [editor, readOnly]);
  return <div ref={host} className="live-markdown" />;
}

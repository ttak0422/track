import { reportRecoverable } from "../recovery";
import { FeatureBoundary } from "./FeatureBoundary";
import type { Element } from "hast";
import { DrawioEditingContext, type DrawioEditing } from "./markdown/drawioEditing";
import {
  type InputHTMLAttributes,
  type MouseEvent as ReactMouseEvent,
  type ReactNode,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import Markdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import type { NoteInclude, NoteID } from "../types";
import { qualify } from "../vaultId";
import { rehypeBudoux } from "./markdown/budouxEager";
import { CodeBlock } from "./markdown/CodeBlock";
import {
  IncludesContext,
  MarkdownSourceContext,
  NoteIdentityContext,
  NoteKindContext,
  NoteVaultContext,
  TaskBoardContext,
} from "./markdown/context";
import { TaskBoard } from "./markdown/TaskBoard";
import { TaskCheck, TaskRow, TaskTable } from "./markdown/TaskControls";
import { Embed } from "./markdown/Embed";
import { ExternalLink } from "./markdown/ExternalLink";
import { ExternalMarkdownView, type ExternalMarkdownOptions } from "./markdown/ExternalMarkdownView";
import { D2Diagram } from "./markdown/D2Diagram";
import { DrawioDiagram } from "./markdown/DrawioDiagram";
import { GraphvizDiagram } from "./markdown/GraphvizDiagram";
import { LikeC4Diagram } from "./markdown/LikeC4Diagram";
import { loadMathPlugins, looksLikeMath, type MathPlugins, mathPluginsIfLoaded } from "./markdown/math";
import { MermaidDiagram } from "./markdown/MermaidDiagram";
import { MapFence, parseMapFence } from "./markdown/MapFence";
import { MindmapDiagram } from "./markdown/MindmapDiagram";
import {
  remarkAlert,
  remarkBreakHTML,
  remarkBlockEmbed,
  remarkBlockID,
  remarkEmbedOptions,
  remarkInclude,
  remarkHeadingID,
  remarkTaskLine,
  rehypeCopyLine,
  rehypeTaskCheck,
  remarkWikiLink,
  spliceIncludeTokens,
} from "./markdown/plugins";
import { tocEntries } from "./markdown/toc";
import { EChartsFence } from "./markdown/EChartsBlock";
import { QueryView } from "./markdown/QueryView";
import { MetricsDashboard, MetricsSnapshot } from "./markdown/MetricsDashboard";
import { GrafanaFrame } from "./markdown/GrafanaFrame";
import { ViewSpecChart } from "./markdown/ViewSpecChart";
import { WikiLink } from "./preview/WikiLink";
import { TitleCopyButton } from "./TitleCopyButton";
import { copyRich, copyText } from "./markdown/clipboard";
import { confluencePlainText, portableToHtml, stripTableDelimiterRows, toPortableMarkdown } from "./markdown/portable";
import { useNoteQuery } from "../queries";
import { STATIC_MODE } from "../runtime";
import {
  copyLineRangeMarkdown,
  copyLineRangeText,
  resolveCopyLineRange,
  type CopyLineRange,
} from "./markdown/copyRange";

interface MarkdownViewProps {
  drawioEditing?: DrawioEditing | null;
  markdown: string;
  // External files are untrusted, read-only documents, never vault notes. The separate renderer
  // deliberately omits note resolution, embeds, query fences, and all task-writing controls.
  external?: true | ExternalMarkdownOptions;
  // The canonical note title is the chrome h1 above the body in full-page readers. The body renders
  // as-is: a note whose leading h1 repeats the title keeps both, and that body h1 is an ordinary
  // heading (an outline entry like any other).
  title?: string;
  // Popup chrome owns the title row, so the title h1 is not rendered here; the body still renders
  // fully, including a leading h1 that echoes the title.
  showTitle?: boolean;
  // The note's identity scopes stateful embeds; when set, the title also gets a copy button.
  noteId?: NoteID;
  kind?: string;
  // Vault of the note this body belongs to (registry name; "" for the launch vault). Everything the
  // body refers to lives in that vault, so it is what attachments, links, includes, and chart data
  // sources resolve against.
  vault?: string;
  // Resolved ![[...]] includes for this body (ADR 0031), from /api/render live or the static
  // bundle. Absent or empty, include lines render as ordinary text (their [[...]] stays a link).
  includes?: NoteInclude[];
  // Published bundles leave this empty because their source path is not meaningful on the reader's
  // machine; the live note response supplies the path agents can open.
  copyPath?: string;
  onComment?: (range: Range) => void;
  onEditText?: (range: Range) => void;
}

// The markdown is parsed by react-markdown (CommonMark + GFM tables/strikethrough/task lists, plus
// $...$/$$...$$ math via remark-math + rehype-katex). The body arrives already sanitized by the server's
// /api/render (action links flattened); the track-specific construct is [[...]] wiki links (remarkWikiLink).
// KaTeX is loaded lazily (see ./markdown/math), so a note without math never pulls in its bundle; while a
// math note's first render waits for that chunk, the "$…$" briefly shows as source, then typesets.
export function MarkdownView(props: MarkdownViewProps) {
  if (props.external) {
    return (
      <ExternalMarkdownView
        markdown={props.markdown}
        title={props.title}
        showTitle={props.showTitle}
        options={props.external === true ? undefined : props.external}
      />
    );
  }
  return <VaultMarkdownView {...props} />;
}

function VaultMarkdownView({
  markdown,
  drawioEditing = null,
  title,
  showTitle = true,
  noteId,
  kind = "note",
  vault = "",
  includes,
  copyPath = "",
  onComment,
  onEditText,
}: MarkdownViewProps) {
  const parentIdentity = useContext(NoteIdentityContext);
  const documentIdentity = JSON.stringify([parentIdentity, vault, noteId ?? copyPath]);
  const hasMath = looksLikeMath(markdown);
  const [mathFailed,setMathFailed]=useState(false);
  const [mathAttempt,setMathAttempt]=useState(0);
  const [math, setMath] = useState<MathPlugins | null>(() => (hasMath ? mathPluginsIfLoaded() : null));
  const markdownRef = useRef<HTMLDivElement>(null);
  const [copyRange, setCopyRange] = useState<CopyLineRange | null>(null);
  const [copyPopupPosition, setCopyPopupPosition] = useState({ left: 0, top: 0 });

  useEffect(() => {
    if (!hasMath || math) return;
    let cancelled = false;
    setMathFailed(false);
    void loadMathPlugins().then((plugins) => {
      if (!cancelled) setMath(plugins);
    }).catch((error: unknown) => {if(!cancelled)setMathFailed(true);reportRecoverable("math rendering",error);});
    return () => {
      cancelled = true;
    };
  }, [hasMath, math, documentIdentity, mathAttempt]);

  useEffect(() => {
    if (!copyPath) {
      setCopyRange(null);
      return;
    }
    // Keep the native selection (and ordinary keyboard copy), but do not revive a dismissed popup
    // on resize or a queued selectionchange for the same text. Snapshot endpoints, not the live
    // Range or source lines: a fresh selection within the same paragraph must still work.
    let dismissedSelection: Pick<Range, "startContainer" | "startOffset" | "endContainer" | "endOffset"> | null = null;
    const dismissOnScroll = () => {
      const selection = window.getSelection();
      const range = selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null;
      dismissedSelection = range ? {
        startContainer: range.startContainer,
        startOffset: range.startOffset,
        endContainer: range.endContainer,
        endOffset: range.endOffset,
      } : null;
      setCopyRange(null);
    };
    const updateSelection = () => {
      const selection = window.getSelection();
      const range = selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null;
      const root = markdownRef.current;
      const resolved = root ? resolveCopyLineRange(root, selection) : null;
      if (!resolved || !range) {
        dismissedSelection = null;
        setCopyRange(null);
        return;
      }
      if (
        dismissedSelection?.startContainer === range.startContainer &&
        dismissedSelection.startOffset === range.startOffset &&
        dismissedSelection.endContainer === range.endContainer &&
        dismissedSelection.endOffset === range.endOffset
      ) return;
      dismissedSelection = null;
      const rect =
        typeof range.getBoundingClientRect === "function" ? range.getBoundingClientRect() : undefined;
      if (!rect) {
        // Older DOMs can resolve the selection without exposing geometry; keep the action reachable
        // at a safe edge position rather than silently dropping a valid line range.
        setCopyRange(resolved);
        setCopyPopupPosition({ left: 56, top: 8 });
        return;
      }
      const popupHeight = 36;
      const top =
        rect.bottom + 8 + popupHeight <= window.innerHeight
          ? rect.bottom + 8
          : Math.max(8, rect.top - popupHeight - 8);
      setCopyRange(resolved);
      setCopyPopupPosition({
        left: rect.left + rect.width / 2,
        top,
      });
    };
    document.addEventListener("selectionchange", updateSelection);
    window.addEventListener("resize", updateSelection);
    // Element scroll events do not bubble. Capture also catches the reader/preview's nested
    // scroll containers, in both the browser workspace and the native WKWebView shell.
    window.addEventListener("scroll", dismissOnScroll, true);
    updateSelection();
    return () => {
      document.removeEventListener("selectionchange", updateSelection);
      window.removeEventListener("resize", updateSelection);
      window.removeEventListener("scroll", dismissOnScroll, true);
    };
  }, [copyPath]);

  // Every hook runs before the empty-note return below: a preview mounts with "" and gets its body a
  // moment later, so a hook placed after the return would change the hook count between renders and
  // React would throw — which the router catches and shows as a bare "Something went wrong!".
  //
  // The ids come from the note's own source, not the spliced copy: splicing rewrites include lines
  // and the outline in the aside reads the same source, so both sides agree on which heading is which.
  const headingIDs = useMemo(() => tocEntries(markdown).map((entry) => entry.id), [markdown]);

  if (markdown.trim() === "" && !title) {
    return <p className="muted">Empty note.</p>;
  }

  const hasIncludes = includes !== undefined && includes.length > 0;
  const source = hasIncludes
    ? spliceIncludeTokens(
        markdown,
        includes.map((inc) => inc.line),
      )
    : markdown;
  const remarkPlugins = [
    remarkGfm,
    remarkBreakHTML,
    remarkAlert,
    remarkBlockID,
    remarkEmbedOptions,
    // After remarkEmbedOptions: it reads the option tail out of a sole-image paragraph, which this
    // would otherwise split away from its image.
    remarkBlockEmbed,
    ...(math ? [math.remark] : []),
    remarkWikiLink,
    ...(hasIncludes ? [remarkInclude] : []),
    // After remarkInclude: the include splice writes each directive line as a one-line ATX heading
    // token, so running this first would spend a real heading's id on a token and shift every
    // heading below an include onto the wrong one. remarkInclude has replaced them by now.
    [remarkHeadingID, headingIDs] as [typeof remarkHeadingID, string[]],
    // After remarkWikiLink, so a [[link]] in task text is consumed before token extraction.
    remarkTaskLine,
  ];
  // BudouX (Japanese word-break) is gated behind __TRACK_STATIC__, a build-time literal, so the static
  // help site tree-shakes its ~190KB model away (English content is never segmented) while the live
  // workspace keeps it eager.
  const rehypePlugins = [
    ...(math ? [math.rehype] : []),
    // Stamps each checklist item's source line onto its native checkbox, so a plain "- [ ]" list
    // can be ticked (see TaskCheck). Cheap and static-safe: the static site just never wires it up.
    rehypeTaskCheck,
    ...(copyPath ? [rehypeCopyLine] : []),
    ...(__TRACK_STATIC__ ? [] : [rehypeBudoux]),
  ];

  return (
    <NoteKindContext.Provider value={kind}>
      <NoteVaultContext.Provider value={vault}>
        <NoteIdentityContext.Provider value={documentIdentity}>
        <IncludesContext.Provider value={includes ?? []}>
        <DrawioEditingContext.Provider value={drawioEditing}>
        <MarkdownSourceContext.Provider value={markdown}>
          <div ref={markdownRef} className="markdown-view">
            {title && showTitle ? (
              <h1 className="note-title">
                {title}
                {noteId ? <TitleCopyButton title={title} /> : null}
              </h1>
            ) : null}
            {markdown.trim() === "" ? <p className="muted">Empty note.</p> : null}
            {mathFailed ? <p className="muted">Math rendering is unavailable; formulas remain as source. <button type="button" className="note-recovery-action" onClick={()=>setMathAttempt((n)=>n+1)}>Retry math</button></p> : null}
            <FeatureBoundary key={documentIdentity} resetKey={source} name="Note preview" fallback={<div><p className="muted">Preview is unavailable. Showing the note source.</p><pre><code>{source}</code></pre></div>}>
            <Markdown remarkPlugins={remarkPlugins} rehypePlugins={rehypePlugins} components={markdownComponents}>
              {source}
            </Markdown>
            </FeatureBoundary>
            {copyPath && copyRange ? (
              <SelectionCopyPopover
                path={copyPath}
                range={copyRange}
                markdown={markdown}
                style={{ left: copyPopupPosition.left, top: copyPopupPosition.top }}
                onEditText={onEditText}
                onComment={onComment}
                onDone={() => setCopyRange(null)}
              />
            ) : null}
          </div>
        </MarkdownSourceContext.Provider>
        </DrawioEditingContext.Provider>
        </IncludesContext.Provider>
        </NoteIdentityContext.Provider>
      </NoteVaultContext.Provider>
    </NoteKindContext.Provider>
  );
}

// SelectionCopyPopover is the floating-layer panel anchored to a text selection. It carries the three
// actions a selection can ask for: an agent-facing reference (path:start-end), the selected lines'
// markdown source itself, and that source re-rendered as rich HTML for pasting into Confluence. All act
// on one selection — each confirms with "Copied" and then leaves after 1200ms, as before.
type SelectionCopyAction = "range" | "markdown" | "confluence";

function SelectionCopyPopover({
  path,
  range,
  markdown,
  style,
  onDone,
  onComment,
  onEditText,
}: {
  onComment?: (range: Range) => void;
  onEditText?: (range: Range) => void;
  path: string;
  range: CopyLineRange;
  markdown: string;
  style: { left: number; top: number };
  onDone: () => void;
}) {
  const [copied, setCopied] = useState<SelectionCopyAction | null>(null);
  const active = useRef(true);
  const resetTimer = useRef<number | undefined>(undefined);
  const panel = useRef<HTMLDivElement>(null);
  // The panel is centred on the selection (translateX(-50%)), and the caller hands it that centre
  // without knowing how wide the panel is. Near a narrow window's edge that puts the outermost action
  // off-screen, so keep the centre at least a half-panel from either edge — measured, because the row
  // grows whenever an action is added to it. Wider than the window: pin left and let the tail overflow.
  const [left, setLeft] = useState(style.left);
  useLayoutEffect(() => {
    const inset = (panel.current?.offsetWidth ?? 0) / 2 + 8;
    setLeft(Math.min(Math.max(style.left, inset), Math.max(inset, window.innerWidth - inset)));
  }, [style.left]);

  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      if (resetTimer.current !== undefined) window.clearTimeout(resetTimer.current);
    };
  }, []);

  async function copy(action: SelectionCopyAction, write: () => Promise<boolean>) {
    // Scrolling can dismiss this panel while the clipboard or rich renderer is still pending.
    // A late completion must not schedule onDone against a newer selection's popup.
    if (!(await write()) || !active.current) return;
    setCopied(action);
    if (resetTimer.current !== undefined) window.clearTimeout(resetTimer.current);
    // The popup acts on one selection and is done after it copies, so it confirms and then leaves.
    // Keeping it would leave the action hanging over the text until some later click cleared the
    // selection — including over the very lines the reader just referenced.
    resetTimer.current = window.setTimeout(onDone, 1200);
  }

  // The Confluence flavor is the same selected source as Copy markdown, sent through the note menu's
  // portable→HTML pipeline so a rich editor pastes formatting instead of markup characters.
  async function copyConfluence(): Promise<boolean> {
    const portable = toPortableMarkdown(copyLineRangeMarkdown(markdown, range));
    const html = await portableToHtml(portable);
    return copyRich(html, confluencePlainText(portable));
  }

  function actionProps(action: SelectionCopyAction, write: () => Promise<boolean>, label: string) {
    return {
      type: "button" as const,
      onClick: () => void copy(action, write),
      // Prevent the button's press from clearing the selection before copy() reads its saved range.
      onMouseDown: (event: ReactMouseEvent<HTMLButtonElement>) => event.preventDefault(),
      "aria-label": copied === action ? "Copied" : label,
    };
  }

  return (
    <div className="selection-copy" ref={panel} style={{ left, top: style.top }}>
      <button {...actionProps("range", () => copyText(copyLineRangeText(path, range)), "Copy range")}>
        {copied === "range" ? "Copied" : "Copy range"}
      </button>
      <button
        {...actionProps(
          "markdown",
          () => copyText(stripTableDelimiterRows(copyLineRangeMarkdown(markdown, range))),
          "Copy markdown",
        )}
      >
        {copied === "markdown" ? "Copied" : "Copy markdown"}
      </button>
      <button {...actionProps("confluence", copyConfluence, "Copy for Confluence")}>
        {copied === "confluence" ? "Copied" : "Copy for Confluence"}
      </button>
      {onEditText && <button type="button" onMouseDown={e=>e.preventDefault()} onClick={()=>{
        const selection=window.getSelection();
        if(!selection?.rangeCount || selection.isCollapsed)return;
        onEditText(selection.getRangeAt(0).cloneRange());
        selection.removeAllRanges();onDone();
      }}>Edit text</button>}
      {onComment && <button data-comment-action type="button" onMouseDown={e => e.preventDefault()} onClick={() => {
        const selection = window.getSelection();
        if (!selection?.rangeCount || selection.isCollapsed) return;
        onComment(selection.getRangeAt(0).cloneRange());
        selection.removeAllRanges();
        onDone();
      }}>Add comment</button>}
    </div>
  );
}

// IncludeEmbed renders one resolved ![[...]] include as an embed card: a caption header linking to
// the source note, and the extracted lines rendered as markdown. It lives here (not its own module)
// because it renders through MarkdownView recursively — the nested render gets no includes, so an
// include inside embedded content shows as text, matching the spec's no-recursion rule.
function IncludeEmbed({ include }: { include: NoteInclude }) {
  const hostVault = useContext(NoteVaultContext);
  const vault = include.vault ?? hostVault;
  // A task shown through an include belongs to the note it was written in, so the excerpt's task
  // context points there: the source note's id and tasks, plus the offset that turns a line of the
  // excerpt into a line of that file. Without a usable offset (several :lines ranges) or on the
  // published site the rows stay inert, as they were before.
  const offset = include.source_line ?? -1;
  const sourceID =
    !STATIC_MODE && include.note_id && offset >= 0
      ? include.vault !== undefined ? String(include.note_id) : qualify(vault, include.note_id)
      : "";
  const source = useNoteQuery(sourceID, { enabled: sourceID !== "" });
  const sourceMatchesExcerpt = source.data?.note.etag === include.etag;
  if (include.error) {
    return <div className="note-include note-include-error">⚠ {include.error}</div>;
  }
  return (
    <section className="note-include">
      <div className="note-include-header">
        {include.title ? (
          <WikiLink target={include.title} display={include.caption} />
        ) : (
          include.caption
        )}
      </div>
      {/* Never the host note's board: an excerpt's tasks are the source note's, addressed through
          its own line offset. */}
      <TaskBoardContext.Provider
        value={{
          noteID: sourceID,
          tasksRef: {
            current: {
              tasks: sourceMatchesExcerpt ? source.data?.note.tasks ?? { items: [] } : { items: [] },
              etag: sourceMatchesExcerpt ? include.etag ?? "" : "",
            },
          },
          lineOffset: offset,
        }}
      >
        <MarkdownView markdown={include.lines.join("\n")} kind={include.kind ?? "note"} vault={vault} noteId={String(include.note_id ?? include.title ?? include.caption)} />
      </TaskBoardContext.Provider>
      {(include.bad_options ?? []).map((bad) => (
        <div key={bad} className="note-include-warning">
          ⚠ unknown option: {bad}
        </div>
      ))}
    </section>
  );
}

// TrackInclude resolves the placeholder's index against the includes of the note being rendered.
function TrackInclude({ node }: ElementProps) {
  const includes = useContext(IncludesContext);
  const index = Number((node?.properties as { index?: unknown } | undefined)?.index);
  const include = includes[index];
  return include ? <IncludeEmbed include={include} /> : null;
}

// markdownComponents maps the rendered HTML elements to track's interactive presentation: links resolve
// to notes/assets/external pages, standalone images become rich embeds, fenced code gets the copy button
// and highlighter, and [[...]] wiki links (from remarkWikiLink) get hover previews. The object carries a
// custom "wikilink" element key, so it is cast to Components.
interface ElementProps {
  node?: Element;
  children?: ReactNode;
}

interface CopyLineProperties {
  "data-copy-line-start"?: number;
  "data-copy-line-end"?: number;
}

function copyLineProperties(node?: Element): CopyLineProperties {
  const props = (node?.properties ?? {}) as Record<string, unknown>;
  const start = props.dataCopyLineStart;
  const end = props.dataCopyLineEnd;
  return typeof start === "number" && typeof end === "number"
    ? { "data-copy-line-start": start, "data-copy-line-end": end }
    : {};
}

const markdownComponents = {
  a: ({ node, href, children }: ElementProps & { href?: string; children?: ReactNode }) => {
    // GFM footnote anchors (reference ↔ back-link) must keep their generated ids so the jumps land;
    // ExternalLink would drop them, and a footnote href is a pure in-page hash anyway.
    const props = (node?.properties ?? {}) as Record<string, unknown>;
    if (props.dataFootnoteRef !== undefined || props.dataFootnoteBackref !== undefined) {
      const isRef = props.dataFootnoteRef !== undefined;
      const label = typeof props.ariaLabel === "string" ? props.ariaLabel : undefined;
      return (
        <a
          id={typeof props.id === "string" ? props.id : undefined}
          href={href}
          className={isRef ? "footnote-ref" : "footnote-backref"}
          aria-label={label}
          title={label}
        >
          {children}
        </a>
      );
    }
    return <ExternalLink href={href ?? ""}>{children}</ExternalLink>;
  },
  img: ({ node, src, alt, title }: ElementProps & { src?: string; alt?: string; title?: string }) => {
    const properties = node?.properties as { embedHeight?: unknown; embedFrame?: unknown } | undefined;
    return (
      <Embed
        src={typeof src === "string" ? src : ""}
        alt={alt ?? ""}
        title={title}
        height={typeof properties?.embedHeight === "string" ? properties.embedHeight : undefined}
        frame={properties?.embedFrame === "none" ? "none" : undefined}
      />
    );
  },
  // A standalone image is a block embed (player/PDF/OGP card), so unwrap the paragraph that would
  // otherwise nest a block element inside a <p>. The id (a ^block anchor, see remarkBlockID) is
  // forwarded so hash navigation still finds the paragraph.
  p: ({ node, children, id }: ElementProps & { id?: string }) =>
    isSoleImage(node) ? <>{children}</> : <p id={id} {...copyLineProperties(node)}>{children}</p>,
  pre: ({ node, children }: ElementProps) => {
    const code = node?.children?.[0];
    if (code && code.type === "element" && code.tagName === "code") {
      const lang = codeLanguage(code);
      const text = hastText(code);
      const normalized = normalizeCodeLanguage(lang);
      if (normalized === "map") {
        const meta = typeof code.data?.meta === "string" ? code.data.meta : "";
        const parsed = meta.trim() ? null : parseMapFence(text);
        if (!parsed) return <CodeBlock lang={lang} text={text} copyLineProperties={copyLineProperties(node)} />;
        return <MapFence {...parsed} />;
      }
      if (normalized === "mermaid") {
        return <MermaidDiagram text={text} />;
      }
      if (normalized === "dot" || normalized === "graphviz") {
        return <GraphvizDiagram text={text} />;
      }
      if (normalized === "d2") {
        return <D2Diagram text={text} />;
      }
      if (normalized === "likec4") {
        return <LikeC4Diagram text={text} />;
      }
      if (normalized === "drawio") {
        return <EditableDrawio text={text} meta={typeof code.data?.meta === "string" ? code.data.meta : ""} />;
      }
      if (normalized === "mindmap") {
        return <MindmapDiagram text={text} />;
      }
      if (normalized === "metrics-snapshot") return <MetricsSnapshot text={text} />;
      if (normalized === "metrics-dashboard") return <MetricsDashboard key={text} text={text} />;
      if (normalized === "grafana") return <GrafanaFrame key={text} text={text} />;
      if (normalized === "viewspec") {
        return <ViewSpecChart text={text} />;
      }
      if (normalized === "taskboard") {
        return <TaskBoard />;
      }
      if (normalized === "echarts") {
        return <EChartsFence text={text} />;
      }
      if (normalized === "track-view") {
        return <QueryView text={text} />;
      }
      return <CodeBlock lang={lang} text={text} copyLineProperties={copyLineProperties(node)} />;
    }
    return <pre {...copyLineProperties(node)}>{children}</pre>;
  },
  code: ({ children }: { children?: ReactNode }) => <code className="inline-code">{children}</code>,
  wikilink: ({ node }: ElementProps) => {
    const props = (node?.properties ?? {}) as { target?: unknown; display?: unknown; resolveTitle?: unknown };
    return <WikiLink target={String(props.target ?? "")} display={String(props.display ?? "")} resolveTitle={props.resolveTitle === true} />;
  },
  tasktable: TaskTable,
  taskrow: TaskRow,
  // A checklist checkbox carrying a source line (rehypeTaskCheck) becomes tickable; every other
  // input renders as react-markdown produced it.
  input: ({ node, ...props }: ElementProps & InputHTMLAttributes<HTMLInputElement>) => {
    const line = (node?.properties as { dataTaskLine?: unknown } | undefined)?.dataTaskLine;
    if (typeof line === "number" && props.type === "checkbox") {
      return <TaskCheck line={line} checked={props.checked === true} />;
    }
    return <input {...props} />;
  },
  taskchip: ({ node }: ElementProps) => {
    const props = (node?.properties ?? {}) as { kind?: unknown; value?: unknown };
    const value = String(props.value ?? "");
    switch (String(props.kind ?? "")) {
      case "priority":
        return <span className="task-chip task-chip-priority">#{value}</span>;
      case "sched":
        return <span className="task-chip">▷ {value}</span>;
      case "due":
        return <span className="task-chip task-chip-due">! {value}</span>;
      case "done":
        return <span className="task-chip">✓ {value}</span>;
      default:
        return <span className="task-chip">{value}</span>;
    }
  },
  trackinclude: TrackInclude,
} as Components;

// A capability comes only from the current live note's render response. Nested
// MarkdownView instances reset it, so includes, queries and previews stay inert.
function EditableDrawio({ text, meta }: { text: string; meta: string }) {
  if (__TRACK_STATIC__) return <DrawioDiagram text={text} />;
  const editing = useContext(DrawioEditingContext);
  const fence = editing?.fences.find((candidate) => meta.split(/\s+/).includes(candidate.id) && candidate.xml.replace(/\r$/gm, "") === text.replace(/\r$/gm, ""));
  if (!fence) return <DrawioDiagram text={text} />;
  return <div>
    {fence ? <div className="mermaid-bar"><button className="drawio-editor-button" type="button" onClick={() => editing?.open(fence)}>Edit draw.io diagram</button></div> : null}
    <DrawioDiagram text={text} />
  </div>;
}

// hastText concatenates the text content of a hast element, dropping the single trailing newline that a
// fenced code block carries, so the code is shown exactly as written.
function hastText(node: Element): string {
  let out = "";
  for (const child of node.children) {
    if (child.type === "text") out += child.value;
    else if (child.type === "element") out += hastText(child);
  }
  return out.replace(/\n$/, "");
}

// codeLanguage reads the "language-xxx" class react-markdown puts on a fenced code element.
function codeLanguage(node: Element): string {
  const className = node.properties?.className;
  const classes = Array.isArray(className) ? className : className == null ? [] : [className];
  for (const c of classes) {
    const match = /^language-(.+)$/.exec(String(c));
    if (match) return match[1];
  }
  return "";
}

function normalizeCodeLanguage(lang: string): string {
  return lang.trim().toLowerCase();
}

// isSoleImage reports whether a paragraph node wraps nothing but a single image (ignoring whitespace).
function isSoleImage(node?: Element): boolean {
  if (!node) return false;
  const kids = node.children.filter((c) => !(c.type === "text" && c.value.trim() === ""));
  return kids.length === 1 && kids[0].type === "element" && kids[0].tagName === "img";
}

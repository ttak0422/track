import { useState, useEffect, useRef, type KeyboardEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import { isViewTab, tabRoute, useTabs, type NoteTab } from "./tabs/tabsStore";
import { useNoteQuery, useRenderQuery } from "../queries";
import { vaultOf } from "../vaultId";
import { MarkdownView } from "./MarkdownView";

const keys = "asdg";
const size = keys.length;
const places = [
  [3, 5],
  [51, 9],
  [6, 47],
  [44, 40],
];
type Point = { left: number; top: number };

function Preview({ id }: { id: string }) {
  const note = useNoteQuery(id);
  const body = note.data?.note.body ?? "";
  const vault = vaultOf(id);
  const render = useRenderQuery(body, vault);
  if (note.isError || render.isError) return <p role="alert">Preview unavailable</p>;
  if (!note.data || (body && !render.data)) return <p>Loading…</p>;
  return (
    <MarkdownView
      markdown={render.data?.markdown ?? ""}
      vault={vault}
      kind={note.data.note.file_kind}
      includes={render.data?.includes}
      showTitle={false}
      title={note.data.note.title}
    />
  );
}

interface Props {
  id: string;
  initial: "desk" | "list";
  native: boolean;
  close: () => void;
}
export function NoteDesk({ id, initial, native, close }: Props) {
  const { tabs, deskPositions } = useTabs();
  const notes = tabs.filter((t) => !isViewTab(t.id));
  if (!notes.length) notes.push({ id, title: id });
  const navigate = useNavigate();
  const [desk, setDesk] = useState(initial === "desk");
  const [list, setList] = useState(initial === "list");
  const [active, setActive] = useState(id);
  const picked = useRef(id);
  const [page, setPage] = useState(
    Math.floor(
      Math.max(
        0,
        notes.findIndex((t) => t.id === id),
      ) / size,
    ),
  );
  const [points, setPoints] = useState<Record<string, Point>>(() => Object.fromEntries(deskPositions));
  const drag = useRef<{ x: number; y: number } | null>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const start = Math.min(page * size, Math.floor(Math.max(0, notes.length - 1) / size) * size);
  const batch = notes.slice(start, start + size);
  const last = start + size >= notes.length;
  const wheel = useRef(0);
  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);
  useEffect(() => {
    dialog.current
      ?.querySelector<HTMLElement>(list ? ".work-choice" : ".front .work-handle")
      ?.focus({ preventScroll: true });
  }, [start, list, active]);
  function turn(delta: number) {
    if (delta > 0 ? last : start === 0) return;
    const index = start + delta * size;
    setPage(index / size);
    setActive(notes[index].id);
  }
  function focus(t: NoteTab) {
    close();
    if (t.id !== id) void navigate(tabRoute(t.id));
  }
  function choose(t: NoteTab) {
    if (!desk) {
      focus(t);
      return;
    }
    setActive(t.id);
    setList(false);
  }
  function move(t: NoteTab, left: number, top: number) {
    const point = {
      left: Math.max(0, Math.min(left, innerWidth - 140)),
      top: Math.max(0, Math.min(top, innerHeight - 104)),
    };
    deskPositions.set(t.id, point);
    setPoints((old) => ({ ...old, [t.id]: point }));
  }
  function key(e: KeyboardEvent) {
    if (e.nativeEvent.isComposing || e.keyCode === 229 || e.ctrlKey || e.altKey || e.metaKey) return;
    const k = e.key.toLowerCase();
    if (
      !list &&
      (e.target as HTMLElement).closest(
        ".work-body input, .work-body textarea, .work-body button, .work-body [contenteditable]",
      )
    )
      return;
    const slot = keys.indexOf(k);
    const index = batch.findIndex((t) => t.id === active);
    const current = batch[index];
    if (list && native && slot >= 0 && batch[slot]) choose(batch[slot]);
    else if (list && k.startsWith("arrow")) {
      const cards = [...dialog.current!.querySelectorAll<HTMLButtonElement>(".work-choice")];
      const index = cards.indexOf(document.activeElement as HTMLButtonElement);
      const step = ({ arrowup: -2, arrowdown: 2, arrowleft: -1, arrowright: 1 } as Record<string, number>)[k];
      if (!step) return;
      if (cards[index + step]) cards[index + step].focus();
      else turn(Math.sign(step));
    } else if ((list && k === "pagedown") || (list && native && k === "j")) turn(1);
    else if (list && (k === "pageup" || (native && k === "k"))) turn(-1);
    else if (list && (k === "home" || k === "end")) {
      const next = k === "home" ? 0 : Math.floor((notes.length - 1) / size);
      setPage(next);
      setActive(notes[next * size].id);
    } else if (native && !list && k === "f") {
      picked.current = active;
      setList(true);
    } else if (native && !list && current && e.shiftKey && ["h", "j", "k", "l"].includes(k)) {
      const box = dialog.current!.querySelector(".front")!.getBoundingClientRect();
      move(
        current,
        box.x + (k === "h" ? -32 : k === "l" ? 32 : 0),
        box.y + (k === "k" ? -32 : k === "j" ? 32 : 0),
      );
    } else if (native && !list && (k === "j" || k === "k"))
      dialog.current?.querySelector(".front .work-body")?.scrollBy(0, k === "j" ? 80 : -80);
    else return;
    e.preventDefault();
  }
  return (
    <dialog
      ref={dialog}
      className="work-dialog"
      aria-label={list ? "Open notes" : "Desk"}
      onCancel={(e) => {
        e.preventDefault();
        if (list && desk) {
          setActive(picked.current);
          setPage(
            Math.floor(
              Math.max(
                0,
                notes.findIndex((t) => t.id === picked.current),
              ) / size,
            ),
          );
          setList(false);
        } else close();
      }}
      onKeyDown={key}
      onWheel={(e) => {
        if (!list || Math.abs(e.deltaY) < 3 || Date.now() - wheel.current < 260) return;
        wheel.current = Date.now();
        turn(Math.sign(e.deltaY));
      }}
    >
      <div className={list ? "work-grid" : "work-desktop"}>
        {batch.map((t, i) => {
          const [x, y] = places[i];
          return (
            <section
              key={t.id}
              className={"work-window" + (active === t.id ? " front" : "")}
              style={
                list
                  ? undefined
                  : {
                      left: points[t.id] ? "min(" + points[t.id].left + "px, 100% - 140px)" : x + "%",
                      top: points[t.id] ? "min(" + points[t.id].top + "px, 100% - 44px)" : y + "%",
                    }
              }
              onPointerDown={() => {
                if (!list) setActive(t.id);
              }}
              onDoubleClick={(e) => {
                if (!list && !(e.target as Element).closest("a,button")) focus(t);
              }}
            >
              {list ? (
                <button className="work-choice" onClick={() => choose(t)}>
                  <strong>
                    {native ? keys[i].toUpperCase() + " · " : ""}
                    {t.title || t.id}
                  </strong>
                  <span>
                    <Excerpt id={t.id} />
                  </span>
                </button>
              ) : (
                <>
                  <button
                    className="work-handle"
                    title="Double-click or press Enter to focus"
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        focus(t);
                      }
                    }}
                    onDoubleClick={() => focus(t)}
                    onPointerDown={(e) => {
                      const box = e.currentTarget.parentElement!.getBoundingClientRect();
                      drag.current = { x: e.clientX - box.x, y: e.clientY - box.y };
                      e.currentTarget.setPointerCapture(e.pointerId);
                    }}
                    onPointerMove={(e) => {
                      if (drag.current && e.currentTarget.hasPointerCapture(e.pointerId))
                        move(t, e.clientX - drag.current.x, e.clientY - drag.current.y);
                    }}
                    onLostPointerCapture={() => (drag.current = null)}
                  >
                    {t.title || t.id}
                  </button>
                  <div className="work-body">
                    <Preview id={t.id} />
                  </div>
                </>
              )}
            </section>
          );
        })}
      </div>
      <nav>
        {!list && (
          <button
            onClick={() => {
              picked.current = active;
              setList(true);
            }}
          >
            {native ? "F · " : ""}Notes
          </button>
        )}
        <button disabled={!start} onClick={() => turn(-1)}>
          {list && native ? "K · " : ""}Previous
        </button>
        <span aria-live="polite">
          {start + 1}–{start + batch.length} / {notes.length}
        </span>
        <button disabled={last} onClick={() => turn(1)}>
          {list && native ? "J · " : ""}Next
        </button>
        {list ? (
          <button
            onClick={() => {
              setDesk(true);
              setList(false);
            }}
          >
            Desk
          </button>
        ) : (
          <button
            onClick={() => focus(batch.find((t) => t.id === active) ?? batch[0])}
            disabled={!batch.length}
          >
            Focus
          </button>
        )}
        <button onClick={close}>Close</button>
      </nav>
    </dialog>
  );
}

function Excerpt({ id }: { id: string }) {
  const note = useNoteQuery(id);
  return <>{note.data?.note.body.slice(0, 600) ?? (note.isError ? "Preview unavailable" : "Loading…")}</>;
}

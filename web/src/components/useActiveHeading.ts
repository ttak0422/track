import { type RefObject, useEffect, useState } from "react";
import { headingElementID, type TocEntry } from "./markdown/toc";
import type { NoteID } from "../types";

// Follow the main article only. Includes and floating previews can repeat a heading id.
export function useActiveHeading(
  railRef: RefObject<HTMLElement | null>,
  entries: TocEntry[],
  noteID: NoteID,
) {
  const [active, setActive] = useState<string>();

  useEffect(() => {
    const rail = railRef.current;
    const reader = rail?.closest(".reader");
    const article = rail?.closest(".note-layout")?.querySelector(".note-main .markdown-view");
    if (!reader || !article || entries.length < 2) return;

    const ids = new Map(entries.map(({ id }) => [headingElementID(id), id]));
    const headings = [...article.querySelectorAll<HTMLElement>(":is(h1,h2,h3,h4,h5,h6)[id]")]
      .filter((h) => h.closest(".markdown-view") === article && ids.has(h.id));
    if (!headings.length) return;

    function measure() {
      if (!reader) return;
      const edge = reader.getBoundingClientRect().top + Math.min(120, reader.clientHeight / 4);
      // The final section may be too short to reach the top of the viewport.
      let lo = 0;
      let hi = headings.length;
      if (reader.scrollTop > 0 && reader.scrollTop + reader.clientHeight >= reader.scrollHeight - 1) {
        lo = hi;
      }
      while (lo < hi) {
        const mid = (lo + hi) >>> 1;
        if (headings[mid].getBoundingClientRect().top <= edge) lo = mid + 1;
        else hi = mid;
      }
      setActive(ids.get(headings[Math.max(0, lo - 1)].id));
    }

    measure();
    reader.addEventListener("scroll", measure, { passive: true });
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
    observer?.observe(article);
    observer?.observe(reader);
    return () => {
      reader.removeEventListener("scroll", measure);
      observer?.disconnect();
    };
  }, [railRef, entries, noteID]);

  // Reveal an offscreen entry without scrolling the article or stealing keyboard focus.
  useEffect(() => {
    const link = railRef.current?.querySelector<HTMLElement>('.note-toc-entry[aria-current="location"]');
    const list = link?.parentElement;
    if (!link || !list || list.querySelector(":focus-visible")) return;
    const box = link.getBoundingClientRect();
    const view = list.getBoundingClientRect();
    if (box.top < view.top) list.scrollTop += box.top - view.top;
    else if (box.bottom > view.bottom) list.scrollTop += box.bottom - view.bottom;
  }, [railRef, active]);

  return active;
}

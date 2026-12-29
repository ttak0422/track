import { createPortal } from "react-dom";
import { ReadingPositionBoundary } from "../ReadingPositionBoundary";
import { type PointerEvent, type ReactNode, useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  clamp,
  constrainPreviewBounds,
  initialPreviewBounds,
  minPreviewHeight,
  type PreviewAnchor,
  type PreviewBounds,
  type PreviewResizeHandle,
  resizePreviewBounds,
} from "../preview/bounds";
import { InFloatingWindowContext } from "../preview/floatingStore";
import { previewBaseZIndex } from "../preview/stack";
import { TitleCopyButton } from "../TitleCopyButton";
import {
  IconArrowsLeftRight,
  IconChevronDown,
  IconChevronLeft,
  IconChevronRight,
  IconExternalLink,
  IconPin,
  IconX,
  RailIcon,
} from "../icons";

// The window's frame/behavior props, shared by the content wrappers (NoteWindow, MediaWindow).
export interface FloatingWindowControls {
  initialBounds: PreviewBounds;
  // While unpinned, re-place the window when its source link's rect changes (a fresh hover).
  reanchor?: PreviewAnchor;
  pinned: boolean;
  parked?: { left: HTMLElement | null; right: HTMLElement | null };
  initialCollapsed?: boolean;
  stackOrder: number;
  onActivate: () => void;
  onHold?: () => void;
  // Leaving the window releases a transient preview after its grace period.
  onLeave?: () => void;
  // Called once the user moves/resizes the preview. Note-link previews become kept; graph previews
  // detach their geometry while remaining transient.
  onDetach?: () => void;
  // Reports the live bounds/collapsed after every drag/resize/collapse, so a hover preview can hand its
  // kept window off to the floating layer at its current geometry.
  onBoundsChange?: (bounds: PreviewBounds, collapsed: boolean) => void;
  onClose: () => void;
  // Toggle pin: an unpinned window promotes (carrying its current bounds/collapsed); a pinned one unpins.
  onPinToggle: (bounds: PreviewBounds, collapsed: boolean) => void;
  // Navigate to the previewed content as a full page. Only set for content that has its own page (a
  // note); media embeds leave it undefined and the jump button is omitted.
  onJump?: () => void;
  // Trade the note this window shows with the note the page currently shows: the page's note takes
  // the window's place and the window's note becomes the page. Only set for a note window when there
  // is a page note to trade with, so the swap button appears just where it can do something.
  onSwap?: () => void;
}

interface FloatingWindowProps extends FloatingWindowControls {
  readingScope?: string;
  readingRevision?: string;
  title: string;
  // When set, the title gets a copy button in the chrome (a note title worth copying); media windows
  // leave it undefined and no button renders.
  copyTitle?: string;
  children: ReactNode;
}

interface DragState {
  pointerId: number;
  mode: "move" | PreviewResizeHandle;
  startX: number;
  startY: number;
  startBounds: PreviewBounds;
  detached: boolean;
}

// FloatingWindow is the draggable/resizable/collapsible chrome shared by hover previews and the pinned
// windows in the floating layer. Content (a note body or a media embed) is passed as children.
export function FloatingWindow({
  readingScope = "",
  readingRevision = "",
  title,
  copyTitle,
  initialBounds,
  reanchor,
  pinned,
  parked,
  initialCollapsed = false,
  stackOrder,
  onActivate,
  onHold,
  onLeave,
  onDetach,
  onBoundsChange,
  onClose,
  onPinToggle,
  onJump,
  onSwap,
  children,
}: FloatingWindowProps) {
  // Open at the floor height, not the viewport-based cap: the auto-fit effect below grows it to the
  // content immediately, so a short note opens small instead of flashing full-size then shrinking.
  const [bounds, setBounds] = useState(() => ({ ...initialBounds, height: minPreviewHeight }));
  const [collapsed, setCollapsed] = useState(initialCollapsed);
  const dragRef = useRef<DragState | null>(null);
  const asideRef = useRef<HTMLElement>(null);
  const chromeRef = useRef<HTMLDivElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  // Once the user resizes the window, stop auto-fitting its height to the content.
  const manualResizeRef = useRef(false);

  useEffect(() => {
    onBoundsChange?.(bounds, collapsed);
    // Report geometry only, not on every onBoundsChange identity change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bounds, collapsed]);

  // Auto-fit the height to the content: a preview with little to show shrinks to the old minimum instead
  // of opening needlessly tall, while a long note still fills up to the viewport-based cap
  // (initialBounds.height). Width is left alone. Re-runs as async content (images, math, an embedded
  // chart) settles, and stops once the user resizes the window by hand.
  useEffect(() => {
    if (collapsed || typeof ResizeObserver === "undefined") return;
    const aside = asideRef.current;
    const chrome = chromeRef.current;
    const body = bodyRef.current;
    const content = contentRef.current;
    if (!aside || !chrome || !body || !content) return;
    let shrinkTimer: number | undefined;
    const apply = (desired: number) => {
      setBounds((current) => {
        const height = clamp(desired, minPreviewHeight, initialBounds.height);
        return height === current.height ? current : constrainPreviewBounds({ ...current, height });
      });
    };
    const fit = () => {
      if (manualResizeRef.current) return;
      // Measure the content's own height (content.offsetHeight), not body.scrollHeight — scrollHeight is
      // at least the body's clientHeight, so a short note in a tall window would report the empty space
      // as content and never shrink. border-box height = aside border + chrome + body padding + content.
      const border = aside.offsetHeight - aside.clientHeight;
      const bodyStyle = getComputedStyle(body);
      const bodyPad = Number.parseFloat(bodyStyle.paddingTop) + Number.parseFloat(bodyStyle.paddingBottom);
      const desired = border + chrome.offsetHeight + bodyPad + content.offsetHeight;
      if (shrinkTimer !== undefined) {
        window.clearTimeout(shrinkTimer);
        shrinkTimer = undefined;
      }
      // Growing applies immediately so new content (a note that just loaded, a chart that just claimed
      // its reserved box) is never clipped. Shrinking is debounced: the note body and an embedded chart
      // each render behind their own async fetch, so the window briefly holds just a loading placeholder
      // before the real content lands — fitting to that immediately would flash the window down to the
      // minimum and snap back up a moment later. Waiting a beat lets a same-tick regrowth cancel the
      // shrink instead.
      if (desired >= aside.offsetHeight) {
        apply(desired);
        return;
      }
      // ponytail: 300ms is a heuristic covering a local note fetch + render, not a guarantee — a
      // slower fetch (a large note, a cold cache) can still shrink-then-grow once. Raise it, or drive
      // this off the content's own loading state instead of a timer, if that turns out not to be enough.
      shrinkTimer = window.setTimeout(() => {
        shrinkTimer = undefined;
        apply(desired);
      }, 300);
    };
    fit();
    const observer = new ResizeObserver(fit);
    observer.observe(content);
    return () => {
      observer.disconnect();
      if (shrinkTimer !== undefined) window.clearTimeout(shrinkTimer);
    };
  }, [collapsed, initialBounds.height]);

  useEffect(() => {
    if (!pinned && reanchor) {
      setBounds({ ...initialPreviewBounds(reanchor), height: minPreviewHeight });
    }
    // Re-place only when the anchor actually moves (a new hover), not on every render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reanchor?.linkLeft, reanchor?.linkRight, reanchor?.linkTop, reanchor?.linkBottom, pinned]);

  function startMove(event: PointerEvent<HTMLElement>) {
    startDrag(event, "move");
  }

  function startResize(handle: PreviewResizeHandle) {
    return (event: PointerEvent<HTMLElement>) => {
      // A manual resize locks the height; auto-fit no longer overrides the user's chosen size.
      manualResizeRef.current = true;
      startDrag(event, handle);
    };
  }

  function startDrag(event: PointerEvent<HTMLElement>, mode: DragState["mode"]) {
    event.preventDefault();
    event.stopPropagation();
    onActivate();
    onHold?.();
    dragRef.current = {
      pointerId: event.pointerId,
      mode,
      startX: event.clientX,
      startY: event.clientY,
      startBounds: bounds,
      detached: false,
    };
    event.currentTarget.setPointerCapture(event.pointerId);
  }

  function dragPreview(event: PointerEvent<HTMLElement>) {
    const drag = dragRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    const dx = event.clientX - drag.startX;
    const dy = event.clientY - drag.startY;
    if (!drag.detached && Math.abs(dx) + Math.abs(dy) > 4) {
      drag.detached = true;
      onDetach?.();
    }
    setBounds(
      drag.mode === "move"
        ? constrainPreviewBounds({
            ...drag.startBounds,
            left: drag.startBounds.left + dx,
            top: drag.startBounds.top + dy,
          })
        : resizePreviewBounds(drag.mode, drag.startBounds, dx, dy),
    );
  }

  function endDrag(event: PointerEvent<HTMLElement>) {
    const drag = dragRef.current;
    dragRef.current = null;
    if (!drag || drag.pointerId !== event.pointerId) return;
    event.currentTarget.releasePointerCapture(event.pointerId);
    // Pointer capture can deliver the release outside the window without another mouseleave.
    const rect = asideRef.current?.getBoundingClientRect();
    if (rect && (event.clientX < rect.left || event.clientX > rect.right ||
      event.clientY < rect.top || event.clientY > rect.bottom)) onLeave?.();
  }

  function lostCapture(event: PointerEvent<HTMLElement>) {
    const drag = dragRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    dragRef.current = null;
    onLeave?.();
  }

  // Hide the frame in place. Unmounting the body would lose scroll, media and chart state.
  const side = parked && (bounds.left + bounds.width / 2 < window.innerWidth / 2 ? "left" : "right");
  const edge = side && parked?.[side];
  const wasParked = useRef(false);
  useLayoutEffect(() => {
    if (wasParked.current && !side) {
      // The viewport may have shrunk while the preview was at the edge.
      setBounds(constrainPreviewBounds);
      asideRef.current?.querySelector<HTMLButtonElement>(".wiki-preview-toggle")?.focus({ preventScroll: true });
    }
    wasParked.current = !!side;
  }, [side]);

  const frame = (
    <aside
      ref={asideRef}
      inert={!!side}
      data-parked={side}
      className={`wiki-preview${pinned ? " pinned" : ""}${collapsed ? " collapsed" : ""}${onJump ? " with-jump" : ""}${onSwap ? " with-swap" : ""}`}
      onFocusCapture={onActivate}
      onMouseEnter={onHold}
      onMouseLeave={() => { if (!dragRef.current) onLeave?.(); }}
      onPointerDownCapture={onActivate}
      onLostPointerCapture={lostCapture}
      style={{
        left: bounds.left,
        top: bounds.top,
        width: bounds.width,
        height: collapsed ? "auto" : bounds.height,
        zIndex: previewBaseZIndex + stackOrder,
      }}
    >
      <div
        className="wiki-preview-chrome"
        ref={chromeRef}
        onPointerDown={startMove}
        onPointerMove={dragPreview}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
      >
        <button
          className="wiki-preview-toggle"
          type="button"
          onClick={() => setCollapsed((value) => !value)}
          onPointerDown={(event) => event.stopPropagation()}
          aria-expanded={!collapsed}
          aria-label={collapsed ? "Expand preview" : "Collapse preview"}
          title={collapsed ? "Expand" : "Collapse"}
        >
          <span className="wiki-preview-caret" aria-hidden="true"><RailIcon Icon={IconChevronDown} size={12} /></span>
        </button>
        <span className="wiki-preview-title">
          <span className="wiki-preview-title-text">{title}</span>
          {copyTitle ? <TitleCopyButton title={copyTitle} className="wiki-preview-copy" /> : null}
        </span>
        {onJump ? (
          <button
            className="wiki-preview-jump"
            type="button"
            onClick={onJump}
            onPointerDown={(event) => event.stopPropagation()}
            aria-label="Open as page"
            title="Open as page"
          >
            <JumpIcon />
          </button>
        ) : null}
        {onSwap ? (
          <button
            className="wiki-preview-swap"
            type="button"
            onClick={onSwap}
            onPointerDown={(event) => event.stopPropagation()}
            aria-label="Swap with the current note"
            title="Swap with page"
          >
            <SwapIcon />
          </button>
        ) : null}
        <button
          className={`wiki-preview-pin${pinned ? " active" : ""}`}
          type="button"
          onClick={() => onPinToggle(bounds, collapsed)}
          onPointerDown={(event) => event.stopPropagation()}
          aria-pressed={pinned}
          aria-label={pinned ? "Unpin preview" : "Pin preview"}
          title={pinned ? "Unpin" : "Pin"}
        >
          <PinIcon />
        </button>
        <button
          className="wiki-preview-close"
          type="button"
          onClick={onClose}
          onPointerDown={(event) => event.stopPropagation()}
          aria-label="Close preview"
        >
          <RailIcon Icon={IconX} size={15} />
        </button>
      </div>
      {collapsed ? null : (
        <div className="wiki-preview-body" ref={bodyRef}>
          <div ref={contentRef}>
            <ReadingPositionBoundary root={bodyRef} scope={readingScope} revision={readingRevision}>
            <InFloatingWindowContext.Provider value={true}>{children}</InFloatingWindowContext.Provider>
            </ReadingPositionBoundary>
          </div>
        </div>
      )}
      {collapsed
        ? null
        : (["w", "e", "n", "s", "nw", "ne", "sw", "se"] as const).map((handle) => (
            <button
              aria-label="Resize preview"
              className={`wiki-preview-resize wiki-preview-resize-${handle}`}
              key={handle}
              onPointerCancel={endDrag}
              onPointerDown={startResize(handle)}
              onPointerMove={dragPreview}
              onPointerUp={endDrag}
              title="Resize"
              type="button"
            />
          ))}
    </aside>
  );

  return (
    <>
      {frame}
      {edge && createPortal(
        <button
          className="preview-restore"
          type="button"
          title={`Restore ${title}`}
          aria-label={`Restore ${title}`}
          onClick={onActivate}
        >
          <RailIcon Icon={side === "left" ? IconChevronRight : IconChevronLeft} size={14} />
          <span>{title}</span>
        </button>,
        edge,
      )}
    </>
  );
}

function JumpIcon() {
  return <RailIcon Icon={IconExternalLink} size={15} />;
}

function SwapIcon() {
  return <RailIcon Icon={IconArrowsLeftRight} size={15} />;
}

function PinIcon() {
  return <RailIcon Icon={IconPin} size={15} />;
}

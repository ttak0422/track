// Positions use the rendered prose's UTF-16 text stream, not Markdown line numbers.
// Never guess between indistinguishable quotes after the document changes.
export interface Passage {
  start?: number;
  end?: number;
  quote: string;
  before: string;
  after: string;
  offset: number;
  etag: string;
}

export function prose(root: HTMLElement, source?: string) {
  const nodes: Text[] = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    if (
      !node.parentElement?.closest(
        ".note-title, .selection-copy, button, svg, style, script, textarea, [aria-hidden=true]",
      )
    )
      nodes.push(node);
  }
  const text = nodes.map((n) => n.data).join("");
  function capture(range: Range, etag: string): Passage | null {
    if (!root.contains(range.commonAncestorContainer)) return null;
    let start = -1,
      end = -1,
      offset = 0;
    for (const n of nodes) {
      if (range.intersectsNode(n)) {
        if (start < 0) start = offset + (range.startContainer === n ? range.startOffset : 0);
        end = offset + (range.endContainer === n ? range.endOffset : n.length);
      }
      offset += n.length;
    }
    const quote = text.slice(start, end);
    if (start < 0 || !quote.trim() || quote !== range.toString()) return null;
    // Keep context inside the boundary paragraphs. Editing an unrelated
    // paragraph ahead of a short quote must not invalidate it.
    const boundary = (node: Node, at: number, before: boolean) => {
      const block = (node instanceof Element ? node : node.parentElement)?.closest(
        "p,li,pre,h1,h2,h3,h4,h5,h6,td,th",
      );
      if (!block || !root.contains(block)) return 40;
      const edge = new Range();
      edge.selectNodeContents(block);
      if (before) edge.setEnd(node, at);
      else edge.setStart(node, at);
      return Math.min(40, edge.toString().length);
    };
    const before = text.slice(
      Math.max(0, start - boundary(range.startContainer, range.startOffset, true)),
      start,
    );
    const after = text.slice(end, end + boundary(range.endContainer, range.endOffset, false));
    return {
      quote,
      offset: start,
      etag,
      before: before.replace(/^[\uDC00-\uDFFF]/, ""),
      after: after.replace(/[\uD800-\uDBFF]$/, ""),
    };
  }
  function locate(p: Passage, etag: string) {
    if (!p.quote) return null;
    // Visual-mode selections are byte ranges of raw Markdown. Map their literal
    // runs back to the display, without including hidden delimiters.
    if (p.offset < 0 && source !== undefined && p.start !== undefined && p.end !== undefined) {
      const raw = new TextEncoder().encode(source);
      const decoder = new TextDecoder();
      let from = decoder.decode(raw.slice(0, p.start)).length;
      if (etag !== p.etag) {
        const pattern = p.before + p.quote + p.after;
        const at = source.indexOf(pattern);
        if (at < 0 || at !== source.lastIndexOf(pattern)) return null;
        from = at + p.before.length;
      }
      const to = from + p.quote.length;
      if (source.slice(from, to) !== p.quote) return null;
      const result = new Range();
      let found = false;
      for (const node of nodes) {
        if (!node.data.trim()) continue;
        const run = new Range();
        run.selectNodeContents(node);
        const span = literalSpan(run, source);
        if (!span || span.end <= from || span.start >= to) continue;
        if (!found) result.setStart(node, Math.max(0, from - span.start));
        result.setEnd(node, Math.min(node.length, to - span.start));
        found = true;
      }
      return found ? result : null;
    }
    let start = -1;
    if (
      etag === p.etag &&
      text.startsWith(p.quote, p.offset) &&
      text.slice(0, p.offset).endsWith(p.before) &&
      text.startsWith(p.after, p.offset + p.quote.length)
    )
      start = p.offset;
    else
      for (let i = text.indexOf(p.quote); i >= 0; i = text.indexOf(p.quote, i + 1)) {
        const end = i + p.quote.length;
        if (!text.slice(0, i).endsWith(p.before) || !text.startsWith(p.after, end)) continue;

        if (start >= 0) return null;
        start = i;
      }
    if (start < 0) return null;
    const r = new Range();
    let offset = 0;
    const end = start + p.quote.length;
    for (const n of nodes) {
      if (start >= offset && start < offset + n.length) r.setStart(n, start - offset);
      if (end > offset && end <= offset + n.length) {
        r.setEnd(n, end - offset);
        return r;
      }
      offset += n.length;
    }
    return null;
  }
  return { capture, locate };
}

// Only replace an unambiguous literal span of the selected source block.
// Never serialize a rendered subtree over the user's Markdown.
export function literalSpan(range: Range, source: string) {
  const parent = range.startContainer.parentElement;
  const block = parent?.closest<HTMLElement>("[data-copy-line-start]");
  if (
    !block ||
    !block.contains(range.endContainer) ||
    range.startContainer !== range.endContainer ||
    range.startContainer.nodeType !== Node.TEXT_NODE
  )
    return null;
  const node = range.startContainer;
  const first = Number(block.dataset.copyLineStart),
    last = Number(block.dataset.copyLineEnd);
  const lines = source.split("\n");
  const base = first > 1 ? lines.slice(0, first - 1).join("\n").length + 1 : 0;
  const raw = lines.slice(first - 1, last).join("\n");
  const part = node.textContent ?? "";
  if (!part || !range.toString().trim()) return null;
  let from = raw.indexOf(part);
  const link = parent?.closest("a");
  if (link) {
    const token = "|" + part + "]]";
    const label = raw.indexOf(token);
    if (label !== -1 && label === raw.lastIndexOf(token)) from = label + 1;
    else if (
      raw.includes("[" + part + "](") &&
      raw.indexOf("[" + part + "](") === raw.lastIndexOf("[" + part + "](")
    )
      from = raw.indexOf("[" + part + "](") + 1;
    else return null;
  } else if (from < 0) return null;
  else if (from !== raw.lastIndexOf(part)) {
    const marker = parent?.closest("strong") ? "**" : parent?.closest("em") ? "*" : "";
    const wrapped = marker + part + marker;
    if (!marker || raw.indexOf(wrapped) < 0 || raw.indexOf(wrapped) !== raw.lastIndexOf(wrapped)) return null;
    from = raw.indexOf(wrapped) + marker.length;
  }
  const start = base + from + range.startOffset,
    end = base + from + range.endOffset;
  if (source.slice(start, end) !== range.toString()) return null;
  return { start, end };
}

// Positions use the rendered prose's UTF-16 text stream, not Markdown line numbers.
// Never guess between indistinguishable quotes after the document changes.
export interface Passage {
  quote: string;
  before: string;
  after: string;
  offset: number;
  etag: string;
}

export function prose(root: HTMLElement) {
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

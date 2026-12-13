export interface DeskState {
  left?: number;
  top?: number;
  width?: number;
  height?: number;
  scroll?: number;
}
const key = (id: string) => "track.desk.1." + id;
export function readDesk(id: string): DeskState {
  try {
    const state = JSON.parse(localStorage.getItem(key(id)) ?? "{}");
    return Object.fromEntries(
      Object.entries(state).filter(
        ([k, v]) => ["left", "top", "width", "height", "scroll"].includes(k) && Number.isFinite(v),
      ),
    );
  } catch {
    return {};
  }
}
export function saveDesk(id: string, patch: DeskState) {
  try {
    localStorage.setItem(key(id), JSON.stringify({ ...readDesk(id), ...patch }));
  } catch {
    /* Storage is optional. */
  }
}
export function fuzzyScore(title: string, query: string) {
  const text = title.normalize("NFKC").toLowerCase();
  let cursor = 0,
    cost = 0;
  for (const char of query.normalize("NFKC").toLowerCase().replace(/\s/g, "")) {
    const at = text.indexOf(char, cursor);
    if (at < 0) return Infinity;
    cost += at - cursor;
    cursor = at + char.length;
  }
  return cost;
}

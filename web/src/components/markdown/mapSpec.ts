import type { Element, Root } from "hast";
import { visit } from "unist-util-visit";
import { wikiLinks } from "./wikiLinks";

declare module "hast" {
  interface ElementData {
    mapPlaces?: string;
  }
}

export type MapType = "roadmap" | "satellite" | "hybrid" | "terrain";

interface Point {
  lat: number;
  long: number;
}

interface MapMarker extends Point {
  type: string;
  target: string;
  display: string;
  description: string;
}

export interface MapFenceProps extends Point {
  zoom: number;
  type: MapType;
  markers: MapMarker[];
  fitMarkers?: boolean;
}

function point(latitude?: string, longitude?: string): Point | null {
  if (!latitude?.trim() || !longitude?.trim()) return null;
  const lat = Number(latitude);
  const long = Number(longitude);
  return Math.abs(lat) <= 90 && Math.abs(long) <= 180 ? { lat, long } : null;
}

function place(value: string): [string, Point] | null {
  const parts = value.split(",");
  const name = parts[0].trim();
  if (parts.length !== 3 || !name || name.startsWith("@")) return null;
  const position = point(parts[1], parts[2]);
  return position && [name, position];
}

// Read only actual map code nodes. A Markdown example, preview or included note
// has its own scope and cannot silently redirect another map's markers.
export function rehypeMapPlaces() {
  return (tree: Root) => {
    const maps: Element[] = [];
    const places = new Map<string, Point | null>();
    visit(tree, "element", (node) => {
      const classes = node.properties.className;
      if (node.tagName !== "code" || !Array.isArray(classes) ||
          !classes.some((c) => String(c).toLowerCase() === "language-map") || String(node.data?.meta ?? "").trim()) return;
      maps.push(node);
      for (const child of node.children) {
        if (child.type !== "text") continue;
        for (const line of child.value.split(/\r?\n/)) {
          const match = line.match(/^\s*place:\s*(.*)$/);
          const entry = match && place(match[1]);
          if (!entry) continue;
          const [name, position] = entry;
          const previous = places.get(name);
          if (previous === undefined) places.set(name, position);
          else if (previous?.lat !== position.lat || previous?.long !== position.long) places.set(name, null);
        }
      }
    });
    if (maps.length < 2 || !places.size) return;
    // A stable primitive keeps MapBlock memoized while a wiki-link preview opens.
    const shared = [...places].flatMap(([name, p]) => p ? [[name, p.lat, p.long].join(",")] : []).join("\n");
    for (const map of maps) (map.data ??= {}).mapPlaces = shared;
  };
}

function reference(value: string, places: Map<string, Point>): Point | undefined {
  return value.startsWith("@") ? places.get(value.slice(1).trim()) : undefined;
}

function parseMarker(value: string, places: Map<string, Point>): MapMarker | null {
  const fields = value.match(/^([^,]+),\s*([^,]+),\s*(.*)$/);
  if (!fields) return null;
  const [, kind, first, rest] = fields;
  const coords = first.startsWith("@") ? null : rest.match(/^([^,]+),\s*(.*)$/);
  const position = coords ? point(first, coords[1]) : reference(first, places);
  if (!position || !kind.trim()) return null;
  const content = coords ? coords[2] : rest;
  const link = wikiLinks(content)[0];
  if (!link || link.start !== 0) return null;
  const tail = content.slice(link.end).match(/^\s*,\s*(.*)$/);
  if (!tail) return null;
  return { type: kind.trim(), ...position, target: link.target, display: link.alias || link.target, description: tail[1] };
}

export function parseMapFence(body: string, shared = ""): MapFenceProps | null {
  const values = new Map<string, string>();
  const places = new Map<string, Point>();
  const markerLines: string[] = [];
  for (const line of body.split(/\r?\n/)) {
    if (!line.trim()) continue;
    const match = line.match(/^\s*(lat|long|center|zoom|type|place|marker):\s*(.*?)\s*$/);
    if (!match) return null;
    const [, key, value] = match;
    if (key === "marker") {
      markerLines.push(value);
    } else if (key === "place") {
      const entry = place(value);
      if (!entry || places.has(entry[0])) return null;
      places.set(...entry);
    } else {
      if (values.has(key) || !value) return null;
      values.set(key, value);
    }
  }
  if (shared && body.includes("@")) {
    for (const line of shared.split("\n")) {
      const entry = place(line);
      if (entry && !places.has(entry[0])) places.set(...entry);
    }
  }
  const markers: MapMarker[] = [];
  for (const line of markerLines) {
    const marker = parseMarker(line, places);
    if (!marker) return null;
    markers.push(marker);
  }

  const explicit = values.has("lat") || values.has("long");
  const center = values.get("center");
  if (explicit && center) return null;
  const position = explicit ? point(values.get("lat"), values.get("long")) : center ? reference(center, places) : markers[0];
  const zoom = Number(values.get("zoom") ?? 10);
  const type = values.get("type") ?? "roadmap";
  if (!position || !Number.isInteger(zoom) || zoom < 0 || zoom > 19) return null;
  if (type !== "roadmap" && type !== "satellite" && type !== "hybrid" && type !== "terrain") return null;
  const result: MapFenceProps = { lat: position.lat, long: position.long, zoom, type, markers };
  if (!explicit && !center && !values.has("zoom") && markers.length > 1) result.fitMarkers = true;
  return result;
}

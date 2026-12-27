import { render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import * as L from "leaflet";
import { MarkdownView } from "../MarkdownView";
import { MapFence, parseMapFence } from "./MapFence";

vi.mock("leaflet", () => ({
  map: vi.fn(() => {
    throw new Error("map unavailable");
  }),
  tileLayer: vi.fn(),
  marker: vi.fn(),
  divIcon: vi.fn(),
}));

vi.mock("../preview/WikiLink", () => ({ WikiLink: ({ target, display }: { target: string; display: string }) => <a href={target}>{display}</a> }));

describe("parseMapFence", () => {
  it("parses body fields and repeated markers with wiki links", () => {
    expect(parseMapFence("lat: 29.245\nlong: 50.31\nzoom: 11\ntype: satellite\nmarker: default,29.245,50.31,[[カーグ島|島]], 港, 石油\nmarker: default,0,0,[[Zero]], ")).toEqual({
      lat: 29.245, long: 50.31, zoom: 11, type: "satellite",
      markers: [
        { type: "default", lat: 29.245, long: 50.31, target: "カーグ島", display: "島", description: "港, 石油" },
        { type: "default", lat: 0, long: 0, target: "Zero", display: "Zero", description: "" },
      ],
    });
    expect(parseMapFence("lat: 0\nlong: 0")).toEqual({ lat: 0, long: 0, zoom: 10, type: "roadmap", markers: [] });
  });

  it("accepts bracketed marker titles and aliases without swallowing the description", () => {
    const map = parseMapFence("lat: 0\nlong: 0\nmarker: default,0,0,[[[test]]], first\nmarker: default,1,2,[[Plan [draft]|review [now]]], details, later");
    expect(map?.markers).toEqual([
      { type: "default", lat: 0, long: 0, target: "[test]", display: "[test]", description: "first" },
      { type: "default", lat: 1, long: 2, target: "Plan [draft]", display: "review [now]", description: "details, later" },
    ]);
    for (const marker of ["[[a]b]], bad", "[[Plan [draft]], bad", "[[Good]] trailing, bad"]) {
      expect(parseMapFence(`lat: 0\nlong: 0\nmarker: default,0,0,${marker}`)).toBeNull();
    }
  });

  it("resolves a named center and forward references alongside direct coordinates", () => {
    expect(parseMapFence([
      "center: @駅 前", "marker: train, @駅 前, [[Station|駅]], East, exit 2",
      "marker: flag, -1.2, 40, [[Stop]], ", "place: 駅 前, 0, -180",
    ].join("\r\n"))).toEqual({
      lat: 0, long: -180, zoom: 10, type: "roadmap",
      markers: [
        { type: "train", lat: 0, long: -180, target: "Station", display: "駅", description: "East, exit 2" },
        { type: "flag", lat: -1.2, long: 40, target: "Stop", display: "Stop", description: "" },
      ],
    });
  });

  it("infers the first point and fits multiple markers unless a center or zoom is set", () => {
    const first = "marker: park, 51.2, -1, [[First]], Trees";
    const both = first + "\nmarker: cafe, 50, -2, [[Second]], Coffee";
    expect(parseMapFence(first)).toMatchObject({ lat: 51.2, long: -1, zoom: 10 });
    expect(parseMapFence(first)?.fitMarkers).toBeUndefined();
    expect(parseMapFence(both)?.fitMarkers).toBe(true);
    expect(parseMapFence(both + "\nzoom: 0")?.fitMarkers).toBeUndefined();
    expect(parseMapFence(both + "\nlat: 0\nlong: 0")?.fitMarkers).toBeUndefined();
    expect(parseMapFence(both + "\nplace: town, 0, 0\ncenter: @town")?.fitMarkers).toBeUndefined();
  });

  it("rejects malformed or ambiguous locations instead of guessing", () => {
    const base = "place: Stop, 10, 20\nmarker: train, @Stop, [[Station]], Main";
    for (const extra of [
      "center: @stop", "center: Stop", "center: @Stop\nlat: 0\nlong: 0", "lat: 0", "long: 0",
      "place: Stop, 10, 20", "place: @Stop, 10, 20", "place: , 1, 2", "place: X, 1, 2, 3",
      "place: X, , 2", "place: X, 1, NaN", "place: X, -91, 0", "place: X, 0, -181",
      "marker: default, @Unknown, [[Y]], test", "marker: park, @Stop, 20, [[Y]], test",
    ]) expect(parseMapFence(base + "\n" + extra), extra).toBeNull();
    expect(parseMapFence("place: Stop, 10, 20")).toBeNull();
  });

  it("rejects old syntax, missing fields, duplicates and invalid coordinates", () => {
    for (const body of ["", ":lat 1 :lon 2", "lat: 1", "lat: \nlong: 2", "lat: 91\nlong: 0", "lat: 1\nlong: 181", "lat: 1\nlong: 2\nlat: 3", "lat: 1\nlong: 2\nzoom: -1", "lat: 1\nlong: 2\ntype: streets", "lat: 1\nlong: 2\nmarker: default,NaN,0,[[X]], bad", "lat: 1\nlong: 2\nmarker: default,0,0,<script>, bad"]) {
      expect(parseMapFence(body), body).toBeNull();
    }
  });
});

describe("MapFence", () => {
  it("falls back to a link when Leaflet cannot render", async () => {
    render(<MapFence lat={1} long={2} zoom={10} type="roadmap" markers={[]} />);
    await waitFor(() => expect(screen.getByRole("link", { name: "Open map" })).toBeInTheDocument());
  });
});

it("keeps the marker links mounted when a preview rerenders the note", async () => {
  const remove = vi.fn();
  const invalidateSize = vi.fn();
  let container: HTMLElement;
  vi.mocked(L.map).mockImplementationOnce((element) => {
    container = element as HTMLElement;
    const map = { setView: () => map, remove, invalidateSize };
    return map as unknown as L.Map;
  });
  vi.mocked(L.tileLayer).mockImplementation(() => {
    const layer = { on: () => layer, addTo: () => layer };
    return layer as unknown as L.TileLayer;
  });
  vi.mocked(L.marker).mockImplementation(() => {
    const marker = { addTo: () => marker, getElement: () => undefined, bindPopup: (element: HTMLElement) => { container.append(element); return marker; } };
    return marker as unknown as L.Marker;
  });
  const markdown = [
    "```map", "lat: 0", "long: 0",
    "marker: default,0,0,[[Place|島]], <img src=x onerror=alert(1)>",
    "marker: default,1,2,[[Other]], second", "```",
  ].join("\n");
  const view = render(<MarkdownView markdown={markdown} />);
  const link = await screen.findByRole("link", { name: "島" });
  expect(link).toHaveAttribute("href", "Place");
  expect(screen.getByRole("link", { name: "Other" })).toBeInTheDocument();
  expect(screen.getByText("<img src=x onerror=alert(1)>")).toBeInTheDocument();
  expect(view.container.querySelector("img")).toBeNull();
  await waitFor(() => expect(invalidateSize).toHaveBeenCalled());
  link.focus();
  view.rerender(<MarkdownView markdown={markdown} />);
  expect(remove).not.toHaveBeenCalled();
  expect(link).toHaveFocus();
  view.rerender(<MarkdownView markdown={markdown.replace("lat: 0", "lat: 91")} />);
  expect(view.container.querySelector(".map-fence")).toBeNull();
  expect(view.container.querySelector(".code-block")).toHaveTextContent("lat: 91");
  view.unmount();
  expect(remove).toHaveBeenCalledOnce();
});

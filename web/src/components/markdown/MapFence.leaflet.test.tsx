import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import * as L from "leaflet";
import { afterEach, expect, it, vi } from "vitest";
import { MarkdownView } from "../MarkdownView";

vi.mock("../preview/WikiLink", () => ({ WikiLink: ({ target, display }: { target: string; display: string }) => <a href={target}>{display}</a> }));

afterEach(() => vi.restoreAllMocks());

function fence(...lines: string[]) {
  return ["```map", ...lines, "```"].join("\n");
}

it("fits a real Leaflet map and opens a marker from the keyboard without interpreting its text as HTML", async () => {
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(540);
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(360);
  const fit = vi.spyOn(L.Map.prototype, "fitBounds");
  const markdown = fence(
    "place: West, 2, 179.9",
    "marker: train, @West, [[Transit##West|Station]], <img src=x onerror=alert(1)>",
    "marker: park, 2.2, -179.9, [[Park]], Picnic",
  );
  const view = render(<MarkdownView markdown={markdown} />);
  const station = await screen.findByRole("button", { name: "Station (train)" });
  const park = screen.getByRole("button", { name: "Park (park)" });
  expect(fit).toHaveBeenCalledWith([[2, 179.9], [2.2, 180.1]], { padding: [32, 32], maxZoom: 16 });
  expect(station).toHaveAttribute("tabindex", "0");
  await waitFor(() => expect(station.querySelector("svg")).toHaveAttribute("aria-hidden", "true"));
  expect(park.querySelector("svg")?.innerHTML).not.toEqual(station.querySelector("svg")?.innerHTML);
  fireEvent.keyPress(station, { key: "Enter", keyCode: 13, charCode: 13 });
  expect(await screen.findByRole("link", { name: "Station" })).toHaveAttribute("href", "Transit##West");
  expect(screen.getByText("<img src=x onerror=alert(1)>")).toBeInTheDocument();
  expect(view.container.querySelector(".leaflet-popup img")).toBeNull();
});

it("uses fixed SVGs for supported types and the same safe pin for any other type", async () => {
  const kinds = ["default", "building", "cafe", "camera", "flag", "park", "train", "__proto__", "<img src=x>", "https://invalid.example/icon.svg"];
  const view = render(<MarkdownView markdown={fence(
    "lat: 0", "long: 0",
    ...kinds.map((kind, i) => "marker: " + kind + ", 0, " + i + ", [[Stop " + i + "]], Visit"),
  )} />);
  await waitFor(() => expect(view.container.querySelectorAll(".map-fence-marker svg")).toHaveLength(kinds.length));
  const markers = [...view.container.querySelectorAll(".map-fence-marker")];
  const paths = markers.map((m) => m.querySelector("svg")?.innerHTML);
  expect(new Set(paths.slice(0, 7)).size).toBe(7);
  for (const path of paths.slice(7)) expect(path).toBe(paths[0]);
  expect(view.container.querySelector(".map-fence-marker img, [src*='invalid.example']")).toBeNull();
  for (const marker of markers.slice(7)) expect(marker).toHaveAccessibleName(/map pin/);
});

it("shares explicit locations across real map fences in one note only, including forward references", async () => {
  const use = fence("marker: cafe, @Square, [[Market]], Lunch");
  const define = fence("place: Square, 0, 0", "center: @Square");
  const example = ["````markdown", define.replace("0, 0", "1, 2"), "````"].join("\n");
  const withMeta = define.replace("```map", "```map title").replace("0, 0", "3, 4");
  const markdown = [use, example, withMeta, define].join("\n\n");
  const view = render(<MarkdownView markdown={markdown} />);
  const marker = await screen.findByRole("button", { name: "Market (cafe)" });
  expect(screen.getAllByRole("region", { name: "Map" })).toHaveLength(2);
  marker.focus();
  view.rerender(<MarkdownView markdown={markdown} />);
  expect(marker).toHaveFocus();
  const other = render(<MarkdownView markdown={use} />);
  expect(within(other.container).queryByRole("region", { name: "Map" })).toBeNull();
  expect(other.container.querySelector(".code-block")).toHaveTextContent("@Square");
  view.rerender(<MarkdownView markdown={use} />);
  expect(view.container.querySelector(".map-fence")).toBeNull();
});

it("resolves identical definitions and keeps conflicting definitions local", () => {
  const use = fence("center: @Square");
  const define = fence("place: Square, 0, 0", "center: @Square");
  const view = render(<MarkdownView markdown={[define, use, define].join("\n\n")} />);
  expect(screen.getAllByRole("region", { name: "Map" })).toHaveLength(3);
  view.rerender(<MarkdownView markdown={[define, use, define.replace("0, 0", "2, 3")].join("\n\n")} />);
  expect(screen.getAllByRole("region", { name: "Map" })).toHaveLength(2);
  expect(view.container.querySelector(".code-block")).toHaveTextContent("center: @Square");
});

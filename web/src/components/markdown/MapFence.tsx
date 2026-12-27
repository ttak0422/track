import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { WikiLink } from "../preview/WikiLink";
import { IconBuilding, IconCamera, IconCoffee, IconFlag, IconMapPin, IconTrain, IconTrees, RailIcon } from "../icons";
import type { MapFenceProps, MapType } from "./mapSpec";
import "leaflet/dist/leaflet.css";

export { parseMapFence } from "./mapSpec";
export type { MapFenceProps, MapType } from "./mapSpec";

const markerIcons = new Map([
  ["building", IconBuilding], ["cafe", IconCoffee], ["camera", IconCamera],
  ["flag", IconFlag], ["park", IconTrees], ["train", IconTrain],
]);

interface MarkerElements {
  icon: HTMLElement;
  popup: HTMLElement;
  marker: MapFenceProps["markers"][number];
}

export function MapFence({ lat, long, zoom, type, markers, fitMarkers }: MapFenceProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [failed, setFailed] = useState(false);
  const [elements, setElements] = useState<MarkerElements[]>([]);

  useEffect(() => {
    setFailed(false);
    setElements([]);
    let cancelled = false;
    let map: import("leaflet").Map | undefined;
    let observer: ResizeObserver | undefined;
    async function renderMap() {
      try {
        const L = await import("leaflet");
        if (cancelled || !containerRef.current) return;
        map = L.map(containerRef.current, { attributionControl: true });
        // Keep nearby points on opposite sides of the date line in the same world copy.
        const points: [number, number][] = markers.map((m) => [
          m.lat, fitMarkers ? m.long + 360 * Math.round((long - m.long) / 360) : m.long,
        ]);
        if (fitMarkers) map.fitBounds(points, { padding: [32, 32], maxZoom: 16 });
        else map.setView([lat, long], zoom);
        const layers = tileLayers(L, type);
        layers.base.on("tileerror", () => { if (!cancelled) setFailed(true); });
        layers.base.addTo(map);
        if (layers.overlay) layers.overlay.addTo(map);
        const containers = markers.map((marker, index) => {
          const popup = document.createElement("div");
          const icon = document.createElement("span");
          const label = marker.display + " (" + (markerIcons.has(marker.type) ? marker.type : "map pin") + ")";
          const layer = L.marker(points[index], {
            title: label,
            alt: label,
            icon: L.divIcon({ className: "map-fence-marker", html: icon, iconSize: [28, 28], popupAnchor: [0, -14] }),
          }).addTo(map!).bindPopup(popup);
          layer.getElement()?.setAttribute("aria-label", label);
          return { marker, icon, popup };
        });
        setElements(containers);
        // Leaflet freezes its pixel size at construction; if the container reaches its final
        // layout width a frame later (sidebar, popup, font swap), tiles come out offset or gray
        // until the size is re-read. Sync once, then follow resizes.
        requestAnimationFrame(() => { if (!cancelled) map?.invalidateSize(); });
        if (typeof ResizeObserver !== "undefined" && containerRef.current) {
          const target = containerRef.current;
          observer = new ResizeObserver(() => { if (!cancelled) map?.invalidateSize(); });
          observer.observe(target);
        }
      } catch {
        if (!cancelled) setFailed(true);
      }
    }
    void renderMap();
    return () => {
      cancelled = true;
      observer?.disconnect();
      map?.remove();
    };
  }, [lat, long, zoom, type, markers, fitMarkers]);

  const href = `https://www.openstreetmap.org/?mlat=${encodeURIComponent(lat)}&mlon=${encodeURIComponent(long)}#map=${zoom}/${lat}/${long}`;
  return <>
    <div className="map-fence" hidden={failed} ref={containerRef} role="region" aria-label="Map" />
    {failed && <a className="md-link map-fence-fallback" href={href} target="_blank" rel="noreferrer noopener">Open map</a>}
    {elements.map(({ icon, marker }, index) =>
      createPortal(<RailIcon Icon={markerIcons.get(marker.type) ?? IconMapPin} />, icon, "icon-" + index))}
    {elements.map(({ popup, marker }, index) => createPortal(<>
      <WikiLink target={marker.target} display={marker.display} />
      {marker.description && <p>{marker.description}</p>}
    </>, popup, "popup-" + index))}
  </>;
}

function tileLayers(L: typeof import("leaflet"), type: MapType) {
  const osm = "© OpenStreetMap contributors";
  const esri = "Tiles © Esri";
  if (type === "roadmap") return { base: L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png", { attribution: osm }) };
  const imagery = L.tileLayer("https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}", { attribution: `${esri}, © OpenStreetMap contributors` });
  if (type === "hybrid") {
    return {
      base: imagery,
      overlay: L.tileLayer("https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}", { attribution: esri }),
    };
  }
  if (type === "satellite") return { base: imagery };
  return { base: L.tileLayer("https://server.arcgisonline.com/ArcGIS/rest/services/World_Topo_Map/MapServer/tile/{z}/{y}/{x}", { attribution: esri }) };
}

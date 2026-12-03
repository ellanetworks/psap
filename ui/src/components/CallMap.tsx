import { useEffect, useRef } from "react";
import { Box } from "@mui/material";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import type { Shape } from "@/queries/calls";
import { outline } from "@/utils/shapes";

const TILE_URL = "https://tile.openstreetmap.org/{z}/{x}/{y}.png";
const ATTRIBUTION =
  '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors';
export const NETWORK_COLOR = "#C62828";
export const HANDSET_COLOR = "#1565C0";

export interface Handset {
  latitude: number;
  longitude: number;
  radius: number | null;
}

export default function CallMap({
  shapes,
  handset,
  fitKey,
}: {
  shapes: Shape[];
  handset?: Handset | null;
  fitKey: string;
}) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const layer = useRef<L.FeatureGroup | null>(null);
  const fitted = useRef<string | null>(null);

  useEffect(() => {
    if (!container.current) return;
    const m = L.map(container.current, { zoomControl: true });
    L.tileLayer(TILE_URL, {
      attribution: ATTRIBUTION,
      maxZoom: 19,
      referrerPolicy: "strict-origin-when-cross-origin",
    }).addTo(m);
    L.control.scale().addTo(m);
    layer.current = L.featureGroup().addTo(m);
    map.current = m;
    fitted.current = null;
    return () => {
      m.remove();
      map.current = null;
    };
  }, []);

  useEffect(() => {
    const m = map.current;
    const group = layer.current;
    if (!m || !group) return;
    group.clearLayers();
    const bounds = L.latLngBounds([]);
    for (const s of shapes) {
      const o = outline(s);
      if (!o) continue;
      const style = { color: NETWORK_COLOR, weight: 2, fillOpacity: 0.15 };
      if (o.kind === "circle") {
        const radius = Math.max(o.radius, 1);
        L.circle(o.at, { ...style, radius }).addTo(group);
        bounds.extend(L.latLng(o.at).toBounds(2 * radius));
      } else if (o.kind === "polygon") {
        L.polygon(o.points, style).addTo(group);
        bounds.extend(L.latLngBounds(o.points));
      }
      if (o.kind === "point") bounds.extend(o.at);
      if (o.kind !== "polygon") {
        L.circleMarker(o.at, {
          radius: 5,
          color: NETWORK_COLOR,
          fillOpacity: 1,
        }).addTo(group);
      }
    }
    if (handset) {
      const at: L.LatLngExpression = [handset.latitude, handset.longitude];
      const radius = Math.max(handset.radius ?? 0, 1);
      L.circle(at, {
        color: HANDSET_COLOR,
        weight: 2,
        fillOpacity: 0.15,
        radius,
      }).addTo(group);
      bounds.extend(L.latLng(at).toBounds(2 * radius));
      L.circleMarker(at, {
        radius: 5,
        color: HANDSET_COLOR,
        fillOpacity: 1,
      }).addTo(group);
    }
    if (fitted.current !== fitKey && bounds.isValid()) {
      fitted.current = fitKey;
      m.fitBounds(bounds.pad(0.5), { maxZoom: 17 });
    }
  }, [shapes, handset, fitKey]);

  return (
    <Box
      ref={container}
      component="section"
      aria-label="Map of the location"
      sx={{
        height: 320,
        borderRadius: 1,
        bgcolor: "backgroundSubtle",
        "& .leaflet-container": { font: "inherit" },
      }}
    />
  );
}

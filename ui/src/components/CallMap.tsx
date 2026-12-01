import { useEffect, useRef } from "react";
import { Box } from "@mui/material";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import type { Shape } from "@/queries/calls";
import { outline } from "@/utils/shapes";

const TILE_URL = "https://tile.openstreetmap.org/{z}/{x}/{y}.png";
const ATTRIBUTION =
  '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors';
const COLOR = "#C62828";

export default function CallMap({
  shapes,
  fitKey,
}: {
  shapes: Shape[];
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
    for (const s of shapes) {
      const o = outline(s);
      if (!o) continue;
      const style = { color: COLOR, weight: 2, fillOpacity: 0.15 };
      if (o.kind === "circle") {
        L.circle(o.at, { ...style, radius: Math.max(o.radius, 1) }).addTo(
          group,
        );
      } else if (o.kind === "polygon") {
        L.polygon(o.points, style).addTo(group);
      }
      if (o.kind !== "polygon") {
        L.circleMarker(o.at, {
          radius: 5,
          color: COLOR,
          fillOpacity: 1,
        }).addTo(group);
      }
    }
    const bounds = group.getBounds();
    if (fitted.current !== fitKey && bounds.isValid()) {
      fitted.current = fitKey;
      m.fitBounds(bounds.pad(0.5), { maxZoom: 17 });
    }
  }, [shapes, fitKey]);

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

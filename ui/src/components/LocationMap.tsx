import { useEffect, useRef } from "react";
import { Box } from "@mui/material";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import type { AMLReport } from "@/queries/aml";

const TILE_URL = "https://tile.openstreetmap.org/{z}/{x}/{y}.png";
const ATTRIBUTION =
  '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors';
const COLOR = "#C62828";

export default function LocationMap({ report }: { report: AMLReport }) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const layer = useRef<L.LayerGroup | null>(null);
  const fitted = useRef<number | null>(null);

  useEffect(() => {
    if (!container.current) return;
    const m = L.map(container.current, { zoomControl: true });
    L.tileLayer(TILE_URL, {
      attribution: ATTRIBUTION,
      maxZoom: 19,
      referrerPolicy: "strict-origin-when-cross-origin",
    }).addTo(m);
    L.control.scale().addTo(m);
    layer.current = L.layerGroup().addTo(m);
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
    if (!m || !group || report.latitude === null || report.longitude === null)
      return;
    const center: L.LatLngTuple = [report.latitude, report.longitude];
    group.clearLayers();
    if (report.radius !== null) {
      L.circle(center, {
        radius: Math.max(report.radius, 1),
        color: COLOR,
        weight: 2,
        fillOpacity: 0.2,
      }).addTo(group);
    }
    L.circleMarker(center, {
      radius: 5,
      color: COLOR,
      fillOpacity: 1,
    }).addTo(group);
    if (fitted.current !== report.id) {
      fitted.current = report.id;
      m.fitBounds(
        L.latLng(center).toBounds(Math.max((report.radius ?? 0) * 2.5, 200)),
      );
    }
  }, [report]);

  return (
    <Box
      ref={container}
      component="section"
      aria-label="Map of the location"
      sx={{
        height: 280,
        borderRadius: 1,
        bgcolor: "backgroundSubtle",
        "& .leaflet-container": { font: "inherit" },
      }}
    />
  );
}

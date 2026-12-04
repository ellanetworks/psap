import { useEffect, useRef } from "react";
import { Box } from "@mui/material";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import type { Shape } from "@/queries/calls";
import { useMapTiles } from "@/queries/map";
import { centroid, outline } from "@/utils/shapes";

export const NETWORK_COLOR = "#C62828";
export const HANDSET_COLOR = "#1565C0";
export const EMERGENCY_COLOR = "#2E7D32";

const pin = L.divIcon({
  className: "",
  html: `<div style="width:22px;height:22px;background:${EMERGENCY_COLOR};border:2px solid #fff;border-radius:50% 50% 50% 0;transform:rotate(-45deg);box-shadow:0 1px 4px rgba(0,0,0,.5)"></div>`,
  iconSize: [22, 22],
  iconAnchor: [11, 26],
});

export interface Handset {
  latitude: number;
  longitude: number;
  radius: number | null;
}

export default function CallMap({
  shapes,
  handset,
  emergency,
  fitKey,
  height = 320,
  onPick,
}: {
  shapes: Shape[];
  handset?: Handset | null;
  emergency?: Shape | null;
  fitKey: string;
  height?: number;
  onPick?: (latitude: number, longitude: number) => void;
}) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const layer = useRef<L.FeatureGroup | null>(null);
  const fitted = useRef<string | null>(null);
  const pick = useRef(onPick);
  const tiles = useMapTiles();

  useEffect(() => {
    pick.current = onPick;
  }, [onPick]);

  useEffect(() => {
    if (!container.current || !tiles) return;
    const m = L.map(container.current, {
      zoomControl: true,
      scrollWheelZoom: false,
    });
    L.tileLayer(tiles.tile_url, {
      attribution: tiles.attribution,
      maxZoom: tiles.max_zoom,
      referrerPolicy: "strict-origin-when-cross-origin",
    }).addTo(m);
    m.attributionControl.setPrefix(false);
    L.control.scale().addTo(m);
    layer.current = L.featureGroup().addTo(m);
    m.on("click", (e: L.LeafletMouseEvent) =>
      pick.current?.(e.latlng.lat, e.latlng.lng),
    );
    map.current = m;
    fitted.current = null;
    return () => {
      m.remove();
      map.current = null;
    };
  }, [tiles]);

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
    const target = emergency && outline(emergency);
    if (target) {
      const c = centroid(emergency);
      const at: [number, number] = c
        ? [c.latitude, c.longitude]
        : target.kind === "polygon"
          ? target.points[0]
          : target.at;
      if (target.kind === "circle" && target.radius > 0) {
        L.circle(at, {
          color: EMERGENCY_COLOR,
          weight: 2,
          fillOpacity: 0.1,
          radius: target.radius,
        }).addTo(group);
        bounds.extend(L.latLng(at).toBounds(2 * target.radius));
      } else if (target.kind === "polygon") {
        L.polygon(target.points, {
          color: EMERGENCY_COLOR,
          weight: 2,
          fillOpacity: 0.1,
        }).addTo(group);
        bounds.extend(L.latLngBounds(target.points));
      }
      L.marker(at, {
        icon: pin,
        title: "Emergency location",
        keyboard: false,
      }).addTo(group);
      bounds.extend(at);
    }
    if (fitted.current !== fitKey && bounds.isValid()) {
      fitted.current = fitKey;
      m.fitBounds(bounds.pad(0.5), { maxZoom: 17 });
    }
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [shapes, handset, emergency, fitKey, tiles]);

  return (
    <Box
      ref={container}
      component="section"
      aria-label="Map of the location"
      sx={{
        height,
        cursor: onPick ? "crosshair" : undefined,
        "& .leaflet-grab": onPick ? { cursor: "crosshair" } : undefined,
        borderRadius: 1,
        bgcolor: "backgroundSubtle",
        "& .leaflet-container": { font: "inherit" },
      }}
    />
  );
}

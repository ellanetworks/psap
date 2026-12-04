import { useEffect, useMemo, useRef } from "react";
import { Box, Stack, Typography } from "@mui/material";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { ATTRIBUTION, EMERGENCY_COLOR, TILE_URL } from "@/components/CallMap";
import MapKey from "@/components/MapKey";
import { shortId, type Incident } from "@/queries/incidents";
import { incidentPoint, type PointKind } from "@/utils/incidentPoints";
import { summarizeLocation } from "@/utils/locations";

const CALLER_COLOR = "#757575";

const COLORS: Record<PointKind, string> = {
  emergency: EMERGENCY_COLOR,
  caller: CALLER_COLOR,
};

function icon(kind: PointKind, active: boolean) {
  const size = active ? 30 : 20;
  const shape =
    kind === "emergency"
      ? "border-radius:50% 50% 50% 0;transform:rotate(-45deg)"
      : "border-radius:50%";
  return L.divIcon({
    className: "",
    html: `<div style="width:${size}px;height:${size}px;background:${COLORS[kind]};border:2px solid #fff;${shape};box-shadow:0 1px 4px rgba(0,0,0,.5)"></div>`,
    iconSize: [size, size],
    iconAnchor:
      kind === "emergency" ? [size / 2, size + 4] : [size / 2, size / 2],
  });
}

export default function IncidentsMap({
  incidents,
  active,
  onOpen,
}: {
  incidents: Incident[];
  active: string | null;
  onOpen: (id: string) => void;
}) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const layer = useRef<L.FeatureGroup | null>(null);
  const fitted = useRef<string | null>(null);
  const open = useRef(onOpen);
  const points = useMemo(
    () =>
      incidents.flatMap((i) => {
        const p = incidentPoint(i);
        return p ? [{ ...p, incident: i }] : [];
      }),
    [incidents],
  );
  const fitKey = points.map((p) => p.id).join(" ");

  useEffect(() => {
    open.current = onOpen;
  }, [onOpen]);

  useEffect(() => {
    if (!container.current) return;
    const m = L.map(container.current, { scrollWheelZoom: false });
    L.tileLayer(TILE_URL, {
      attribution: ATTRIBUTION,
      maxZoom: 19,
      referrerPolicy: "strict-origin-when-cross-origin",
    }).addTo(m);
    L.control.scale().addTo(m);
    layer.current = L.featureGroup().addTo(m);
    map.current = m;
    const resize = new ResizeObserver(() => m.invalidateSize());
    resize.observe(container.current);
    return () => {
      resize.disconnect();
      m.remove();
      map.current = null;
    };
  }, []);

  useEffect(() => {
    const m = map.current;
    const group = layer.current;
    if (!m || !group) return;
    group.clearLayers();
    for (const p of points) {
      const on = p.id === active;
      const set = p.incident.location;
      const where =
        p.kind === "emergency" && set
          ? summarizeLocation(set)
          : set
            ? `Emergency location ${summarizeLocation(set)} has no coordinates`
            : "Caller location";
      const label = `${shortId(p.id)} · ${p.incident.type_label ?? "No type"} · ${where}`;
      L.marker([p.latitude, p.longitude], {
        icon: icon(p.kind, on),
        title: label,
        zIndexOffset: on ? 1000 : 0,
      })
        .on("click", () => open.current(p.id))
        .addTo(group);
    }
    if (fitted.current !== fitKey && points.length > 0) {
      fitted.current = fitKey;
      m.fitBounds(
        L.latLngBounds(points.map((p) => [p.latitude, p.longitude])).pad(0.3),
        { maxZoom: 15 },
      );
    }
  }, [points, active, fitKey]);

  return (
    <Box
      sx={{
        height: "100%",
        display: "flex",
        flexDirection: "column",
        gap: 1,
        minHeight: 0,
      }}
    >
      <Box sx={{ position: "relative", flexGrow: 1, minHeight: 0 }}>
        <Box
          ref={container}
          component="section"
          aria-label="Map of the incidents"
          sx={{
            height: "100%",
            borderRadius: 1,
            border: 1,
            borderColor: "divider",
            bgcolor: "backgroundSubtle",
            "& .leaflet-container": { font: "inherit" },
          }}
        />
        <Stack
          spacing={0.5}
          sx={{
            position: "absolute",
            top: 8,
            right: 8,
            zIndex: 1000,
            px: 1.5,
            py: 1,
            borderRadius: 1,
            bgcolor: "background.paper",
            boxShadow: 1,
          }}
        >
          <MapKey color={EMERGENCY_COLOR} label="Emergency location" />
          <MapKey color={CALLER_COLOR} label="Caller location" />
        </Stack>
      </Box>
      <Typography variant="body2" color="textSecondary">
        {points.length} of {incidents.length} on the map
      </Typography>
    </Box>
  );
}

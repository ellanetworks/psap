import { useEffect, useMemo, useState } from "react";
import {
  Box,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableRow,
  Typography,
} from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { LocationSkeleton } from "@/components/IncidentSkeletons";
import PanelHeader, { PANEL_SX } from "@/components/PanelHeader";
import CallMap, {
  HANDSET_COLOR,
  NETWORK_COLOR,
  type Handset,
} from "@/components/CallMap";
import { located, METHOD_LABELS, type AMLReport } from "@/queries/aml";
import type { Call, CallLocation, Shape } from "@/queries/calls";
import { listIncidentAML, type Incident } from "@/queries/incidents";
import { civicDetails, formatCivic } from "@/utils/civic";
import { formatTimestamp } from "@/utils/dates";
import { centroid, corners } from "@/utils/shapes";

export const LOCATION_REFRESH_MS = 2000;
const NOW_REFRESH_MS = 15000;
const MISSING = "—";

export function useNow(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), NOW_REFRESH_MS);
    return () => clearInterval(id);
  }, []);
  return now;
}

const zone = () =>
  new Intl.DateTimeFormat("en-US", { timeZoneName: "short" })
    .formatToParts(new Date())
    .find((p) => p.type === "timeZoneName")?.value ?? "";

function ago(iso: string, now: number): string {
  const minutes = Math.round((now - new Date(iso).getTime()) / 60000);
  if (minutes < -1) return "in the future";
  if (minutes < 1) return "just now";
  if (minutes < 120) return `${minutes} min ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 48) return `${hours} h ago`;
  return `${Math.round(hours / 24)} days ago`;
}

export function amlRows(r: AMLReport, now: number): [string, string][] {
  const has = located(r);
  return [
    [
      "Position",
      has
        ? `${r.latitude?.toFixed(5)}, ${r.longitude?.toFixed(5)}`
        : "Unknown: the phone could not locate itself",
    ],
    [
      "Accuracy",
      has && r.radius !== null
        ? `${r.radius} m${r.confidence !== null ? `, ${r.confidence}% confidence` : ""}`
        : MISSING,
    ],
    ["Method", METHOD_LABELS[r.method] ?? MISSING],
    [
      "Located at",
      r.time_of_positioning
        ? `${formatTimestamp(r.time_of_positioning)} ${zone()} (${ago(r.time_of_positioning, now)})`
        : MISSING,
    ],
  ];
}

const round = (n: number | undefined) => Math.round(n ?? 0);

const position = (s: Shape) => {
  const p = centroid(s);
  return p ? `${p.latitude.toFixed(5)}, ${p.longitude.toFixed(5)}` : "";
};

function accuracy(s: Shape): string {
  switch (s.type) {
    case "Circle":
    case "Sphere":
      return `within ${round(s.radius)} m`;
    case "Ellipse":
    case "Ellipsoid":
      return `within an ellipse of ${round(2 * (s.semi_major_axis ?? 0))} × ${round(2 * (s.semi_minor_axis ?? 0))} m`;
    case "ArcBand":
      return `${round(s.inner_radius)} to ${round(s.outer_radius)} m from the site, over ${round(s.opening_angle)}°`;
    case "Polygon":
    case "Prism":
      return `within an area of ${corners(s.positions).length} corners`;
    case "Point":
      return "not given";
  }
}

function confidence(l: CallLocation, s: Shape): string {
  if (s.type === "Point") return "";
  if (l.confidence_unknown) return ", confidence unknown";
  return `, ${l.confidence ?? 95}% confidence`;
}

function altitude(s: Shape): string | undefined {
  const a = s.positions[0]?.altitude;
  if (a === undefined) return undefined;
  switch (s.type) {
    case "Sphere":
      return `${round(a)} m ± ${round(s.radius)} m`;
    case "Ellipsoid":
      return `${round(a)} m ± ${round(s.vertical_axis)} m`;
    case "Prism":
      return `${round(a)} to ${round(a + (s.height ?? 0))} m`;
    default:
      return `${round(a)} m`;
  }
}

function Details({
  label,
  items,
}: {
  label: string;
  items: [string, string][];
}) {
  return (
    <Table size="small" aria-label={label}>
      <TableBody>
        {items.map(([name, value]) => (
          <TableRow key={name}>
            <TableCell component="th" sx={{ fontWeight: 600, width: "30%" }}>
              {name}
            </TableCell>
            <TableCell sx={{ overflowWrap: "anywhere" }}>{value}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function Key({ color, label }: { color: string; label: string }) {
  return (
    <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
      <Box
        sx={{ width: 10, height: 10, borderRadius: "50%", bgcolor: color }}
      />
      <Typography variant="body2" color="textSecondary">
        {label}
      </Typography>
    </Stack>
  );
}

function rows(l: CallLocation): [string, string][] {
  const out: [string, string][] = [];
  if (l.reference) {
    out.push(["Reference", `${l.reference} (not fetched)`]);
  }
  if (l.shape) {
    out.push(["Position", position(l.shape)]);
    out.push(["Accuracy", accuracy(l.shape) + confidence(l, l.shape)]);
    const alt = altitude(l.shape);
    if (alt) out.push(["Altitude", alt]);
  }
  if (l.civic && l.civic.length > 0) {
    out.push(["Address", formatCivic(l.civic)]);
    const details = civicDetails(l.civic);
    if (details) out.push(["Address details", details]);
  }
  if (l.method) out.push(["Method", l.method]);
  if (l.provided_by || l.loc_src) {
    out.push(["Provided by", l.provided_by || l.loc_src || ""]);
  }
  if (l.timestamp) out.push(["Located at", formatTimestamp(l.timestamp)]);
  return out;
}

export default function IncidentLocation({
  incident,
  calls,
}: {
  incident: Incident;
  calls: Call[];
}) {
  const sent = calls.flatMap((c) =>
    c.direction === "in"
      ? c.locations.map((l, i) => ({ call: c, location: l, index: i }))
      : [],
  );
  const shapes = sent.flatMap(({ location }) =>
    location.shape ? [location.shape] : [],
  );
  const aml = useQuery({
    queryKey: ["incidents", incident.id, "aml"],
    queryFn: () => listIncidentAML(incident.id),
    refetchInterval: incident.state === "open" ? LOCATION_REFRESH_MS : false,
  });
  const now = useNow();
  const reports = aml.data ?? [];
  const report = reports.findLast(located) ?? reports[reports.length - 1];
  const handset = useMemo<Handset | null>(
    () =>
      report && located(report)
        ? {
            latitude: report.latitude ?? 0,
            longitude: report.longitude ?? 0,
            radius: report.radius,
          }
        : null,
    [report],
  );
  const mapped = shapes.length > 0 || handset !== null;

  return (
    <Paper
      variant="outlined"
      sx={{ ...PANEL_SX, maxHeight: "none" }}
      aria-label="Location"
    >
      <PanelHeader title="Location" />
      <Box sx={{ p: 2, overflow: "auto", flexGrow: 1 }}>
        {sent.length === 0 && !report && aml.isPending ? (
          <LocationSkeleton />
        ) : sent.length === 0 && !report ? (
          <Typography variant="body2" color="textSecondary">
            No location received.
          </Typography>
        ) : (
          <Stack spacing={2}>
            {mapped && (
              <CallMap
                shapes={shapes}
                handset={handset}
                fitKey={`${incident.id}-${shapes.length}-${handset ? report?.id : ""}`}
              />
            )}
            {shapes.length > 0 && handset && (
              <Stack
                direction="row"
                spacing={3}
                useFlexGap
                sx={{ flexWrap: "wrap" }}
              >
                <Key color={NETWORK_COLOR} label="Sent with a call" />
                <Key color={HANDSET_COLOR} label="Handset (AML)" />
              </Stack>
            )}
            {report && (
              <Details
                label="Handset location (AML)"
                items={[
                  ["Provided by", "The handset (AML)"],
                  ...amlRows(report, now),
                ]}
              />
            )}
            {sent.map(({ call, location, index }) => (
              <Details
                key={`${call.id}-${index}`}
                label={`Location ${index + 1} of the call from ${call.number || "an unknown caller"}`}
                items={[
                  [
                    "Sent with",
                    `The call from ${call.number || "an unknown caller"}`,
                  ],
                  ...rows(location),
                ]}
              />
            ))}
          </Stack>
        )}
      </Box>
    </Paper>
  );
}

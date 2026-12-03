import {
  Alert,
  Box,
  Chip,
  Link,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableRow,
  Typography,
} from "@mui/material";
import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link as RouterLink, useParams } from "react-router-dom";
import CallControls from "@/components/CallControls";
import CallMap, {
  HANDSET_COLOR,
  NETWORK_COLOR,
  type Handset,
} from "@/components/CallMap";
import {
  amlRows,
  LOCATION_REFRESH_MS,
  useNow,
} from "@/components/LocationPanel";
import PageHeader from "@/components/PageHeader";
import { CALLS_REFRESH_MS, STATE_COLORS } from "@/pages/Calls";
import { located } from "@/queries/aml";
import {
  getCall,
  listCallAML,
  STATE_LABELS,
  type CallLocation,
  type Shape,
} from "@/queries/calls";
import { civicDetails, formatCivic } from "@/utils/civic";
import { formatTimestamp } from "@/utils/dates";
import { centroid, corners } from "@/utils/shapes";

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

export default function CallDetail() {
  const id = useParams<{ id: string }>().id ?? "";
  const call = useQuery({
    queryKey: ["calls", id],
    queryFn: () => getCall(id),
    refetchInterval: CALLS_REFRESH_MS,
  });
  const c = call.data;
  const shapes = (c?.locations ?? []).flatMap((l) =>
    l.shape ? [l.shape] : [],
  );
  const aml = useQuery({
    queryKey: ["calls", id, "aml"],
    queryFn: () => listCallAML(id),
    refetchInterval: c?.ended_at ? false : LOCATION_REFRESH_MS,
    enabled: c?.direction === "in",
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
    <Box>
      <PageHeader
        id="call"
        title={
          c
            ? c.direction === "out"
              ? `Callback to ${c.callback}`
              : c.callback || "Unknown caller"
            : "Call"
        }
        parent={{ label: "Calls", to: "/calls" }}
      />
      {call.isError && <Alert severity="error">{call.error.message}</Alert>}
      {c && (
        <Stack spacing={3}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <Chip
              size="small"
              variant="outlined"
              label={STATE_LABELS[c.state]}
              color={STATE_COLORS[c.state]}
            />
            {c.direction === "out" ? (
              <Typography variant="body2" color="textSecondary">
                {c.callback_of !== null && (
                  <>
                    Callback of{" "}
                    <Link
                      component={RouterLink}
                      to={`/calls/${c.callback_of}`}
                      sx={{ color: "link" }}
                    >
                      call {c.callback_of}
                    </Link>{" "}
                    ·{" "}
                  </>
                )}
                placed {formatTimestamp(c.created_at)}
                {c.end_code !== null && ` · SIP ${c.end_code}`}
              </Typography>
            ) : (
              <Typography variant="body2" color="textSecondary">
                {c.service} · received {formatTimestamp(c.created_at)}
              </Typography>
            )}
          </Stack>
          <CallControls call={c} />
          {c.direction === "in" && (
            <Paper variant="outlined" sx={{ p: 2 }} aria-label="Location">
              <Typography variant="h6" component="h2" sx={{ mb: 2 }}>
                Location
              </Typography>
              {c.locations.length === 0 && !report ? (
                <Typography variant="body2" color="textSecondary">
                  The call carries no location.
                </Typography>
              ) : (
                <Stack spacing={2}>
                  {mapped && (
                    <CallMap
                      shapes={shapes}
                      handset={handset}
                      fitKey={`${c.id}-${handset ? report?.id : ""}`}
                    />
                  )}
                  {shapes.length > 0 && handset && (
                    <Stack
                      direction="row"
                      spacing={3}
                      useFlexGap
                      sx={{ flexWrap: "wrap" }}
                    >
                      <Key color={NETWORK_COLOR} label="Sent with the call" />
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
                  {c.locations.map((l, i) => (
                    <Details
                      key={i}
                      label={`Location ${i + 1}`}
                      items={rows(l)}
                    />
                  ))}
                </Stack>
              )}
            </Paper>
          )}
        </Stack>
      )}
    </Box>
  );
}

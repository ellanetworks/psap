import {
  Alert,
  Box,
  Chip,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableRow,
  Typography,
} from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router-dom";
import CallControls from "@/components/CallControls";
import CallMap from "@/components/CallMap";
import PageHeader from "@/components/PageHeader";
import { CALLS_REFRESH_MS, STATE_COLORS } from "@/pages/Calls";
import {
  getCall,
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

  return (
    <Box>
      <PageHeader
        id="call"
        title={c ? c.callback || "Unknown caller" : "Call"}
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
            <Typography variant="body2" color="textSecondary">
              {c.service} · received {formatTimestamp(c.created_at)}
            </Typography>
          </Stack>
          <CallControls call={c} />
          <Paper variant="outlined" sx={{ p: 2 }} aria-label="Location">
            <Typography variant="h6" component="h2" sx={{ mb: 2 }}>
              Location
            </Typography>
            {c.locations.length === 0 ? (
              <Typography variant="body2" color="textSecondary">
                The call carries no location.
              </Typography>
            ) : (
              <Stack spacing={2}>
                {shapes.length > 0 && (
                  <CallMap shapes={shapes} fitKey={String(c.id)} />
                )}
                {c.locations.map((l, i) => (
                  <Table key={i} size="small" aria-label={`Location ${i + 1}`}>
                    <TableBody>
                      {rows(l).map(([label, value]) => (
                        <TableRow key={label}>
                          <TableCell
                            component="th"
                            sx={{ fontWeight: 600, width: "30%" }}
                          >
                            {label}
                          </TableCell>
                          <TableCell sx={{ overflowWrap: "anywhere" }}>
                            {value}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                ))}
              </Stack>
            )}
          </Paper>
        </Stack>
      )}
    </Box>
  );
}

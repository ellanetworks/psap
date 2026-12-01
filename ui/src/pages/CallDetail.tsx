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
import CallMap from "@/components/CallMap";
import PageHeader from "@/components/PageHeader";
import { CALLS_REFRESH_MS, STATE_COLORS } from "@/pages/Calls";
import {
  getCall,
  STATE_LABELS,
  type CallLocation,
  type Shape,
} from "@/queries/calls";
import { formatCivic } from "@/utils/civic";
import { formatTimestamp } from "@/utils/dates";

const position = (s: Shape) => {
  const p = s.positions[0];
  return p ? `${p.latitude.toFixed(5)}, ${p.longitude.toFixed(5)}` : "";
};

function accuracy(s: Shape): string {
  switch (s.type) {
    case "Circle":
    case "Sphere":
      return `within ${Math.round(s.radius ?? 0)} m`;
    case "Ellipse":
    case "Ellipsoid":
      return `ellipse of ${Math.round(s.semi_major_axis ?? 0)} × ${Math.round(s.semi_minor_axis ?? 0)} m`;
    case "ArcBand":
      return `${Math.round(s.inner_radius ?? 0)} to ${Math.round(s.outer_radius ?? 0)} m away`;
    case "Polygon":
    case "Prism":
      return `area of ${s.positions.length} points`;
    case "Point":
      return "point";
  }
}

function rows(l: CallLocation): [string, string][] {
  const out: [string, string][] = [];
  if (l.reference) {
    out.push(["Reference", `${l.reference} (not fetched)`]);
  }
  if (l.shape) {
    out.push(["Position", position(l.shape)]);
    out.push([
      "Accuracy",
      accuracy(l.shape) +
        (l.confidence !== undefined
          ? `, ${l.confidence}% confidence`
          : l.shape.type !== "Point"
            ? ", 95% confidence"
            : ""),
    ]);
  }
  if (l.civic && l.civic.length > 0) {
    out.push(["Address", formatCivic(l.civic)]);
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

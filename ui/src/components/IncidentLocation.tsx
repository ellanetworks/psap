import { useEffect, useMemo, useState } from "react";
import {
  Alert,
  Box,
  Button,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableRow,
  Typography,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import ConfirmDialog from "@/components/ConfirmDialog";
import EmergencyLocationDialog, {
  type LocationDraft,
} from "@/components/EmergencyLocationDialog";
import { LocationSkeleton } from "@/components/IncidentSkeletons";
import PanelHeader, { PANEL_SX } from "@/components/PanelHeader";
import CallMap, {
  EMERGENCY_COLOR,
  HANDSET_COLOR,
  NETWORK_COLOR,
  type Handset,
} from "@/components/CallMap";
import { located, METHOD_LABELS, type AMLReport } from "@/queries/aml";
import type { Call, CallLocation, Shape } from "@/queries/calls";
import {
  clearIncidentLocation,
  listIncidentAML,
  type EmergencyLocation,
  type Incident,
} from "@/queries/incidents";
import { errorMessage } from "@/contexts/SnackbarContext";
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

function sourceText(l: EmergencyLocation, calls: Call[]): string {
  switch (l.source.kind) {
    case "manual":
      return "Entered by the call taker";
    case "aml":
      return "Copied from the handset (AML)";
    case "call": {
      const c = calls.find((x) => x.id === l.source.call_id);
      return `Copied from the call from ${c?.number || "an unknown caller"}`;
    }
  }
}

function EmergencyBlock({
  incident,
  calls,
  onEdit,
}: {
  incident: Incident;
  calls: Call[];
  onEdit: () => void;
}) {
  const client = useQueryClient();
  const [clearing, setClearing] = useState(false);
  const clear = useMutation({
    mutationFn: () => clearIncidentLocation(incident.id),
    onSuccess: () => {
      setClearing(false);
      void client.invalidateQueries({ queryKey: ["incidents"] });
    },
  });
  const l = incident.location;
  const open = incident.state === "open";
  const items: [string, string][] = [];
  if (l) {
    if (l.civic.length > 0) {
      items.push(["Address", formatCivic(l.civic)]);
      const details = civicDetails(l.civic);
      if (details) items.push(["Address details", details]);
    }
    if (l.shape) {
      items.push(["Position", position(l.shape)]);
      const alt = altitude(l.shape);
      if (alt) items.push(["Altitude", alt]);
    }
    items.push(
      [
        "Confirmed",
        l.verified ? "Yes, with the caller" : "Not confirmed with the caller",
      ],
      ["Source", sourceText(l, calls)],
      ["Set", `${formatTimestamp(l.set_at)} by ${l.set_by}`],
    );
  }

  return (
    <Box component="section" aria-labelledby="emergency-location">
      <Box
        sx={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: 1,
          mb: 1,
        }}
      >
        <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
          <Box
            sx={{
              width: 10,
              height: 10,
              borderRadius: "50%",
              bgcolor: EMERGENCY_COLOR,
            }}
          />
          <Typography
            id="emergency-location"
            variant="subtitle1"
            component="h3"
          >
            Emergency location
          </Typography>
        </Stack>
        {open && (
          <Stack direction="row" spacing={1}>
            {l && (
              <Button
                size="small"
                color="inherit"
                onClick={() => setClearing(true)}
              >
                Clear
              </Button>
            )}
            <Button size="small" variant="outlined" onClick={onEdit}>
              {l ? "Change" : "Set"}
            </Button>
          </Stack>
        )}
      </Box>
      {l ? (
        <Details label="Emergency location" items={items} />
      ) : (
        <Typography variant="body2" color="textSecondary">
          Not set.
        </Typography>
      )}
      {clearing && (
        <ConfirmDialog
          title="Clear the emergency location?"
          description="Responders will have only the caller's location to go on."
          confirmLabel="Clear"
          pendingLabel="Clearing…"
          pending={clear.isPending}
          onConfirm={() => clear.mutate()}
          onClose={() => setClearing(false)}
        >
          {clear.isError && (
            <Alert severity="error">{errorMessage(clear.error)}</Alert>
          )}
        </ConfirmDialog>
      )}
    </Box>
  );
}

function CopyLocation({ onClick }: { onClick: () => void }) {
  return (
    <Box sx={{ display: "flex", justifyContent: "flex-end", mt: 0.5 }}>
      <Button size="small" onClick={onClick}>
        Use as emergency location
      </Button>
    </Box>
  );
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
  const [draft, setDraft] = useState<LocationDraft | null>(null);
  const open = incident.state === "open";
  const emergency = incident.location?.shape ?? null;
  const mapped = shapes.length > 0 || handset !== null || emergency !== null;
  const kinds =
    Number(shapes.length > 0) +
    Number(handset !== null) +
    Number(emergency !== null);
  const copy = (d: Omit<LocationDraft, "verified">) =>
    setDraft({ ...d, verified: false });

  return (
    <Paper
      variant="outlined"
      sx={{ ...PANEL_SX, maxHeight: "none" }}
      aria-label="Location"
    >
      <PanelHeader title="Location" />
      <Box sx={{ p: 2, overflow: "auto", flexGrow: 1 }}>
        <Stack spacing={2}>
          <EmergencyBlock
            incident={incident}
            calls={calls}
            onEdit={() =>
              setDraft({
                shape: incident.location?.shape ?? null,
                civic: incident.location?.civic ?? [],
                verified: incident.location?.verified ?? false,
                source: incident.location?.source ?? { kind: "manual" },
              })
            }
          />
          {mapped && (
            <CallMap
              shapes={shapes}
              handset={handset}
              emergency={emergency}
              fitKey={`${incident.id}-${shapes.length}-${handset ? report?.id : ""}-${emergency ? incident.location?.set_at : ""}`}
            />
          )}
          {kinds > 1 && (
            <Stack
              direction="row"
              spacing={3}
              useFlexGap
              sx={{ flexWrap: "wrap" }}
            >
              {emergency && (
                <Key color={EMERGENCY_COLOR} label="Emergency location" />
              )}
              {shapes.length > 0 && (
                <Key color={NETWORK_COLOR} label="Sent with a call" />
              )}
              {handset && <Key color={HANDSET_COLOR} label="Handset (AML)" />}
            </Stack>
          )}
          <Typography variant="subtitle1" component="h3">
            Caller location
          </Typography>
          {sent.length === 0 && !report && aml.isPending ? (
            <LocationSkeleton />
          ) : sent.length === 0 && !report ? (
            <Typography variant="body2" color="textSecondary">
              No location received.
            </Typography>
          ) : (
            <>
              {report && (
                <Box>
                  <Details
                    label="Handset location (AML)"
                    items={[
                      ["Provided by", "The handset (AML)"],
                      ...amlRows(report, now),
                    ]}
                  />
                  {open && handset && (
                    <CopyLocation
                      onClick={() =>
                        copy({
                          shape: {
                            type: handset.radius ? "Circle" : "Point",
                            positions: [
                              {
                                latitude: handset.latitude,
                                longitude: handset.longitude,
                              },
                            ],
                            ...(handset.radius && { radius: handset.radius }),
                          },
                          civic: [],
                          source: { kind: "aml", aml_id: report.id },
                        })
                      }
                    />
                  )}
                </Box>
              )}
              {sent.map(({ call, location, index }) => (
                <Box key={`${call.id}-${index}`}>
                  <Details
                    label={`Location ${index + 1} of the call from ${call.number || "an unknown caller"}`}
                    items={[
                      [
                        "Sent with",
                        `The call from ${call.number || "an unknown caller"}`,
                      ],
                      ...rows(location),
                    ]}
                  />
                  {open && (location.shape || location.civic?.length) && (
                    <CopyLocation
                      onClick={() =>
                        copy({
                          shape: location.shape ?? null,
                          civic: location.civic ?? [],
                          source: { kind: "call", call_id: call.id, index },
                        })
                      }
                    />
                  )}
                </Box>
              ))}
            </>
          )}
        </Stack>
        {draft && (
          <EmergencyLocationDialog
            incident={incident}
            draft={draft}
            context={[
              ...shapes,
              ...(handset
                ? [
                    {
                      type: "Point" as const,
                      positions: [
                        {
                          latitude: handset.latitude,
                          longitude: handset.longitude,
                        },
                      ],
                    },
                  ]
                : []),
            ]}
            onClose={() => setDraft(null)}
          />
        )}
      </Box>
    </Paper>
  );
}

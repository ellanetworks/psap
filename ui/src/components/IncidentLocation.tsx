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
  type StartOption,
} from "@/components/EmergencyLocationDialog";
import { LocationSkeleton } from "@/components/IncidentSkeletons";
import MapKey from "@/components/MapKey";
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
  setIncidentLocation,
  type Incident,
} from "@/queries/incidents";
import { errorMessage } from "@/contexts/SnackbarContext";
import { civicDetails, formatCivic } from "@/utils/civic";
import { formatClock, formatTimestamp } from "@/utils/dates";
import { locationTitle, summarizeLocation } from "@/utils/locations";
import { centroid } from "@/utils/shapes";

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
    ["Accuracy", has && r.radius !== null ? `within ${r.radius} m` : MISSING],
    [
      "Located",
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
      return `within ${round(s.semi_major_axis)} m`;
    case "ArcBand":
      return `${round(s.inner_radius)} to ${round(s.outer_radius)} m from the antenna`;
    case "Polygon":
    case "Prism":
      return "within the area on the map";
    case "Point":
      return "not given";
  }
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

function rows(l: CallLocation, now: number): [string, string][] {
  const out: [string, string][] = [];
  if (l.shape) {
    out.push(["Position", position(l.shape)]);
    out.push(["Accuracy", accuracy(l.shape)]);
    const alt = altitude(l.shape);
    if (alt) out.push(["Altitude", alt]);
  }
  if (l.civic && l.civic.length > 0) {
    out.push(["Address", formatCivic(l.civic)]);
    const details = civicDetails(l.civic);
    if (details) out.push(["Address details", details]);
  }
  if (!l.shape && !l.civic?.length && l.reference) {
    out.push(["Location", "Sent as a link, not fetched"]);
  }
  if (l.timestamp) {
    out.push([
      "Located",
      `${formatTimestamp(l.timestamp)} (${ago(l.timestamp, now)})`,
    ]);
  }
  return out;
}

function EmergencyBlock({
  incident,
  onEdit,
}: {
  incident: Incident;
  onEdit: () => void;
}) {
  const client = useQueryClient();
  const [clearing, setClearing] = useState(false);
  const done = () => void client.invalidateQueries({ queryKey: ["incidents"] });
  const clear = useMutation({
    mutationFn: () => clearIncidentLocation(incident.id),
    onSuccess: () => {
      setClearing(false);
      done();
    },
  });
  const l = incident.location;
  const verify = useMutation({
    mutationFn: (verified: boolean) =>
      setIncidentLocation(incident.id, {
        shape: l?.shape ?? null,
        civic: l?.civic ?? [],
        verified,
        source: l?.source ?? { kind: "manual" },
      }),
    onSuccess: done,
  });
  const open = incident.state === "open";
  const address = l && l.civic.length > 0 ? formatCivic(l.civic) : "";
  const details = l ? civicDetails(l.civic) : "";
  const coordinates = l?.shape
    ? [position(l.shape), accuracy(l.shape), altitude(l.shape)]
        .filter((p) => p && p !== "not given")
        .join(" · ")
    : "";

  return (
    <Box component="section" aria-labelledby="emergency-location">
      <Box
        sx={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: 1,
        }}
      >
        <Typography id="emergency-location" variant="subtitle1" component="h3">
          Emergency location
        </Typography>
        <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
          <Button
            size="small"
            variant="outlined"
            color={l?.verified ? "success" : "inherit"}
            aria-pressed={l?.verified ?? false}
            disabled={!open || !l || verify.isPending}
            onClick={() => verify.mutate(!l?.verified)}
          >
            <Box component="span" sx={{ display: "grid" }}>
              <Box component="span" sx={{ gridArea: "1 / 1" }}>
                {l?.verified ? "Verified" : "Verify"}
              </Box>
              <Box
                component="span"
                aria-hidden
                sx={{ gridArea: "1 / 1", visibility: "hidden" }}
              >
                Verified
              </Box>
            </Box>
          </Button>
          <Button
            size="small"
            variant="outlined"
            color="inherit"
            disabled={!open || !l}
            onClick={() => setClearing(true)}
          >
            Clear
          </Button>
          <Button
            size="small"
            variant="outlined"
            color="inherit"
            disabled={!open}
            onClick={onEdit}
          >
            Change
          </Button>
        </Stack>
      </Box>
      {l ? (
        <>
          {address && <Typography>{address}</Typography>}
          {details && (
            <Typography variant="body2" color="textSecondary">
              {details}
            </Typography>
          )}
          {coordinates && (
            <Typography
              variant={address ? "body2" : "body1"}
              color={address ? "textSecondary" : "textPrimary"}
            >
              {coordinates}
            </Typography>
          )}
          {verify.isError && (
            <Alert severity="error">{errorMessage(verify.error)}</Alert>
          )}
        </>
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

function Source({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <Box
      component="section"
      aria-label={title}
      sx={{ border: 1, borderColor: "divider", borderRadius: 1, p: 1.5 }}
    >
      <Typography variant="subtitle2" component="h4" sx={{ mb: 0.5 }}>
        {title}
      </Typography>
      <Stack spacing={1.5}>{children}</Stack>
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
  const byCall = calls
    .filter((c) => c.direction === "in" && c.locations.length > 0)
    .map((call) => ({
      call,
      locations: call.locations.map((location, index) => ({
        location,
        index,
      })),
    }));
  const amlShape: Shape | null = handset
    ? {
        type: handset.radius ? "Circle" : "Point",
        positions: [
          { latitude: handset.latitude, longitude: handset.longitude },
        ],
        ...(handset.radius && { radius: handset.radius }),
      }
    : null;
  const starts: StartOption[] = [
    ...(report && amlShape
      ? [
          {
            label: `Handset (AML) · ${summarizeLocation({ shape: amlShape })}`,
            shape: amlShape,
            civic: [],
            source: { kind: "aml" as const, aml_id: report.id },
          },
        ]
      : []),
    ...sent
      .filter(({ location }) => location.shape || location.civic?.length)
      .map(({ call, location, index }) => ({
        label: `Call at ${formatClock(call.created_at)} · ${locationTitle(location)} · ${summarizeLocation(location)}`,
        shape: location.shape ?? null,
        civic: location.civic ?? [],
        source: { kind: "call" as const, call_id: call.id, index },
      })),
  ];
  const emergency = incident.location?.shape ?? null;
  const mapped = shapes.length > 0 || handset !== null || emergency !== null;
  const kinds =
    Number(shapes.length > 0) +
    Number(handset !== null) +
    Number(emergency !== null);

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
                <MapKey color={EMERGENCY_COLOR} label="Emergency location" />
              )}
              {shapes.length > 0 && (
                <MapKey color={NETWORK_COLOR} label="Sent with a call" />
              )}
              {handset && (
                <MapKey color={HANDSET_COLOR} label="Handset (AML)" />
              )}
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
                <Source
                  title={`From the handset (AML)${located(report) ? ` · ${METHOD_LABELS[report.method]}` : ""}`}
                >
                  <Details
                    label="Handset location (AML)"
                    items={amlRows(report, now)}
                  />
                </Source>
              )}
              {byCall.map(({ call, locations }) => (
                <Source
                  key={call.id}
                  title={`From the call from ${call.number || "an unknown caller"} at ${formatClock(call.created_at)}`}
                >
                  {locations.map(({ location, index }) => (
                    <Box key={index}>
                      <Typography
                        variant="body2"
                        color="textSecondary"
                        sx={{ mb: 0.5 }}
                      >
                        {locationTitle(location)}
                      </Typography>
                      <Details
                        label={`Location ${index + 1} of the call from ${call.number || "an unknown caller"}`}
                        items={rows(location, now)}
                      />
                    </Box>
                  ))}
                </Source>
              ))}
            </>
          )}
        </Stack>
        {draft && (
          <EmergencyLocationDialog
            incident={incident}
            draft={draft}
            starts={starts}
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

import { useEffect, useState, type ReactNode } from "react";
import {
  Box,
  Paper,
  Table,
  TableBody,
  TableCell,
  TableRow,
  Typography,
} from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import LocationMap from "@/components/LocationMap";
import {
  listAMLReports,
  located,
  METHOD_LABELS,
  type AMLReport,
} from "@/queries/aml";
import { formatTimestamp } from "@/utils/dates";

export const LOCATION_REFRESH_MS = 2000;
const NOW_REFRESH_MS = 15000;
const MISSING = "—";
const LABELS = ["Position", "Accuracy", "Method", "Located at"];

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

function Details({ items }: { items: [string, string][] }) {
  return (
    <Table size="small" aria-label="Location details" sx={{ mt: 2 }}>
      <TableBody>
        {items.map(([label, value]) => (
          <TableRow key={label}>
            <TableCell component="th" sx={{ fontWeight: 600, width: "35%" }}>
              {label}
            </TableCell>
            <TableCell sx={{ overflowWrap: "anywhere" }}>{value}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function Placeholder({ children }: { children: ReactNode }) {
  return (
    <Box
      sx={{
        height: 280,
        borderRadius: 1,
        bgcolor: "backgroundSubtle",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
      }}
    >
      {children}
    </Box>
  );
}

export default function LocationPanel({ msisdn }: { msisdn: string }) {
  const reports = useQuery({
    queryKey: ["aml", msisdn],
    queryFn: () => listAMLReports(msisdn),
    refetchInterval: LOCATION_REFRESH_MS,
  });
  const now = useNow();

  const list = reports.data ?? [];
  const report = list.findLast(located) ?? list[list.length - 1];

  return (
    <Paper variant="outlined" sx={{ p: 2 }} aria-label="Handset location">
      <Typography variant="h6" component="h2" sx={{ mb: 2 }}>
        Handset location (AML)
      </Typography>
      {report && located(report) ? (
        <LocationMap report={report} />
      ) : (
        <Placeholder>
          <Typography
            variant="body2"
            color={reports.isError ? "error" : "textSecondary"}
          >
            {reports.isError
              ? "Failed to load the location."
              : report
                ? "No position in this report."
                : reports.isSuccess
                  ? "No location received."
                  : ""}
          </Typography>
        </Placeholder>
      )}
      <Details
        items={report ? amlRows(report, now) : LABELS.map((l) => [l, MISSING])}
      />
    </Paper>
  );
}

import { useState } from "react";
import {
  Box,
  Chip,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Tooltip,
  Typography,
} from "@mui/material";
import Grid from "@mui/material/Grid";
import { useQuery } from "@tanstack/react-query";
import {
  KpiCard,
  Panel,
  QUARTER,
  Ratio,
  Section,
  ShareBar,
  Stat,
  THIRD,
  TWO_THIRDS,
  type ShareColor,
} from "@/components/DashboardPanels";
import PageHeader from "@/components/PageHeader";
import QueueDialog from "@/components/QueueDialog";
import { getMetrics, sumOf } from "@/queries/metrics";
import { useAuth } from "@/contexts/AuthContext";
import {
  formatWait,
  useNow,
  useQueue,
  waitedSeconds,
} from "@/contexts/QueueContext";
import { listSIPTrunks } from "@/queries/sipTrunks";
import { listSMSCs, smscStatus, type SMSC } from "@/queries/smscs";
import { countCalls, type CallCounts } from "@/queries/calls";
import { countIncidents } from "@/queries/incidents";
import { formatDateTime } from "@/utils/dates";

export const DASHBOARD_REFRESH_MS = 5000;

const BYTE_UNITS = ["B", "KiB", "MiB", "GiB", "TiB"];

const sizeFormat = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 2,
});

const formatBytes = (bytes: number): string => {
  let n = bytes;
  let i = 0;
  while (n >= 1024 && i < BYTE_UNITS.length - 1) {
    n /= 1024;
    i++;
  }
  return `${sizeFormat.format(n)} ${BYTE_UNITS[i]}`;
};

function Count({
  value,
  label,
  warn,
}: {
  value: number;
  label: string;
  warn?: boolean;
}) {
  return (
    <Box>
      <Typography
        variant="h4"
        sx={{ color: warn ? "warning.main" : undefined }}
      >
        {value}
      </Typography>
      <Typography variant="body2" color="textSecondary">
        {label}
      </Typography>
    </Box>
  );
}

function connectionsCaption(smscs: SMSC[]): string | undefined {
  const down = smscs.filter(
    (s) => s.enabled && smscStatus(s) !== "bound",
  ).length;
  if (down === 0) return undefined;
  return `${down} SMSC${down === 1 ? "" : "s"} not bound`;
}

const headSx = { fontWeight: 600, color: "text.secondary" };

const OUTCOMES: {
  label: string;
  hint: string;
  color: ShareColor;
  count: (c: CallCounts) => number;
  always: boolean;
}[] = [
  {
    label: "Answered",
    hint: "A call taker answered the call.",
    color: "success",
    count: (c) => c.answered,
    always: true,
  },
  {
    label: "Abandoned",
    hint: "The caller hung up before a call taker answered.",
    color: "warning",
    count: (c) => c.abandoned,
    always: true,
  },
  {
    label: "Not Answered",
    hint: "The call ended without an answer for another reason, such as a restart of Ella PSAP.",
    color: "default",
    count: (c) =>
      Math.max(0, c.received - c.answered - c.abandoned - c.ringing),
    always: false,
  },
  {
    label: "Ringing",
    hint: "The call waits for a call taker now.",
    color: "error",
    count: (c) => c.ringing,
    always: false,
  },
];

const nf = new Intl.NumberFormat();

function Outcomes({ counts }: { counts: CallCounts }) {
  const rows = OUTCOMES.map((o) => ({ ...o, calls: o.count(counts) })).filter(
    (o) => o.always || o.calls > 0,
  );
  return (
    <TableContainer>
      <Table size="small" aria-label="Emergency calls in the last 24 hours">
        <TableHead>
          <TableRow>
            <TableCell sx={headSx}>Outcome</TableCell>
            <TableCell sx={headSx} align="right">
              Calls
            </TableCell>
            <TableCell sx={{ ...headSx, width: "50%" }}>Share</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {rows.map((o) => (
            <TableRow key={o.label}>
              <TableCell>
                <Tooltip title={o.hint} arrow describeChild>
                  <Chip
                    label={o.label}
                    color={o.color}
                    size="small"
                    variant="outlined"
                  />
                </Tooltip>
              </TableCell>
              <TableCell align="right">{nf.format(o.calls)}</TableCell>
              <TableCell>
                <ShareBar
                  share={
                    counts.received ? (100 * o.calls) / counts.received : 0
                  }
                  color={o.color}
                />
              </TableCell>
            </TableRow>
          ))}
          <TableRow>
            <TableCell sx={{ fontWeight: 600 }}>Total</TableCell>
            <TableCell align="right" sx={{ fontWeight: 600 }}>
              {nf.format(counts.received)}
            </TableCell>
            <TableCell />
          </TableRow>
        </TableBody>
      </Table>
    </TableContainer>
  );
}

function AnswerTime({ counts }: { counts: CallCounts }) {
  const share = (n: number) =>
    counts.answered === 0 ? "—" : `${Math.round((100 * n) / counts.answered)}%`;
  const below = (n: number, target: number) =>
    counts.answered > 0 && n < target * counts.answered
      ? ("error.main" as const)
      : undefined;
  return (
    <Box sx={{ width: "100%" }}>
      <Box
        sx={{
          display: "flex",
          justifyContent: "space-around",
          flexWrap: "wrap",
          gap: 2,
        }}
      >
        <Stat
          label="Within 15 s"
          hint={`Share of the ${nf.format(counts.answered)} answered calls answered within 15 seconds. NENA-STA-020.2 sets 90%.`}
          value={share(counts.answered_within_15s)}
          color={below(counts.answered_within_15s, 0.9)}
        />
        <Stat
          label="Within 20 s"
          hint={`Share of the ${nf.format(counts.answered)} answered calls answered within 20 seconds. NENA-STA-020.2 sets 95%.`}
          value={share(counts.answered_within_20s)}
          color={below(counts.answered_within_20s, 0.95)}
        />
      </Box>
    </Box>
  );
}

export default function Dashboard() {
  const admin = useAuth().can("settings:update");
  const smscs = useQuery({
    queryKey: ["smscs"],
    queryFn: listSMSCs,
    refetchInterval: DASHBOARD_REFRESH_MS,
    enabled: admin,
  });
  const trunks = useQuery({
    queryKey: ["sipTrunks"],
    queryFn: listSIPTrunks,
    refetchInterval: DASHBOARD_REFRESH_MS,
    enabled: admin,
  });
  const incidents = useQuery({
    queryKey: ["incidents", "counts"],
    queryFn: countIncidents,
    refetchInterval: DASHBOARD_REFRESH_MS,
  });
  const calls = useQuery({
    queryKey: ["calls", "counts"],
    queryFn: () => countCalls(),
    refetchInterval: DASHBOARD_REFRESH_MS,
  });

  const metrics = useQuery({
    queryKey: ["metrics"],
    queryFn: getMetrics,
    refetchInterval: DASHBOARD_REFRESH_MS,
    enabled: admin,
  });

  const failedToLoad = (q: { error: Error | null; data: unknown }) =>
    !!q.error && q.data === undefined;
  const metricCard = {
    loading: metrics.isPending,
    error: failedToLoad(metrics),
  };

  const samples = metrics.data ?? [];
  const memory = sumOf(samples, "process_resident_memory_bytes");
  const database = sumOf(samples, "ellapsap_database_storage_bytes");
  const startedAt = sumOf(samples, "process_start_time_seconds");
  const down = connectionsCaption(smscs.data ?? []);
  const { queue, offset } = useQueue();
  const [showingQueue, setShowingQueue] = useState(false);
  const waiting = queue?.items ?? [];
  const abandoned = queue?.abandoned.length ?? 0;
  const now = useNow(waiting.length > 0);
  const longest = waiting[0]
    ? waitedSeconds(waiting[0].waiting_since, offset, now)
    : 0;
  const waitingCaption = [
    waiting.length > 1
      ? `Oldest ${formatWait(longest)}`
      : waiting.length === 1
        ? `Waiting ${formatWait(longest)}`
        : "Calls and texts",
    abandoned > 0 ? `${abandoned} abandoned, not called back` : "",
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <Box component="section" aria-labelledby="dashboard-title">
      <PageHeader id="dashboard-title" title="Dashboard" />
      {showingQueue && <QueueDialog onClose={() => setShowingQueue(false)} />}

      <Section title="Overview" first>
        <Grid size={QUARTER}>
          <KpiCard
            title="Open Incidents"
            hint="Incidents open now."
            loading={incidents.isPending}
            error={failedToLoad(incidents)}
            value={incidents.data ? String(incidents.data.open) : undefined}
            caption={
              incidents.data
                ? `${incidents.data.active} with a call in progress`
                : undefined
            }
            to="/incidents"
          />
        </Grid>
        <Grid size={QUARTER}>
          <KpiCard
            title="Waiting"
            hint="Emergency calls and texts waiting for a call taker now, and abandoned calls not called back."
            loading={queue === null}
            value={
              queue ? (
                <Ratio
                  value={String(waiting.length)}
                  color={waiting.length > 0 ? "error.main" : undefined}
                />
              ) : undefined
            }
            caption={queue ? waitingCaption : undefined}
            onClick={() => setShowingQueue(true)}
          />
        </Grid>
        <Grid size={QUARTER}>
          <KpiCard
            title="In Progress"
            hint="Calls answered now, and callbacks ringing at the caller now."
            loading={calls.isPending}
            error={failedToLoad(calls)}
            value={calls.data ? String(calls.data.in_progress) : undefined}
            caption="Answered or calling back"
            to="/incidents"
          />
        </Grid>
        <Grid size={QUARTER}>
          <KpiCard
            title="Call Takers"
            hint="Call takers with Ella PSAP open and available, for whom emergencies ring."
            loading={queue === null}
            value={
              queue ? (
                <Ratio
                  value={String(queue.available)}
                  color={queue.available === 0 ? "error.main" : undefined}
                />
              ) : undefined
            }
            caption={
              queue
                ? queue.available === 0
                  ? "Nobody hears an emergency"
                  : "Available"
                : undefined
            }
            to={admin ? "/call-takers" : undefined}
          />
        </Grid>
      </Section>

      <Section title="Calls">
        <Grid size={TWO_THIRDS}>
          <Panel
            title="Last 24 Hours"
            to="/incidents"
            loading={calls.isPending}
            error={failedToLoad(calls)}
            alignTop
          >
            {calls.data && <Outcomes counts={calls.data} />}
          </Panel>
        </Grid>
        <Grid size={THIRD}>
          <Panel
            title="Answer Time, Last 24 Hours"
            loading={calls.isPending}
            error={failedToLoad(calls)}
          >
            {calls.data && <AnswerTime counts={calls.data} />}
          </Panel>
        </Grid>
      </Section>

      {admin && (
        <Section title="System">
          <Grid size={QUARTER}>
            <KpiCard
              title="Connections"
              hint={
                down
                  ? `SIP trunks and SMSCs configured. ${down}.`
                  : "SIP trunks and SMSCs configured, the networks that send emergency calls and texts."
              }
              loading={trunks.isPending || smscs.isPending}
              error={failedToLoad(trunks) || failedToLoad(smscs)}
              value={
                trunks.data && smscs.data ? (
                  <Stack direction="row" spacing={4}>
                    <Count value={trunks.data.length} label="SIP Trunks" />
                    <Count
                      value={smscs.data.length}
                      label="SMSCs"
                      warn={down !== undefined}
                    />
                  </Stack>
                ) : undefined
              }
              to="/connections"
            />
          </Grid>
          <Grid size={QUARTER}>
            <KpiCard
              title="Process Memory"
              hint="RAM used by the Ella PSAP process (resident set size): what the operating system and a container memory limit count."
              {...metricCard}
              value={memory === undefined ? "N/A" : formatBytes(memory)}
            />
          </Grid>
          <Grid size={QUARTER}>
            <KpiCard
              title="Database Size"
              hint="Size of the database on disk, its write-ahead log included."
              {...metricCard}
              value={database === undefined ? "N/A" : formatBytes(database)}
            />
          </Grid>
          <Grid size={QUARTER}>
            <KpiCard
              title="Up Since"
              hint="Time when the Ella PSAP process was started."
              {...metricCard}
              value={
                startedAt === undefined
                  ? "N/A"
                  : formatDateTime(new Date(startedAt * 1000).toISOString())
              }
            />
          </Grid>
        </Section>
      )}
    </Box>
  );
}

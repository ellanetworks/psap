import type { ReactNode } from "react";
import { Box } from "@mui/material";
import Grid from "@mui/material/Grid";
import { useQuery } from "@tanstack/react-query";
import { KpiCard, QUARTER, Ratio, Section } from "@/components/DashboardPanels";
import PageHeader from "@/components/PageHeader";
import { getMetrics, sumOf } from "@/queries/metrics";
import { useAuth } from "@/contexts/AuthContext";
import { listSMSCs, smscStatus, type SMSC } from "@/queries/smscs";
import { countCalls } from "@/queries/calls";
import { countTexts } from "@/queries/texts";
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

function smscHealth(smscs: SMSC[]): {
  hint: string;
  value: ReactNode;
  caption?: string;
} {
  const enabled = smscs.filter((s) => s.enabled);
  if (enabled.length === 0) {
    return { hint: "No SMSC is enabled.", value: "None" };
  }
  const bound = enabled.filter((s) => smscStatus(s) === "bound").length;
  return {
    hint: "Enabled SMSCs with every session bound, out of all enabled SMSCs.",
    value: (
      <Ratio
        value={`${bound}/${enabled.length}`}
        color={
          bound === 0
            ? "error.main"
            : bound < enabled.length
              ? "warning.main"
              : undefined
        }
      />
    ),
    caption: "Bound",
  };
}

export default function Dashboard() {
  const admin = useAuth().can("settings:update");
  const smscs = useQuery({
    queryKey: ["smscs"],
    queryFn: listSMSCs,
    refetchInterval: DASHBOARD_REFRESH_MS,
    enabled: admin,
  });
  const calls = useQuery({
    queryKey: ["calls", "counts"],
    queryFn: countCalls,
    refetchInterval: DASHBOARD_REFRESH_MS,
  });
  const counts = useQuery({
    queryKey: ["texts", "counts"],
    queryFn: countTexts,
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
  const smsc = smscHealth(smscs.data ?? []);

  return (
    <Box component="section" aria-labelledby="dashboard-title">
      <PageHeader id="dashboard-title" title="Dashboard" />

      <Section title="Overview" first>
        <Grid size={QUARTER}>
          <KpiCard
            title="Calls"
            hint="Calls ringing now, and calls received in the last 24 hours."
            loading={calls.isPending}
            error={failedToLoad(calls)}
            value={
              calls.data ? (
                <Ratio
                  value={String(calls.data.ringing)}
                  color={calls.data.ringing > 0 ? "error.main" : undefined}
                />
              ) : undefined
            }
            caption={
              calls.data
                ? `Ringing · ${calls.data.received} in 24 h, ${calls.data.abandoned} abandoned`
                : undefined
            }
            to="/calls"
          />
        </Grid>
        <Grid size={QUARTER}>
          <KpiCard
            title="Texts"
            hint="Texts received and sent in the last 24 hours."
            loading={counts.isPending}
            error={failedToLoad(counts)}
            value={counts.data ? String(counts.data.received) : undefined}
            caption={
              counts.data
                ? `Received in 24 h · ${counts.data.sent} sent`
                : undefined
            }
            to="/texts"
          />
        </Grid>
        {admin && (
          <Grid size={QUARTER}>
            <KpiCard
              title="SMSCs"
              hint={smsc.hint}
              loading={smscs.isPending}
              error={failedToLoad(smscs)}
              value={smsc.value}
              caption={smsc.caption}
              to="/smscs"
            />
          </Grid>
        )}
      </Section>

      {admin && (
        <Section title="System">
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

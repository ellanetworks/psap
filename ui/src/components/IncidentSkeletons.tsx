import { Box, Paper, Skeleton, Stack } from "@mui/material";
import PanelHeader, { PANEL_SX } from "@/components/PanelHeader";

export function EntriesSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <Stack spacing={1} aria-hidden>
      {Array.from({ length: rows }, (_, n) => (
        <Skeleton key={n} variant="rounded" height={56} />
      ))}
    </Stack>
  );
}

export function LocationSkeleton() {
  return (
    <Stack spacing={2} aria-hidden>
      <Skeleton variant="rounded" height={320} />
      <Skeleton variant="text" width="60%" />
      <Skeleton variant="text" width="40%" />
    </Stack>
  );
}

export function PanelSkeleton({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <Paper
      variant="outlined"
      aria-label={title}
      aria-busy
      sx={{ ...PANEL_SX, minHeight: { xs: 320, xl: 0 } }}
    >
      <PanelHeader title={title} />
      <Box sx={{ p: 2, overflow: "hidden", flexGrow: 1 }}>{children}</Box>
    </Paper>
  );
}

export function SummarySkeleton() {
  return (
    <Box sx={{ display: "flex", flexWrap: "wrap", columnGap: 4, rowGap: 1.5 }}>
      {[110, 60, 50, 60].map((w, n) => (
        <Box key={n} aria-hidden>
          <Skeleton variant="text" width={48} sx={{ fontSize: "0.75rem" }} />
          <Skeleton variant="text" width={w} />
        </Box>
      ))}
    </Box>
  );
}

import { Alert, Box, Chip, Link, type ChipProps } from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { useQuery } from "@tanstack/react-query";
import { Link as RouterLink } from "react-router-dom";
import PageHeader from "@/components/PageHeader";
import RetentionSetting from "@/components/RetentionSetting";
import { useAuth } from "@/contexts/AuthContext";
import {
  getCallRetention,
  listCalls,
  updateCallRetention,
  STATE_LABELS,
  type Call,
  type CallState,
} from "@/queries/calls";
import { formatDateTime } from "@/utils/dates";
import { GRID_SX } from "@/utils/layout";

export const CALLS_REFRESH_MS = 2000;

export const STATE_COLORS: Record<CallState, ChipProps["color"]> = {
  ringing: "error",
  calling: "info",
  answered: "success",
  abandoned: "warning",
  unanswered: "warning",
  failed: "error",
  ended: "default",
};

const columns: GridColDef<Call>[] = [
  {
    field: "callback",
    headerName: "Callback number",
    flex: 1,
    minWidth: 180,
    renderCell: ({ row }) => (
      <Link
        component={RouterLink}
        to={`/calls/${row.id}`}
        variant="body2"
        sx={{ color: "link", textDecoration: "underline" }}
      >
        {row.callback || "Unknown"}
      </Link>
    ),
  },
  {
    field: "direction",
    headerName: "Direction",
    width: 120,
    valueFormatter: (v: Call["direction"]) =>
      v === "out" ? "Callback" : "Emergency",
  },
  { field: "service", headerName: "Service", flex: 1, minWidth: 160 },
  {
    field: "state",
    headerName: "State",
    width: 130,
    renderCell: ({ row }) => (
      <Chip
        size="small"
        variant="outlined"
        label={STATE_LABELS[row.state]}
        color={STATE_COLORS[row.state]}
      />
    ),
  },
  {
    field: "created_at",
    headerName: "Started",
    width: 150,
    valueFormatter: (v: string) => formatDateTime(v),
  },
];

export default function Calls() {
  const admin = useAuth().can("settings:update");
  const calls = useQuery({
    queryKey: ["calls"],
    queryFn: listCalls,
    refetchInterval: CALLS_REFRESH_MS,
  });

  return (
    <Box>
      <PageHeader
        id="calls"
        title="Calls"
        count={calls.data?.length}
        description="Emergency calls received by this PSAP, and their callbacks."
      />
      {admin && (
        <Box sx={{ display: "flex", justifyContent: "flex-end", mb: 2 }}>
          <RetentionSetting
            noun="call"
            queryKey={["calls", "retention"]}
            get={getCallRetention}
            update={updateCallRetention}
          />
        </Box>
      )}
      {calls.isError && <Alert severity="error">{calls.error.message}</Alert>}
      <DataGrid
        aria-labelledby="calls"
        rows={calls.data ?? []}
        columns={columns}
        loading={calls.isPending}
        disableRowSelectionOnClick
        hideFooter
        autoHeight
        localeText={{ noRowsLabel: "No calls." }}
        sx={GRID_SX}
      />
    </Box>
  );
}

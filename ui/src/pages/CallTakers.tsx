import { Box, Chip, Link, Switch } from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link as RouterLink } from "react-router-dom";
import PageHeader from "@/components/PageHeader";
import QueryAlert from "@/components/QueryAlert";
import QueueSetting from "@/components/QueueSetting";
import { errorMessage, useSnackbar } from "@/contexts/SnackbarContext";
import { incidentPath, shortId } from "@/queries/incidents";
import { listCallTakers, type CallTaker } from "@/queries/queue";
import { roleLabels, updateUserAvailability } from "@/queries/users";
import { GRID_SX, GRID_LOADING } from "@/utils/layout";

const queryKey = ["call-takers"];

function AvailabilitySwitch({ taker }: { taker: CallTaker }) {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const update = useMutation({
    mutationFn: (available: boolean) =>
      updateUserAvailability(taker.email, available),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey });
      void client.invalidateQueries({ queryKey: ["users", "me"] });
    },
    onError: (err) =>
      showSnackbar(`Could not update: ${errorMessage(err)}`, "error"),
  });

  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <Switch
        size="small"
        checked={taker.available}
        disabled={update.isPending}
        onChange={(e) => update.mutate(e.target.checked)}
        slotProps={{
          input: { "aria-label": `Emergencies ring for ${taker.email}` },
        }}
      />
      {taker.available ? "Available" : "Not available"}
    </Box>
  );
}

const columns: GridColDef<CallTaker>[] = [
  {
    field: "email",
    headerName: "Call taker",
    flex: 1,
    minWidth: 200,
    renderCell: ({ row }) => (
      <Link
        component={RouterLink}
        to={`/users/${encodeURIComponent(row.email)}`}
        variant="body2"
        sx={{ color: "link", textDecoration: "underline" }}
      >
        {row.email}
      </Link>
    ),
  },
  {
    field: "role_id",
    headerName: "Role",
    width: 130,
    valueGetter: (_value, row) => roleLabels[row.role_id],
  },
  {
    field: "online",
    headerName: "Status",
    width: 120,
    renderCell: ({ row }) => (
      <Chip
        size="small"
        variant="outlined"
        color={row.online ? "success" : "default"}
        label={row.online ? "Online" : "Offline"}
      />
    ),
  },
  {
    field: "available",
    headerName: "Availability",
    width: 190,
    renderCell: ({ row }) => <AvailabilitySwitch taker={row} />,
  },
  {
    field: "call",
    headerName: "On a call",
    flex: 0.6,
    minWidth: 160,
    renderCell: ({ row }) =>
      row.call ? (
        <Link
          component={RouterLink}
          to={incidentPath(row.call.incident_id)}
          variant="body2"
          sx={{ color: "link", textDecoration: "underline" }}
        >
          {shortId(row.call.incident_id)} · {row.call.number}
        </Link>
      ) : (
        ""
      ),
  },
];

export default function CallTakers() {
  const takers = useQuery({
    queryKey,
    queryFn: listCallTakers,
    refetchInterval: 10_000,
  });
  const items = takers.data?.items;

  return (
    <Box component="section" aria-labelledby="call-takers-title">
      <PageHeader
        id="call-takers-title"
        title="Call Takers"
        count={items?.length}
        description="Who has Ella PSAP open, and for whom incoming emergencies ring."
      />
      <Box sx={{ display: "flex", justifyContent: "flex-end", mb: 2 }}>
        <QueueSetting />
      </Box>
      <QueryAlert query={takers} subject="call takers" />
      {!takers.isError && (
        <DataGrid
          aria-label="Call takers"
          rows={items ?? []}
          loading={takers.isPending}
          slotProps={GRID_LOADING}
          columns={columns}
          getRowId={(row) => row.email}
          disableColumnMenu
          disableRowSelectionOnClick
          disableVirtualization
          hideFooter
          autoHeight
          localeText={{ noRowsLabel: "No call takers." }}
          sx={GRID_SX}
        />
      )}
    </Box>
  );
}

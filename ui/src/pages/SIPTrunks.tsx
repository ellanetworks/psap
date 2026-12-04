import { useState } from "react";
import { Alert, Box, Button, Chip, IconButton, Tooltip } from "@mui/material";
import DeleteIcon from "@mui/icons-material/Delete";
import EditIcon from "@mui/icons-material/Edit";
import DisableIcon from "@mui/icons-material/PauseCircle";
import EnableIcon from "@mui/icons-material/PlayCircle";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import ConfirmDialog from "@/components/ConfirmDialog";
import PageHeader from "@/components/PageHeader";
import SIPTrunkDialog from "@/components/SIPTrunkDialog";
import { errorMessage, useSnackbar } from "@/contexts/SnackbarContext";
import {
  deleteSIPTrunk,
  listSIPTrunks,
  updateSIPTrunk,
  type SIPTrunk,
} from "@/queries/sipTrunks";
import { GRID_SX, GRID_LOADING } from "@/utils/layout";

const gridSx = {
  ...GRID_SX,
  "& .MuiDataGrid-cell": {
    ...GRID_SX["& .MuiDataGrid-cell"],
    display: "flex",
    alignItems: "center",
  },
};

export default function SIPTrunks() {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const trunks = useQuery({ queryKey: ["sipTrunks"], queryFn: listSIPTrunks });
  const [editing, setEditing] = useState<SIPTrunk | "new" | null>(null);
  const [deleting, setDeleting] = useState<string | null>(null);

  const remove = useMutation({
    mutationFn: deleteSIPTrunk,
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["sipTrunks"] });
      showSnackbar("SIP trunk deleted", "success");
      setDeleting(null);
    },
    onError: (err) => {
      showSnackbar(errorMessage(err), "error");
      setDeleting(null);
    },
  });

  const toggle = useMutation({
    mutationFn: (t: SIPTrunk) => updateSIPTrunk({ ...t, enabled: !t.enabled }),
    onSuccess: (s) => {
      void client.invalidateQueries({ queryKey: ["sipTrunks"] });
      showSnackbar(
        `${s.name} ${s.enabled ? "enabled" : "disabled"}`,
        "success",
      );
    },
    onError: (err) => showSnackbar(errorMessage(err), "error"),
  });

  const columns: GridColDef<SIPTrunk>[] = [
    { field: "name", headerName: "Name", flex: 1, minWidth: 120 },
    {
      field: "inbound_cidrs",
      headerName: "Inbound networks",
      flex: 2,
      minWidth: 180,
      valueGetter: (_, row) => row.inbound_cidrs.join(", "),
    },
    {
      field: "status",
      headerName: "Status",
      width: 120,
      sortable: false,
      renderCell: ({ row }) => (
        <Chip
          label={row.enabled ? "Enabled" : "Disabled"}
          size="small"
          color={row.enabled ? "success" : "default"}
          variant="outlined"
        />
      ),
    },
    {
      field: "actions",
      headerName: "Actions",
      width: 150,
      sortable: false,
      renderCell: ({ row }) => (
        <Box>
          {row.enabled ? (
            <Tooltip title="Disable">
              <IconButton
                aria-label={`Disable ${row.name}`}
                onClick={() => toggle.mutate(row)}
                disabled={toggle.isPending}
              >
                <DisableIcon color="primary" />
              </IconButton>
            </Tooltip>
          ) : (
            <Tooltip title="Enable">
              <IconButton
                aria-label={`Enable ${row.name}`}
                onClick={() => toggle.mutate(row)}
                disabled={toggle.isPending}
              >
                <EnableIcon color="primary" />
              </IconButton>
            </Tooltip>
          )}
          <Tooltip title={`Edit ${row.name}`}>
            <IconButton
              aria-label={`Edit ${row.name}`}
              onClick={() => setEditing(row)}
            >
              <EditIcon color="primary" />
            </IconButton>
          </Tooltip>
          <Tooltip title={`Delete ${row.name}`}>
            <IconButton
              aria-label={`Delete ${row.name}`}
              onClick={() => setDeleting(row.name)}
            >
              <DeleteIcon color="primary" />
            </IconButton>
          </Tooltip>
        </Box>
      ),
    },
  ];

  return (
    <Box>
      <PageHeader
        variant="section"
        id="sip-trunks"
        title="SIP Trunks"
        count={trunks.data?.length}
        description="Networks that send emergency calls to this PSAP."
        action={
          <Button variant="contained" onClick={() => setEditing("new")}>
            Add
          </Button>
        }
      />
      {trunks.isError && <Alert severity="error">{trunks.error.message}</Alert>}
      <DataGrid
        aria-labelledby="sip-trunks"
        rows={trunks.data ?? []}
        columns={columns}
        getRowId={(row) => row.name}
        loading={trunks.isPending}
        slotProps={GRID_LOADING}
        disableRowSelectionOnClick
        hideFooter
        autoHeight
        sx={gridSx}
      />
      {editing && (
        <SIPTrunkDialog
          trunk={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting}?`}
          description="Ella PSAP refuses the calls of this network once its trunk is deleted."
          confirmLabel="Delete"
          pendingLabel="Deleting…"
          pending={remove.isPending}
          onConfirm={() => remove.mutate(deleting)}
          onClose={() => setDeleting(null)}
        />
      )}
    </Box>
  );
}

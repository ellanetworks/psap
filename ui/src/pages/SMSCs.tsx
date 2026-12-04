import { useState } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  IconButton,
  Stack,
  Tooltip,
} from "@mui/material";
import DeleteIcon from "@mui/icons-material/Delete";
import EditIcon from "@mui/icons-material/Edit";
import DisableIcon from "@mui/icons-material/PauseCircle";
import EnableIcon from "@mui/icons-material/PlayCircle";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import ConfirmDialog from "@/components/ConfirmDialog";
import PageHeader from "@/components/PageHeader";
import SMSCDialog from "@/components/SMSCDialog";
import SMSCStatusChip from "@/components/SMSCStatusChip";
import { errorMessage, useSnackbar } from "@/contexts/SnackbarContext";
import { deleteSMSC, listSMSCs, updateSMSC, type SMSC } from "@/queries/smscs";
import { GRID_SX, GRID_LOADING } from "@/utils/layout";

export const SMSCS_REFRESH_MS = 3000;

const gridSx = {
  ...GRID_SX,
  "& .MuiDataGrid-cell": {
    ...GRID_SX["& .MuiDataGrid-cell"],
    display: "flex",
    alignItems: "center",
  },
};

export default function SMSCs() {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const smscs = useQuery({
    queryKey: ["smscs"],
    queryFn: listSMSCs,
    refetchInterval: SMSCS_REFRESH_MS,
  });
  const [editing, setEditing] = useState<SMSC | "new" | null>(null);
  const [deleting, setDeleting] = useState<string | null>(null);

  const remove = useMutation({
    mutationFn: deleteSMSC,
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["smscs"] });
      showSnackbar("SMSC deleted", "success");
      setDeleting(null);
    },
    onError: (err) => {
      showSnackbar(errorMessage(err), "error");
      setDeleting(null);
    },
  });

  const toggle = useMutation({
    mutationFn: (s: SMSC) =>
      updateSMSC({
        name: s.name,
        enabled: !s.enabled,
        addresses: s.addresses,
        texts: s.texts,
        aml: s.aml,
        tls: s.tls,
      }),
    onSuccess: (s) => {
      void client.invalidateQueries({ queryKey: ["smscs"] });
      showSnackbar(
        `${s.name} ${s.enabled ? "enabled" : "disabled"}`,
        "success",
      );
    },
    onError: (err) => showSnackbar(errorMessage(err), "error"),
  });

  const columns: GridColDef<SMSC>[] = [
    { field: "name", headerName: "Name", flex: 1, minWidth: 120 },
    {
      field: "addresses",
      headerName: "Addresses",
      flex: 2,
      minWidth: 180,
      valueGetter: (_, row) => row.addresses.join(", "),
    },
    {
      field: "accounts",
      headerName: "Accounts",
      flex: 1,
      minWidth: 130,
      sortable: false,
      renderCell: ({ row }) => (
        <Stack direction="row" spacing={1}>
          <Chip label="Texts" size="small" variant="outlined" />
          {row.aml && <Chip label="AML" size="small" variant="outlined" />}
        </Stack>
      ),
    },
    {
      field: "status",
      headerName: "Status",
      width: 160,
      sortable: false,
      renderCell: ({ row }) => <SMSCStatusChip smsc={row} />,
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
        id="smscs"
        title="SMSCs"
        count={smscs.data?.length}
        description="SMSCs that deliver emergency texts and AML to this PSAP."
        action={
          <Button variant="contained" onClick={() => setEditing("new")}>
            Add
          </Button>
        }
      />
      {smscs.isError && <Alert severity="error">{smscs.error.message}</Alert>}
      <DataGrid
        aria-labelledby="smscs"
        rows={smscs.data ?? []}
        columns={columns}
        getRowId={(row) => row.name}
        loading={smscs.isPending}
        slotProps={GRID_LOADING}
        disableRowSelectionOnClick
        hideFooter
        autoHeight
        sx={gridSx}
      />
      {editing && (
        <SMSCDialog
          smsc={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting}?`}
          description="Texts and handset locations from this SMSC stop arriving."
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

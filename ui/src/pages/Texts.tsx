import { useState } from "react";
import { Alert, Box, Button, Chip, Link } from "@mui/material";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { useQuery } from "@tanstack/react-query";
import { Link as RouterLink, useNavigate } from "react-router-dom";
import NewTextDialog from "@/components/NewTextDialog";
import PageHeader from "@/components/PageHeader";
import RetentionSetting from "@/components/RetentionSetting";
import { useAuth } from "@/contexts/AuthContext";
import {
  listConversations,
  type Conversation,
  getTextRetention,
  updateTextRetention,
} from "@/queries/texts";
import { GRID_SX } from "@/utils/layout";
import { formatDateTime } from "@/utils/dates";

export const TEXTS_REFRESH_MS = 2000;

const conversationPath = (msisdn: string) =>
  `/texts/${encodeURIComponent(msisdn)}`;

const gridSx = {
  ...GRID_SX,
  "& .MuiDataGrid-cell": {
    ...GRID_SX["& .MuiDataGrid-cell"],
    display: "flex",
    alignItems: "center",
  },
};

const columns: GridColDef<Conversation>[] = [
  {
    field: "msisdn",
    headerName: "Phone",
    flex: 1,
    minWidth: 140,
    renderCell: ({ row }) => (
      <Link
        component={RouterLink}
        to={conversationPath(row.msisdn)}
        variant="body2"
        sx={{ color: "link", textDecoration: "underline" }}
      >
        {row.msisdn}
      </Link>
    ),
  },
  {
    field: "number",
    headerName: "Texted",
    width: 100,
    renderCell: ({ row }) =>
      row.number ? (
        <Chip label={row.number} size="small" variant="outlined" />
      ) : (
        "—"
      ),
  },
  {
    field: "last",
    headerName: "Last text",
    flex: 3,
    minWidth: 200,
    sortable: false,
    valueGetter: (_, row) =>
      `${row.last.direction === "out" ? "You: " : ""}${row.last.text}`,
  },
  { field: "texts", headerName: "Texts", width: 80, type: "number" },
  {
    field: "last_at",
    headerName: "Last activity",
    width: 150,
    valueGetter: (_, row) => row.last.created_at,
    valueFormatter: (value: string) => formatDateTime(value),
  },
];

export default function Texts() {
  const admin = useAuth().can("settings:update");
  const navigate = useNavigate();
  const [creating, setCreating] = useState(false);
  const conversations = useQuery({
    queryKey: ["texts", "conversations"],
    queryFn: listConversations,
    refetchInterval: TEXTS_REFRESH_MS,
  });

  return (
    <Box>
      <PageHeader
        id="texts"
        title="Texts"
        count={conversations.data?.length}
        description="Emergency texts from phones, and the replies of this PSAP."
        action={
          <Button
            variant="contained"
            color="success"
            onClick={() => setCreating(true)}
          >
            New text
          </Button>
        }
      />
      {admin && (
        <Box sx={{ display: "flex", justifyContent: "flex-end", mb: 2 }}>
          <RetentionSetting
            noun="text"
            queryKey={["texts", "retention"]}
            get={getTextRetention}
            update={updateTextRetention}
          />
        </Box>
      )}
      {conversations.isError && (
        <Alert severity="error">{conversations.error.message}</Alert>
      )}
      <DataGrid
        aria-label="Conversations"
        rows={conversations.data ?? []}
        columns={columns}
        getRowId={(row) => row.msisdn}
        loading={conversations.isPending}
        disableRowSelectionOnClick
        hideFooter
        autoHeight
        sx={gridSx}
      />
      {creating && (
        <NewTextDialog
          onSent={(t) => navigate(conversationPath(t.msisdn))}
          onClose={() => setCreating(false)}
        />
      )}
    </Box>
  );
}

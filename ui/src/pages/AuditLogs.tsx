import { useMemo, useState } from "react";
import {
  Box,
  IconButton,
  InputAdornment,
  TextField,
  Typography,
} from "@mui/material";
import ClearIcon from "@mui/icons-material/Clear";
import EditIcon from "@mui/icons-material/Edit";
import {
  DataGrid,
  type GridColDef,
  type GridPaginationModel,
} from "@mui/x-data-grid";
import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useSearchParams } from "react-router-dom";
import PageHeader from "@/components/PageHeader";
import QueryAlert from "@/components/QueryAlert";
import RetentionDialog from "@/components/RetentionDialog";
import TimeRangePicker, {
  ANY_RANGE,
  AUDIT_RANGES,
  timeRangeFilter,
  timeRangeParams,
} from "@/components/TimeRangePicker";
import { useDebouncedState } from "@/hooks/useDebouncedState";
import { useTimeRangeSearchParams } from "@/hooks/useTimeRangeSearchParams";
import {
  getAuditRetention,
  listAuditLogs,
  updateAuditRetention,
  type AuditLog,
} from "@/queries/audit";
import { formatDateTime } from "@/utils/dates";
import { GRID_LOADING, GRID_SX } from "@/utils/layout";

const MAX_FILTER_LENGTH = 64;
const retentionKey = ["audit", "retention"];

const columns: GridColDef<AuditLog>[] = [
  {
    field: "timestamp",
    headerName: "Time",
    width: 170,
    valueFormatter: (v: string) => formatDateTime(v),
  },
  { field: "user", headerName: "User", flex: 1, minWidth: 180 },
  { field: "action", headerName: "Action", flex: 1, minWidth: 180 },
  { field: "ip", headerName: "IP address", width: 140 },
  {
    field: "details",
    headerName: "Details",
    flex: 3,
    minWidth: 240,
    renderCell: ({ value }) => (
      <Box
        component="span"
        title={value}
        sx={{ overflow: "hidden", textOverflow: "ellipsis" }}
      >
        {value}
      </Box>
    ),
  },
];

function Filter({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <TextField
      label={label}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      size="small"
      sx={{ minWidth: 220 }}
      slotProps={{
        htmlInput: { maxLength: MAX_FILTER_LENGTH },
        input: {
          endAdornment: value ? (
            <InputAdornment position="end">
              <IconButton
                aria-label={`Clear ${label.toLowerCase()}`}
                size="small"
                edge="end"
                onClick={() => onChange("")}
              >
                <ClearIcon fontSize="small" />
              </IconButton>
            </InputAdornment>
          ) : undefined,
        },
      }}
    />
  );
}

function AuditRetention() {
  const client = useQueryClient();
  const retention = useQuery({
    queryKey: retentionKey,
    queryFn: getAuditRetention,
  });
  const [editing, setEditing] = useState(false);

  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <Typography variant="body2" color="textSecondary">
        Retention: <strong>{retention.data?.days ?? "…"}</strong> days
      </Typography>
      <IconButton
        aria-label="Edit audit log retention"
        size="small"
        color="primary"
        onClick={() => setEditing(true)}
        disabled={!retention.data}
      >
        <EditIcon fontSize="small" />
      </IconButton>
      {editing && retention.data && (
        <RetentionDialog
          title="Edit Audit Log Retention"
          description="Audit logs older than this many days are deleted."
          itemLabel="audit logs"
          failure="Failed to update the audit log retention"
          initialDays={retention.data.days}
          onUpdate={(days) =>
            updateAuditRetention(days).then((r) =>
              client.setQueryData(retentionKey, r),
            )
          }
          onClose={() => setEditing(false)}
        />
      )}
    </Box>
  );
}

export default function AuditLogs() {
  const [params] = useSearchParams();
  const [user, appliedUser, setUser] = useDebouncedState(
    params.get("user") ?? "",
  );
  const [action, appliedAction, setAction] = useDebouncedState(
    params.get("action") ?? "",
  );
  const [timeRange, setTimeRange] = useTimeRangeSearchParams({
    defaultPreset: ANY_RANGE,
  });
  const timeFilter = useMemo(() => timeRangeFilter(timeRange), [timeRange]);
  const [pagination, setPagination] = useState<GridPaginationModel>({
    page: 0,
    pageSize: 25,
  });
  const firstPage = () => setPagination((p) => ({ ...p, page: 0 }));
  const filters = {
    user: appliedUser.trim() || undefined,
    action: appliedAction.trim() || undefined,
    ...timeRangeParams(timeFilter, { ranges: AUDIT_RANGES }),
  };
  const logs = useQuery({
    queryKey: ["audit", "logs", pagination, filters],
    queryFn: () =>
      listAuditLogs({
        page: pagination.page + 1,
        perPage: pagination.pageSize,
        ...filters,
      }),
    placeholderData: keepPreviousData,
  });
  const { data } = logs;

  return (
    <Box component="section" aria-labelledby="audit-title">
      <PageHeader
        id="audit-title"
        title="Audit Logs"
        count={data?.total_count}
        description="Who did what, and when."
        action={<AuditRetention />}
        filters={
          <>
            <TimeRangePicker
              value={timeRange}
              onChange={(v) => {
                setTimeRange(v);
                firstPage();
              }}
              ranges={AUDIT_RANGES}
            />
            <Filter
              label="User"
              value={user}
              onChange={(v) => {
                setUser(v);
                firstPage();
              }}
            />
            <Filter
              label="Action"
              value={action}
              onChange={(v) => {
                setAction(v);
                firstPage();
              }}
            />
          </>
        }
      />
      <QueryAlert query={logs} subject="audit logs" />
      {!logs.isError && (
        <DataGrid
          aria-label="Audit logs"
          rows={data?.items ?? []}
          loading={logs.isPending}
          slotProps={GRID_LOADING}
          columns={columns}
          paginationMode="server"
          rowCount={data?.total_count ?? 0}
          paginationModel={pagination}
          onPaginationModelChange={setPagination}
          pageSizeOptions={[25, 50, 100]}
          disableColumnMenu
          disableColumnSorting
          disableRowSelectionOnClick
          disableVirtualization
          autoHeight
          localeText={{ noRowsLabel: "No audit logs." }}
          sx={GRID_SX}
        />
      )}
    </Box>
  );
}

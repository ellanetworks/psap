import { useMemo, useState } from "react";
import {
  Autocomplete,
  Box,
  IconButton,
  MenuItem,
  TextField,
  Typography,
} from "@mui/material";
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
  listAuditFilters,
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

function UserFilter({
  value,
  options,
  onChange,
}: {
  value: string;
  options: string[];
  onChange: (v: string) => void;
}) {
  return (
    <Autocomplete
      freeSolo
      options={options}
      inputValue={value}
      onInputChange={(_, v) => onChange(v)}
      sx={{ minWidth: 260 }}
      renderInput={(params) => (
        <TextField
          {...params}
          label="User"
          size="small"
          slotProps={{
            ...params.slotProps,
            htmlInput: {
              ...params.slotProps.htmlInput,
              maxLength: MAX_FILTER_LENGTH,
            },
          }}
        />
      )}
    />
  );
}

function ActionFilter({
  value,
  options,
  onChange,
}: {
  value: string;
  options: string[];
  onChange: (v: string) => void;
}) {
  const choices =
    value && !options.includes(value) ? [value, ...options] : options;

  return (
    <TextField
      select
      label="Action"
      value={value}
      onChange={(e) => onChange(e.target.value)}
      size="small"
      sx={{ minWidth: 220 }}
    >
      <MenuItem value="">All actions</MenuItem>
      {choices.map((a) => (
        <MenuItem key={a} value={a}>
          {a}
        </MenuItem>
      ))}
    </TextField>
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
  const [action, setAction] = useState(params.get("action") ?? "");
  const choices = useQuery({
    queryKey: ["audit", "filters"],
    queryFn: listAuditFilters,
  });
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
    action: action || undefined,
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
            <UserFilter
              value={user}
              options={choices.data?.users ?? []}
              onChange={(v) => {
                setUser(v);
                firstPage();
              }}
            />
            <ActionFilter
              value={action}
              options={choices.data?.actions ?? []}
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

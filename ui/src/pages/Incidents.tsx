import { useEffect, useMemo, useRef, useState } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  IconButton,
  InputAdornment,
  Link,
  MenuItem,
  TextField,
  Tooltip,
  useMediaQuery,
  useTheme,
} from "@mui/material";
import ClearIcon from "@mui/icons-material/Clear";
import SearchIcon from "@mui/icons-material/Search";
import { DataGrid, type GridColDef } from "@mui/x-data-grid";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link as RouterLink, useNavigate } from "react-router-dom";
import CopyButton from "@/components/CopyButton";
import { STATE_COLORS } from "@/components/IncidentHistory";
import IncidentsMap from "@/components/IncidentsMap";
import NewIncidentDialog from "@/components/NewIncidentDialog";
import PageHeader from "@/components/PageHeader";
import RetentionSetting from "@/components/RetentionSetting";
import TimeRangePicker, {
  ANY_RANGE,
  AUDIT_RANGES,
  timeRangeFilter,
  timeRangeParams,
} from "@/components/TimeRangePicker";
import { useAuth } from "@/contexts/AuthContext";
import { useDebouncedState } from "@/hooks/useDebouncedState";
import { useTimeRangeSearchParams } from "@/hooks/useTimeRangeSearchParams";
import {
  incidentPath,
  incidentStatus,
  listIncidents,
  shortId,
  STATUS_COLORS,
  type Incident,
  type IncidentState,
} from "@/queries/incidents";
import { STATE_LABELS } from "@/queries/calls";
import { formatDateTime } from "@/utils/dates";
import { summarizeLocation } from "@/utils/locations";
import { GRID_SX, GRID_LOADING } from "@/utils/layout";

export const INCIDENTS_REFRESH_MS = 2000;
const MAX_SEARCH_LENGTH = 200;
const ROW_HEIGHT = 36;
const HEADER_HEIGHT = 40;
const FOOTER_HEIGHT = 54;
const FALLBACK_PAGE_SIZE = 25;

function useRowsThatFit() {
  const ref = useRef<HTMLDivElement>(null);
  const [height, setHeight] = useState(0);

  useEffect(() => {
    const box = ref.current;
    if (!box) return;
    const observer = new ResizeObserver(() => setHeight(box.clientHeight));
    observer.observe(box);
    return () => observer.disconnect();
  }, []);

  const rows = Math.floor(
    (height - HEADER_HEIGHT - FOOTER_HEIGHT) / ROW_HEIGHT,
  );
  return { ref, pageSize: rows > 0 ? rows : FALLBACK_PAGE_SIZE };
}
const MIN_GRID_HEIGHT = 320;

const gridSx = {
  ...GRID_SX,
  "& .MuiDataGrid-cell": {
    ...GRID_SX["& .MuiDataGrid-cell"],
    display: "flex",
    alignItems: "center",
  },
};

const channels = (i: Incident) =>
  [
    i.calls > 0 && `${i.calls} call${i.calls === 1 ? "" : "s"}`,
    i.texts > 0 && `${i.texts} text${i.texts === 1 ? "" : "s"}`,
  ]
    .filter(Boolean)
    .join(", ");

const lastCallCell = (row: Incident) =>
  row.last_call ? (
    <Chip
      size="small"
      variant="outlined"
      label={STATE_LABELS[row.last_call]}
      color={STATE_COLORS[row.last_call]}
    />
  ) : null;

const statusCell = (row: Incident) => {
  const status = incidentStatus(row);
  return (
    <Chip
      size="small"
      variant="outlined"
      label={status}
      color={STATUS_COLORS[status]}
    />
  );
};

const columns: GridColDef<Incident>[] = [
  {
    field: "id",
    headerName: "Incident",
    width: 150,
    renderCell: ({ row }) => (
      <Box sx={{ display: "flex", alignItems: "center", gap: 0.5 }}>
        <Link
          component={RouterLink}
          to={incidentPath(row.id)}
          variant="body2"
          title={row.id}
          sx={{
            color: "link",
            textDecoration: "underline",
            fontFamily: "monospace",
          }}
        >
          {shortId(row.id)}
        </Link>
        <CopyButton
          value={row.id}
          label={`the ID of incident ${shortId(row.id)}`}
        />
      </Box>
    ),
  },
  {
    field: "numbers",
    headerName: "Caller",
    flex: 1,
    minWidth: 140,
    sortable: false,
    valueGetter: (_, row) => row.numbers.join(", ") || "Unknown",
  },
  {
    field: "type",
    headerName: "Type",
    flex: 1.5,
    minWidth: 160,
    valueGetter: (_, row) => row.type_label ?? "",
    renderCell: ({ value }) =>
      value ? (
        <Box
          component="span"
          title={value}
          sx={{ overflow: "hidden", textOverflow: "ellipsis" }}
        >
          {value}
        </Box>
      ) : (
        <Box component="span" sx={{ color: "text.secondary" }}>
          —
        </Box>
      ),
  },
  {
    field: "location",
    headerName: "Location",
    flex: 2,
    minWidth: 180,
    sortable: false,
    valueGetter: (_, row) =>
      row.location
        ? summarizeLocation(row.location)
        : row.caller_location
          ? summarizeLocation(row.caller_location.location)
          : "",
    renderCell: ({ row, value }) =>
      row.location ? (
        value
      ) : value ? (
        <Tooltip title="Where the caller is. No emergency location yet.">
          <Box component="span" sx={{ color: "text.secondary" }}>
            {value}
          </Box>
        </Tooltip>
      ) : (
        <Box component="span" sx={{ color: "text.secondary" }}>
          —
        </Box>
      ),
  },
  {
    field: "channels",
    headerName: "Contacts",
    flex: 1,
    minWidth: 140,
    sortable: false,
    valueGetter: (_, row) => channels(row),
  },
  {
    field: "created_at",
    headerName: "Started",
    flex: 1,
    minWidth: 120,
    valueFormatter: (v: string) => formatDateTime(v),
  },
  {
    field: "last_activity_at",
    headerName: "Last activity",
    flex: 1,
    minWidth: 120,
    valueFormatter: (v: string) => formatDateTime(v),
  },
  {
    field: "last_call",
    headerName: "Last call",
    width: 140,
    valueGetter: (_, row) => (row.last_call ? STATE_LABELS[row.last_call] : ""),
    renderCell: ({ row }) => lastCallCell(row),
  },
  {
    field: "status",
    headerName: "Status",
    width: 120,
    valueGetter: (_, row) => incidentStatus(row),
    renderCell: ({ row }) => statusCell(row),
  },
];

type Filter = IncidentState | "all";

export default function Incidents() {
  const admin = useAuth().can("settings:update");
  const navigate = useNavigate();
  const [filter, setFilter] = useState<Filter>("open");
  const [search, appliedSearch, setSearch] = useDebouncedState();
  const [creating, setCreating] = useState(false);
  const q = appliedSearch.trim();
  const [timeRange, setTimeRange] = useTimeRangeSearchParams({
    defaultPreset: ANY_RANGE,
  });
  const timeFilter = useMemo(() => timeRangeFilter(timeRange), [timeRange]);
  const grid = useRowsThatFit();
  const [page, setPage] = useState(0);
  const [active, setActive] = useState<string | null>(null);
  const withMap = useMediaQuery(useTheme().breakpoints.up("xl"));
  const incidents = useQuery({
    queryKey: ["incidents", "list", filter, q, timeFilter],
    queryFn: () =>
      listIncidents({
        state: filter === "all" ? undefined : filter,
        q,
        ...timeRangeParams(timeFilter, { ranges: AUDIT_RANGES }),
      }),
    refetchInterval: INCIDENTS_REFRESH_MS,
    placeholderData: keepPreviousData,
  });

  return (
    <Box
      sx={{
        display: { md: "flex" },
        flexDirection: "column",
        flexGrow: 1,
        flexBasis: { md: 0 },
        minHeight: 0,
      }}
    >
      <PageHeader
        id="incidents"
        title="Incidents"
        count={incidents.data?.length}
        description="Each emergency, with its calls, callbacks, texts and locations."
        filters={
          <>
            <TextField
              select
              label="Status"
              value={filter}
              onChange={(e) => setFilter(e.target.value as Filter)}
              size="small"
              sx={{ minWidth: 160 }}
            >
              <MenuItem value="all">All</MenuItem>
              <MenuItem value="open">Open</MenuItem>
              <MenuItem value="closed">Closed</MenuItem>
              <MenuItem value="merged">Merged</MenuItem>
            </TextField>
            <TimeRangePicker
              value={timeRange}
              onChange={setTimeRange}
              ranges={AUDIT_RANGES}
            />
            <TextField
              label="Search"
              type="search"
              placeholder="Number, incident or URN"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              size="small"
              sx={{
                minWidth: 260,
                '& input[type="search"]::-webkit-search-cancel-button': {
                  display: "none",
                },
              }}
              slotProps={{
                htmlInput: { maxLength: MAX_SEARCH_LENGTH },
                input: {
                  startAdornment: (
                    <InputAdornment position="start">
                      <SearchIcon fontSize="small" />
                    </InputAdornment>
                  ),
                  endAdornment: search ? (
                    <InputAdornment position="end">
                      <IconButton
                        aria-label="Clear search"
                        size="small"
                        edge="end"
                        onClick={() => setSearch("")}
                      >
                        <ClearIcon fontSize="small" />
                      </IconButton>
                    </InputAdornment>
                  ) : undefined,
                },
              }}
            />
          </>
        }
        action={
          <Button
            variant="contained"
            color="success"
            onClick={() => setCreating(true)}
          >
            Add
          </Button>
        }
      />
      {admin && (
        <Box sx={{ display: "flex", justifyContent: "flex-end", mb: 2 }}>
          <RetentionSetting />
        </Box>
      )}
      {incidents.isError && (
        <Alert severity="error">{incidents.error.message}</Alert>
      )}
      <Box
        sx={{
          display: { md: "grid" },
          gridTemplateColumns: { xl: "minmax(0, 2fr) minmax(0, 1fr)" },
          gridTemplateRows: { md: "minmax(0, 1fr)" },
          gap: 2,
          flexGrow: 1,
          flexBasis: { md: 0 },
          minHeight: { md: MIN_GRID_HEIGHT },
        }}
      >
        <Box
          ref={grid.ref}
          sx={{ height: { xs: 640, md: "auto" }, minHeight: 0, minWidth: 0 }}
        >
          <DataGrid
            aria-labelledby="incidents"
            rows={incidents.data ?? []}
            columns={columns}
            loading={incidents.isPending}
            slotProps={{
              ...GRID_LOADING,
              row: {
                onMouseEnter: (e) =>
                  setActive(e.currentTarget.getAttribute("data-id")),
                onMouseLeave: () => setActive(null),
              },
            }}
            columnVisibilityModel={
              withMap ? { channels: false, last_activity_at: false } : {}
            }
            disableRowSelectionOnClick
            rowHeight={ROW_HEIGHT}
            columnHeaderHeight={HEADER_HEIGHT}
            paginationModel={{
              page: Math.min(
                page,
                Math.max(
                  0,
                  Math.ceil((incidents.data?.length ?? 0) / grid.pageSize) - 1,
                ),
              ),
              pageSize: grid.pageSize,
            }}
            onPaginationModelChange={(m) => setPage(m.page)}
            pageSizeOptions={[grid.pageSize]}
            localeText={{
              noRowsLabel:
                q !== "" || timeRange.preset !== ANY_RANGE
                  ? "No incident matches."
                  : filter === "open"
                    ? "No open incident."
                    : "No incidents.",
            }}
            sx={gridSx}
          />
        </Box>
        {withMap && (
          <IncidentsMap
            incidents={incidents.data ?? []}
            active={active}
            onOpen={(id) => void navigate(incidentPath(id))}
          />
        )}
      </Box>
      {creating && (
        <NewIncidentDialog
          onCreated={(i) => navigate(incidentPath(i.id))}
          onClose={() => setCreating(false)}
        />
      )}
    </Box>
  );
}

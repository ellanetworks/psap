import { useState } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  Link,
  Stack,
  Typography,
} from "@mui/material";
import ReplayIcon from "@mui/icons-material/Replay";
import MergeIcon from "@mui/icons-material/CallMerge";
import TaskAltIcon from "@mui/icons-material/TaskAlt";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link as RouterLink, useNavigate, useParams } from "react-router-dom";
import CallControls from "@/components/CallControls";
import ConfirmDialog from "@/components/ConfirmDialog";
import CopyButton from "@/components/CopyButton";
import IncidentHistory from "@/components/IncidentHistory";
import IncidentLocation from "@/components/IncidentLocation";
import MergeDialog from "@/components/MergeDialog";
import PageHeader from "@/components/PageHeader";
import { errorMessage } from "@/contexts/SnackbarContext";
import { isLive, listIncidentCalls, type Call } from "@/queries/calls";
import {
  closeIncident,
  getIncident,
  incidentPath,
  CALL_COLORS,
  incidentCall,
  incidentStatus,
  reopenIncident,
  shortId,
  STATUS_COLORS,
  type Incident as IncidentData,
} from "@/queries/incidents";
import { formatTimestamp } from "@/utils/dates";

export const INCIDENT_REFRESH_MS = 2000;

const dialable = (c: Call) => c.direction === "in" && /^\+[0-9]/.test(c.number);

function Actions({
  incident,
  calls,
}: {
  incident: IncidentData;
  calls: Call[];
}) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const [closing, setClosing] = useState(false);
  const [merging, setMerging] = useState(false);

  const close = useMutation({
    mutationFn: () => closeIncident(incident.id),
    onSuccess: () => {
      setClosing(false);
      void client.invalidateQueries({ queryKey: ["incidents"] });
    },
  });

  const reopen = useMutation({
    mutationFn: () => reopenIncident(incident.id),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["incidents"] });
    },
  });

  if (incident.state === "merged") return null;

  const open = incident.state === "open";
  const live = calls.find(isLive);
  const number = incident.numbers.find((n) => /^\+[0-9]+$/.test(n));

  return (
    <Stack spacing={1}>
      <Box
        sx={{
          display: "flex",
          flexWrap: "wrap",
          gap: 2,
          justifyContent: "space-between",
          alignItems: "flex-start",
        }}
      >
        <CallControls
          call={live}
          callback={calls.findLast(dialable)}
          dial={number ? { incidentId: incident.id, number } : undefined}
          disabled={!open}
        />
        <Stack
          direction="row"
          spacing={1}
          aria-label="Incident actions"
          sx={{ flexWrap: "wrap" }}
        >
          {open ? (
            <>
              <Button
                variant="outlined"
                color="inherit"
                startIcon={<MergeIcon />}
                onClick={() => setMerging(true)}
              >
                Merge with…
              </Button>
              <Button
                variant="outlined"
                color="inherit"
                startIcon={<TaskAltIcon />}
                disabled={live !== undefined}
                title={live ? "End the call in progress first." : undefined}
                onClick={() => setClosing(true)}
              >
                Close incident
              </Button>
            </>
          ) : (
            <Button
              variant="outlined"
              color="inherit"
              startIcon={<ReplayIcon />}
              disabled={reopen.isPending}
              onClick={() => reopen.mutate()}
            >
              Reopen incident
            </Button>
          )}
        </Stack>
      </Box>
      {reopen.isError && (
        <Alert severity="error">{errorMessage(reopen.error)}</Alert>
      )}
      {merging && (
        <MergeDialog
          incident={incident}
          onMerged={(into) => {
            setMerging(false);
            void client.invalidateQueries({ queryKey: ["incidents"] });
            void navigate(incidentPath(into.id));
          }}
          onClose={() => setMerging(false)}
        />
      )}
      {closing && (
        <ConfirmDialog
          title={`Close incident ${shortId(incident.id)}?`}
          description="A call or text from this caller after closing opens a new incident."
          confirmLabel="Close"
          pendingLabel="Closing…"
          pending={close.isPending}
          onConfirm={() => close.mutate()}
          onClose={() => setClosing(false)}
        >
          {close.isError && (
            <Alert severity="error">{errorMessage(close.error)}</Alert>
          )}
        </ConfirmDialog>
      )}
    </Stack>
  );
}

export default function Incident() {
  const id = useParams<{ id: string }>().id ?? "";
  const incident = useQuery({
    queryKey: ["incidents", id],
    queryFn: () => getIncident(id),
    refetchInterval: INCIDENT_REFRESH_MS,
  });
  const i = incident.data;
  const calls = useQuery({
    queryKey: ["calls", "incident", i?.id],
    queryFn: () => listIncidentCalls(i?.id ?? ""),
    refetchInterval: INCIDENT_REFRESH_MS,
    enabled: i !== undefined,
  });
  const list = calls.data ?? [];

  return (
    <Box>
      <PageHeader
        id="incident"
        title={shortId(id)}
        parent={{ label: "Incidents", to: "/incidents" }}
      />
      {incident.isError && (
        <Alert severity="error">{incident.error.message}</Alert>
      )}
      {i && (
        <Stack spacing={3}>
          <Stack spacing={1}>
            <Stack
              direction="row"
              spacing={1}
              useFlexGap
              sx={{ alignItems: "center", flexWrap: "wrap" }}
            >
              <Chip
                size="small"
                variant="outlined"
                label={incidentStatus(i)}
                color={STATUS_COLORS[incidentStatus(i)]}
              />
              {incidentCall(i) && (
                <Chip
                  size="small"
                  variant="outlined"
                  label={incidentCall(i)}
                  color={CALL_COLORS[incidentCall(i) ?? "Ringing"]}
                />
              )}
              <Typography variant="body2">
                {i.numbers.join(", ") || "Unknown caller"}
              </Typography>
              <Typography variant="body2" color="textSecondary">
                · started {formatTimestamp(i.created_at)}
                {i.closed_at &&
                  ` · closed ${formatTimestamp(i.closed_at)} by ${i.closed_by ?? "—"}`}
              </Typography>
            </Stack>
            <Stack direction="row" spacing={0.5} sx={{ alignItems: "center" }}>
              <Typography
                variant="body2"
                color="textSecondary"
                sx={{ fontFamily: "monospace", overflowWrap: "anywhere" }}
              >
                {i.id}
              </Typography>
              <CopyButton value={i.id} label="the incident ID" />
            </Stack>
          </Stack>
          {i.merged_into !== null && (
            <Alert severity="info">
              Merged into{" "}
              <Link
                component={RouterLink}
                to={incidentPath(i.merged_into)}
                sx={{ color: "inherit" }}
              >
                incident {shortId(i.merged_into)}
              </Link>
              .
            </Alert>
          )}
          <Actions incident={i} calls={list} />
          <Box
            sx={{
              display: "grid",
              gap: 2,
              gridTemplateColumns: { xs: "1fr", lg: "3fr 2fr" },
              alignItems: "start",
            }}
          >
            <Stack spacing={2}>
              {calls.isError && (
                <Alert severity="error">{calls.error.message}</Alert>
              )}
              <IncidentHistory incident={i} calls={list} />
            </Stack>
            <IncidentLocation incident={i} calls={list} />
          </Box>
        </Stack>
      )}
    </Box>
  );
}

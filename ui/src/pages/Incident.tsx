import { useState } from "react";
import { Alert, Box, Button, Skeleton, Stack } from "@mui/material";
import ReplayIcon from "@mui/icons-material/Replay";
import MergeIcon from "@mui/icons-material/CallMerge";
import TaskAltIcon from "@mui/icons-material/TaskAlt";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";
import CallControls from "@/components/CallControls";
import ConfirmDialog from "@/components/ConfirmDialog";
import IncidentHistory from "@/components/IncidentHistory";
import IncidentLocation from "@/components/IncidentLocation";
import IncidentNotes from "@/components/IncidentNotes";
import {
  EntriesSkeleton,
  LocationSkeleton,
  PanelSkeleton,
  SummarySkeleton,
} from "@/components/IncidentSkeletons";
import MergeDialog from "@/components/MergeDialog";
import PageHeader from "@/components/PageHeader";
import { IncidentBadges, IncidentFacts } from "@/components/IncidentSummary";
import { errorMessage, useSnackbar } from "@/contexts/SnackbarContext";
import { isLive, listIncidentCalls, type Call } from "@/queries/calls";
import {
  closeIncident,
  getIncident,
  incidentPath,
  reopenIncident,
  shortId,
  type Incident as IncidentData,
} from "@/queries/incidents";

export const INCIDENT_REFRESH_MS = 2000;

const MIN_PANEL_HEIGHT = 480;

const dialable = (c: Call) => c.direction === "in" && /^\+[0-9]/.test(c.number);

function IncidentActions({
  incident,
  calls,
}: {
  incident: IncidentData;
  calls: Call[];
}) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const { showSnackbar } = useSnackbar();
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
    onError: (err) => showSnackbar(errorMessage(err), "error"),
  });

  if (incident.state === "merged") return null;

  const open = incident.state === "open";
  const live = calls.find(isLive);

  return (
    <>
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
    </>
  );
}

function Conversation({
  incident,
  calls,
}: {
  incident: IncidentData;
  calls: Call[];
}) {
  const number = incident.numbers.find((n) => /^\+[0-9]+$/.test(n));

  if (incident.state === "merged")
    return <IncidentHistory incident={incident} calls={calls} />;

  return (
    <CallControls
      call={calls.find(isLive)}
      callback={calls.findLast(dialable)}
      dial={number ? { incidentId: incident.id, number } : undefined}
      disabled={incident.state !== "open"}
    >
      {({ buttons, status, hint, error }) => (
        <IncidentHistory
          incident={incident}
          calls={calls}
          controls={buttons}
          status={status}
          hint={hint}
          error={error}
        />
      )}
    </CallControls>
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
  const ready = i !== undefined && !calls.isPending;

  return (
    <Box
      sx={{
        display: { xl: "flex" },
        flexDirection: "column",
        flexGrow: 1,
        flexBasis: { xl: 0 },
        minHeight: 0,
      }}
    >
      <PageHeader
        id="incident"
        title={shortId(id)}
        parent={{ label: "Incidents", to: "/incidents" }}
        badges={
          i ? (
            <IncidentBadges incident={i} />
          ) : (
            incident.isPending && (
              <Skeleton variant="rounded" width={56} height={24} />
            )
          )
        }
        details={
          ready ? (
            <IncidentFacts incident={i} calls={list} />
          ) : (
            !incident.isError && <SummarySkeleton />
          )
        }
        action={i && <IncidentActions incident={i} calls={list} />}
      />
      {incident.isError && (
        <Alert severity="error">{incident.error.message}</Alert>
      )}
      {calls.isError && <Alert severity="error">{calls.error.message}</Alert>}
      {!incident.isError && (
        <Box
          sx={{
            display: "grid",
            gap: 2,
            alignItems: { xs: "start", xl: "stretch" },
            flexGrow: 1,
            flexBasis: { xl: 0 },
            minHeight: { xl: MIN_PANEL_HEIGHT },
            gridTemplateRows: { xl: "minmax(0, 1fr)" },
            gridTemplateColumns: {
              xs: "1fr",
              lg: "3fr 2fr",
              xl: "5fr 3fr 4fr",
            },
            gridTemplateAreas: {
              xs: '"talk" "notes" "where"',
              lg: '"talk notes" "talk where"',
              xl: '"talk notes where"',
            },
          }}
        >
          <Box sx={{ gridArea: "talk", minWidth: 0 }}>
            {ready ? (
              <Conversation incident={i} calls={list} />
            ) : (
              <PanelSkeleton title="Calls and texts">
                <EntriesSkeleton />
              </PanelSkeleton>
            )}
          </Box>
          <Box sx={{ gridArea: "notes", minWidth: 0 }}>
            {i ? (
              <IncidentNotes incident={i} />
            ) : (
              <PanelSkeleton title="Notes">
                <EntriesSkeleton rows={2} />
              </PanelSkeleton>
            )}
          </Box>
          <Box sx={{ gridArea: "where", minWidth: 0 }}>
            {ready ? (
              <IncidentLocation incident={i} calls={list} />
            ) : (
              <PanelSkeleton title="Location">
                <LocationSkeleton />
              </PanelSkeleton>
            )}
          </Box>
        </Box>
      )}
    </Box>
  );
}

import { useState } from "react";
import { Alert, Box, Button, Skeleton, Stack } from "@mui/material";
import ReplayIcon from "@mui/icons-material/Replay";
import MergeIcon from "@mui/icons-material/CallMerge";
import LabelIcon from "@mui/icons-material/LabelOutlined";
import TaskAltIcon from "@mui/icons-material/TaskAlt";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";
import CallControls from "@/components/CallControls";
import CloseIncidentDialog from "@/components/CloseIncidentDialog";
import ConfirmDialog from "@/components/ConfirmDialog";
import IncidentHistory from "@/components/IncidentHistory";
import IncidentLocation from "@/components/IncidentLocation";
import IncidentNotes from "@/components/IncidentNotes";
import IncidentTypeDialog from "@/components/IncidentTypeDialog";
import {
  EntriesSkeleton,
  LocationSkeleton,
  PanelSkeleton,
  SummarySkeleton,
} from "@/components/IncidentSkeletons";
import MergeDialog from "@/components/MergeDialog";
import PageHeader from "@/components/PageHeader";
import { IncidentBadges, IncidentFacts } from "@/components/IncidentSummary";
import { errorMessage } from "@/contexts/SnackbarContext";
import { isLive, listIncidentCalls, type Call } from "@/queries/calls";
import {
  getIncident,
  incidentPath,
  reopenIncident,
  shortId,
  type Incident as IncidentData,
} from "@/queries/incidents";

export const INCIDENT_REFRESH_MS = 2000;

const MIN_PANEL_HEIGHT = 480;

const HIDDEN = {
  "aria-hidden": true,
  tabIndex: -1,
  sx: { visibility: "hidden" },
} as const;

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
  const [closing, setClosing] = useState(false);
  const [merging, setMerging] = useState(false);
  const [typing, setTyping] = useState(false);
  const [reopening, setReopening] = useState(false);

  const reopen = useMutation({
    mutationFn: () => reopenIncident(incident.id),
    onSuccess: () => {
      setReopening(false);
      void client.invalidateQueries({ queryKey: ["incidents"] });
    },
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
        <Button
          variant="outlined"
          color="inherit"
          startIcon={<LabelIcon />}
          disabled={!open}
          onClick={() => setTyping(true)}
        >
          Change type
        </Button>
        <Button
          variant="outlined"
          color="inherit"
          startIcon={<MergeIcon />}
          disabled={!open}
          onClick={() => setMerging(true)}
        >
          Merge with…
        </Button>
        <Box sx={{ display: "grid", "& > *": { gridArea: "1 / 1" } }}>
          <Button
            variant="outlined"
            color="inherit"
            startIcon={<TaskAltIcon />}
            disabled={!open || live !== undefined}
            title={open && live ? "End the call in progress first." : undefined}
            onClick={() => setClosing(true)}
            {...(!open && HIDDEN)}
          >
            Close incident
          </Button>
          <Button
            variant="outlined"
            color="inherit"
            startIcon={<ReplayIcon />}
            disabled={open}
            onClick={() => setReopening(true)}
            {...(open && HIDDEN)}
          >
            Reopen incident
          </Button>
        </Box>
      </Stack>
      {reopening && (
        <ConfirmDialog
          title={`Reopen incident ${shortId(incident.id)}?`}
          description="Reopen it when the emergency is not over."
          confirmLabel="Reopen"
          pendingLabel="Reopening…"
          confirmColor="success"
          pending={reopen.isPending}
          onConfirm={() => reopen.mutate()}
          onClose={() => setReopening(false)}
        >
          {reopen.isError && (
            <Alert severity="error">{errorMessage(reopen.error)}</Alert>
          )}
        </ConfirmDialog>
      )}
      {typing && (
        <IncidentTypeDialog
          incident={incident}
          onClose={() => setTyping(false)}
        />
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
        <CloseIncidentDialog
          incident={incident}
          onClose={() => setClosing(false)}
        />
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
              <PanelSkeleton title="Notes and history">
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

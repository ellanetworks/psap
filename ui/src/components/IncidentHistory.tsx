import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  Paper,
  Stack,
  TextField,
  Tooltip,
  Typography,
  type ChipProps,
} from "@mui/material";
import CallIcon from "@mui/icons-material/Call";
import PhoneCallbackIcon from "@mui/icons-material/PhoneCallback";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  markCallCutOff,
  serviceLabel,
  STATE_LABELS,
  type Call,
  type CallState,
} from "@/queries/calls";
import {
  listIncidentEntries,
  shortId,
  type Entry as Change,
  type Incident,
} from "@/queries/incidents";
import {
  listIncidentTexts,
  sendText,
  type Text,
  type TextStatus,
} from "@/queries/texts";
import { EntriesSkeleton } from "@/components/IncidentSkeletons";
import PanelHeader, { PANEL_SX } from "@/components/PanelHeader";
import { formatDateTime, formatTimestamp } from "@/utils/dates";
import { summarizeLocation } from "@/utils/locations";

export const HISTORY_REFRESH_MS = 2000;

export const STATE_COLORS: Record<CallState, ChipProps["color"]> = {
  ringing: "error",
  calling: "info",
  answered: "success",
  abandoned: "warning",
  unanswered: "warning",
  failed: "error",
  ended: "default",
};

type Entry =
  | { kind: "call"; at: string; call: Call }
  | { kind: "text"; at: string; text: Text }
  | { kind: "change"; at: string; change: Change; n: number };

const STATUS_LABELS: Record<TextStatus, string> = {
  received: "Received",
  incomplete: "Incomplete",
  sending: "Sending",
  sent: "Sent",
  delivered: "Delivered",
  failed: "Failed",
};

export default function IncidentHistory({
  incident,
  calls,
  controls,
  status,
  hint,
  error,
}: {
  incident: Incident;
  calls: Call[];
  controls?: ReactNode;
  status?: string;
  hint?: string;
  error?: ReactNode;
}) {
  const client = useQueryClient();
  const incidentId = incident.id;
  const open = incident.state === "open";
  const texts = useQuery({
    queryKey: ["texts", "incident", incidentId],
    queryFn: () => listIncidentTexts(incidentId),
    refetchInterval: open ? HISTORY_REFRESH_MS : false,
  });
  const changes = useQuery({
    queryKey: ["incidents", incidentId, "entries"],
    queryFn: () => listIncidentEntries(incidentId),
    refetchInterval: open ? HISTORY_REFRESH_MS : false,
  });
  const [reply, setReply] = useState("");
  const end = useRef<HTMLDivElement>(null);
  const list = texts.data ?? [];
  const entries: Entry[] = [
    ...calls.map((c): Entry => ({ kind: "call", at: c.created_at, call: c })),
    ...list.map((t): Entry => ({ kind: "text", at: t.created_at, text: t })),
    ...(changes.data ?? []).map((c, n): Entry => ({
      kind: "change",
      at: c.created_at,
      change: c,
      n,
    })),
  ].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  const count = entries.length;

  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [count]);

  const lastIn = list.findLast((t) => t.direction === "in");
  const to =
    (lastIn ?? list[list.length - 1])?.number ??
    incident.numbers.map((n) => n.replace(/\D/g, "")).find(Boolean) ??
    "";

  const send = useMutation({
    mutationFn: () => sendText({ to, text: reply, incident_id: incidentId }),
    onSuccess: () => {
      setReply("");
      void client.invalidateQueries({ queryKey: ["texts"] });
      void client.invalidateQueries({ queryKey: ["incidents"] });
    },
  });
  const ready = reply.trim() !== "" && !send.isPending;

  return (
    <Paper variant="outlined" aria-label="Calls and texts" sx={PANEL_SX}>
      <PanelHeader
        title="Calls and texts"
        subtitle={
          <span aria-live="polite">
            {status ||
              (lastIn
                ? `${lastIn.number} texted ${lastIn.emergency_number} through ${lastIn.smsc}`
                : hint)}
          </span>
        }
        action={controls}
      />
      <Box
        role="log"
        aria-label="Calls and texts"
        sx={{
          flexGrow: 1,
          overflow: "auto",
          p: 2,
          display: "flex",
          flexDirection: "column",
          gap: 1,
          minHeight: 120,
        }}
      >
        {error}
        {texts.isError ? (
          <Alert severity="error">{texts.error.message}</Alert>
        ) : (
          changes.isError && (
            <Alert severity="error">{changes.error.message}</Alert>
          )
        )}
        {entries.map((e) => {
          if (e.kind === "call")
            return (
              <CallEntry key={`call-${e.call.id}`} call={e.call} open={open} />
            );
          if (e.kind === "text")
            return <Bubble key={`text-${e.text.id}`} text={e.text} />;
          return <ChangeEntry key={`change-${e.n}`} change={e.change} />;
        })}
        {texts.isPending && <EntriesSkeleton />}
        {entries.length === 0 && !texts.isPending && (
          <Typography variant="body2" color="textSecondary">
            No call or text yet.
          </Typography>
        )}
        <div ref={end} />
      </Box>
      {open && to !== "" && (
        <Box
          component="form"
          onSubmit={(e) => {
            e.preventDefault();
            if (ready) send.mutate();
          }}
          sx={{
            display: "flex",
            gap: 1,
            p: 2,
            borderTop: 1,
            borderColor: "divider",
            alignItems: "flex-start",
          }}
        >
          <TextField
            label="Reply"
            value={reply}
            onChange={(e) => setReply(e.target.value)}
            multiline
            maxRows={4}
            fullWidth
            error={send.isError}
            helperText={send.isError ? send.error.message : undefined}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                if (ready) send.mutate();
              }
            }}
          />
          <Button
            type="submit"
            variant="contained"
            color="success"
            disabled={!ready}
            sx={{ mt: 1 }}
          >
            Send
          </Button>
        </Box>
      )}
    </Paper>
  );
}

const END_REASONS: Record<number, string> = {
  480: "unavailable",
  486: "busy",
  600: "busy",
  603: "declined",
};

function CallEntry({ call, open }: { call: Call; open: boolean }) {
  const client = useQueryClient();
  const cut = useMutation({
    mutationFn: () => markCallCutOff(call.id),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["calls"] });
    },
  });
  const cuttable =
    open &&
    call.direction === "in" &&
    call.state === "ended" &&
    call.answered_by !== null &&
    call.cut_off_by === null;
  const out = call.direction === "out";
  const by = out ? call.placed_by : call.answered_by;
  const Icon = out ? PhoneCallbackIcon : CallIcon;
  const service = out ? null : serviceLabel(call.service);
  const reason = call.end_code !== null ? END_REASONS[call.end_code] : null;

  return (
    <Box
      component="article"
      aria-label={`Call ${call.id}`}
      sx={{
        alignSelf: "stretch",
        display: "flex",
        gap: 1,
        alignItems: "flex-start",
        py: 1,
        px: 1.5,
        borderRadius: 2,
        border: 1,
        borderColor: "divider",
        borderStyle: "dashed",
      }}
    >
      <Icon fontSize="small" color="action" sx={{ mt: 0.25 }} />
      <Box sx={{ flexGrow: 1, minWidth: 0 }}>
        <Typography variant="subtitle2">
          {out
            ? `${call.callback_of !== null ? "Callback" : "Call"} to ${call.number}`
            : `Emergency call from ${call.number || "an unknown caller"}`}
        </Typography>
        <Typography variant="caption" color="textSecondary">
          {formatTimestamp(call.created_at)}
          {service && ` · ${service}`}
          {by && ` · ${out ? "placed" : "answered"} by ${by}`}
          {reason && ` · ${reason}`}
          {call.cut_off_by && ` · marked cut off by ${call.cut_off_by}`}
        </Typography>
      </Box>
      <Stack
        direction="row"
        spacing={1}
        sx={{ flexShrink: 0, alignItems: "center" }}
      >
        {cuttable && (
          <Button
            size="small"
            variant="outlined"
            color="inherit"
            disabled={cut.isPending}
            onClick={() => cut.mutate()}
          >
            Cut off
          </Button>
        )}
        <Tooltip
          title={call.end_code !== null ? `SIP ${call.end_code}` : ""}
          arrow
        >
          <Chip
            size="small"
            variant="outlined"
            label={call.cut_off_by ? "Cut off" : STATE_LABELS[call.state]}
            color={call.cut_off_by ? "warning" : STATE_COLORS[call.state]}
          />
        </Tooltip>
      </Stack>
    </Box>
  );
}

function Bubble({ text }: { text: Text }) {
  const out = text.direction === "out";
  const problem = text.status === "failed" || text.status === "incomplete";

  return (
    <Box
      sx={{
        alignSelf: out ? "flex-end" : "flex-start",
        maxWidth: "75%",
        border: 1,
        borderColor: problem ? "error.main" : "divider",
        borderRadius: 2,
        px: 1.5,
        py: 1,
        bgcolor: out ? "primary.main" : "backgroundSubtle",
        color: out ? "primary.contrastText" : "text.primary",
      }}
    >
      <Typography sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
        {text.text || "(no text)"}
      </Typography>
      <Typography
        variant="caption"
        sx={{ display: "block", opacity: 0.8, mt: 0.5 }}
      >
        {formatDateTime(text.created_at)}
        {(out || problem) && ` · ${STATUS_LABELS[text.status]}`}
        {text.error && ` · ${text.error}`}
      </Typography>
    </Box>
  );
}

function describeChange(c: Change): string {
  const by = c.actor ? ` by ${c.actor}` : "";
  switch (c.kind) {
    case "type":
      return `Type set to ${c.label ?? c.code ?? ""}${by}`;
    case "location":
      return c.location
        ? `Emergency location set to ${summarizeLocation(c.location)}${c.location.verified ? " (verified)" : ""}${by}`
        : `Emergency location cleared${by}`;
    case "closed":
      return `Closed${by}: ${c.label ?? c.code ?? ""}`;
    case "reopened":
      return c.actor ? `Reopened${by}` : "Reopened by a new call or text";
    case "merged":
      return `Incident ${shortId(c.incident ?? "")} merged into this one${by}`;
  }
}

function ChangeEntry({ change }: { change: Change }) {
  return (
    <Typography
      variant="caption"
      color="textSecondary"
      sx={{ alignSelf: "center", textAlign: "center", py: 0.5 }}
    >
      {describeChange(change)} · {formatTimestamp(change.created_at)}
    </Typography>
  );
}

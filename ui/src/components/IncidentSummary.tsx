import { useState, type ReactNode } from "react";
import { Box, Chip, Link, Typography } from "@mui/material";
import IncidentTypeDialog from "@/components/IncidentTypeDialog";
import { useQuery } from "@tanstack/react-query";
import { Link as RouterLink } from "react-router-dom";
import CopyButton from "@/components/CopyButton";
import { useAuth } from "@/contexts/AuthContext";
import { useNow, useQueue } from "@/contexts/QueueContext";
import { isLive, serviceLabel, type Call } from "@/queries/calls";
import {
  incidentPath,
  incidentStatus,
  listIncidents,
  shortId,
  STATUS_COLORS,
  type Incident,
} from "@/queries/incidents";
import { formatClock, formatElapsed } from "@/utils/dates";
import { describeDuration } from "@/utils/durations";
import { summarizeLocation } from "@/utils/locations";

const digits = (n: string) => n.replace(/\D/g, "");

export function IncidentBadges({ incident }: { incident: Incident }) {
  const { queue } = useQueue();
  const callback =
    incident.state === "open" &&
    (queue?.abandoned ?? []).some((a) => a.incident_id === incident.id);

  return (
    <>
      {incident.merged_into !== null ? (
        <Chip
          size="small"
          variant="outlined"
          clickable
          component={RouterLink}
          to={incidentPath(incident.merged_into)}
          label={`Merged into ${shortId(incident.merged_into)} →`}
        />
      ) : (
        <Chip
          size="small"
          variant="outlined"
          label={incidentStatus(incident)}
          color={STATUS_COLORS[incidentStatus(incident)]}
        />
      )}
      {callback && (
        <Chip size="small" color="warning" label="Callback needed" />
      )}
      <CopyButton
        value={incident.id}
        label="the incident ID"
        tooltip={incident.id}
      />
    </>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Box sx={{ minWidth: 0 }}>
      <Typography
        component="dt"
        variant="caption"
        color="textSecondary"
        sx={{ display: "block" }}
      >
        {label}
      </Typography>
      <Typography component="dd" variant="body2" sx={{ m: 0 }}>
        {children}
      </Typography>
    </Box>
  );
}

export function IncidentFacts({
  incident,
  calls,
}: {
  incident: Incident;
  calls: Call[];
}) {
  const { email } = useAuth();
  const [typing, setTyping] = useState(false);
  const open = incident.state === "open";
  const now = useNow(open);
  const number = incident.numbers.find((n) => digits(n) !== "");
  const duplicates = useQuery({
    queryKey: ["incidents", "list", "open", "number", number],
    queryFn: () => listIncidents({ state: "open", number }),
    enabled: open && number !== undefined,
  });
  const others = (duplicates.data ?? []).filter((d) => d.id !== incident.id);
  const service = calls
    .filter((c) => c.direction === "in")
    .map((c) => serviceLabel(c.service))
    .findLast((s) => s !== null);
  const live = calls.find(isLive);
  const taker = live ? (live.answered_by ?? live.placed_by) : null;
  const started = Date.parse(incident.created_at);
  const ended = incident.closed_at ? Date.parse(incident.closed_at) : null;
  const lasted =
    ended === null ? 0 : Math.max(0, Math.round((ended - started) / 1000));

  return (
    <Box
      component="dl"
      aria-label="Incident summary"
      sx={{
        m: 0,
        display: "flex",
        flexWrap: "wrap",
        columnGap: 4,
        rowGap: 1.5,
      }}
    >
      <Field label="Type">
        {incident.type_label ?? (open ? "" : "Not set")}
        {open && (
          <Link
            component="button"
            type="button"
            variant="body2"
            onClick={() => setTyping(true)}
            sx={{ ml: incident.type_label ? 1 : 0, verticalAlign: "baseline" }}
          >
            {incident.type_label ? "Change" : "Set type"}
          </Link>
        )}
        {typing && (
          <IncidentTypeDialog
            incident={incident}
            onClose={() => setTyping(false)}
          />
        )}
      </Field>
      <Field label="Caller">{incident.numbers.join(", ") || "Unknown"}</Field>
      {service && <Field label="Service">{service}</Field>}
      {incident.location && (
        <Field label="Emergency location">
          {summarizeLocation(incident.location)}
          {incident.location.verified ? "" : " (not verified)"}
        </Field>
      )}
      <Field label="Started">{formatClock(incident.created_at)}</Field>
      {incident.closed_at ? (
        <>
          <Field label={incident.state === "merged" ? "Merged" : "Closed"}>
            {formatClock(incident.closed_at)} by {incident.closed_by ?? "—"}
          </Field>
          {incident.state === "closed" && incident.disposition_label && (
            <Field label="Disposition">{incident.disposition_label}</Field>
          )}
          <Field label="Lasted">
            {describeDuration(
              lasted < 60 ? lasted : Math.round(lasted / 60) * 60,
            )}
          </Field>
        </>
      ) : (
        <Field label="Open for">
          <span aria-hidden>{formatElapsed((now - started) / 1000)}</span>
        </Field>
      )}
      {live?.state === "ringing" && <Field label="Call">Ringing</Field>}
      {live?.state !== "ringing" && taker && (
        <Field label="On the call">{taker === email ? "You" : taker}</Field>
      )}
      {others.length > 0 && (
        <Field label="Same caller">
          {others.length === 1 ? (
            <Link component={RouterLink} to={incidentPath(others[0].id)}>
              {shortId(others[0].id)}
            </Link>
          ) : (
            `${others.length} open incidents`
          )}
        </Field>
      )}
    </Box>
  );
}

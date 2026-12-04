import type { ReactNode } from "react";
import { Box, Chip, Link, Typography } from "@mui/material";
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
      <CopyButton
        value={incident.id}
        label="the incident ID"
        tooltip={incident.id}
      />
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
      <Typography
        component="dd"
        variant="body2"
        noWrap
        title={typeof children === "string" ? children : undefined}
        sx={{ m: 0 }}
      >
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
        display: "grid",
        gridTemplateColumns: {
          xs: "repeat(2, minmax(0, 1fr))",
          sm: "repeat(3, minmax(0, 1fr))",
          md: "repeat(5, minmax(0, 1fr))",
        },
        columnGap: 4,
        rowGap: 1.5,
      }}
    >
      <Field label="Type">{incident.type_label ?? "Not set"}</Field>
      <Field label="Emergency location">
        {incident.location
          ? `${summarizeLocation(incident.location)}${incident.location.verified ? "" : " (not verified)"}`
          : "Not set"}
      </Field>
      <Field label="Caller">{incident.numbers.join(", ") || "Unknown"}</Field>
      <Field label="Service">{service ?? "—"}</Field>
      <Field label="Same caller">
        {others.length === 0 ? (
          "—"
        ) : others.length === 1 ? (
          <Link component={RouterLink} to={incidentPath(others[0].id)}>
            {shortId(others[0].id)}
          </Link>
        ) : (
          `${others.length} open incidents`
        )}
      </Field>
      <Field label="Started">{formatClock(incident.created_at)}</Field>
      <Field label="Duration">
        {incident.closed_at ? (
          describeDuration(lasted < 60 ? lasted : Math.round(lasted / 60) * 60)
        ) : (
          <span aria-hidden>{formatElapsed((now - started) / 1000)}</span>
        )}
      </Field>
      <Field label="Closed">
        {incident.closed_at
          ? `${formatClock(incident.closed_at)} by ${incident.closed_by ?? "—"}`
          : "—"}
      </Field>
      <Field label="Disposition">
        {(incident.state === "closed" && incident.disposition_label) || "—"}
      </Field>
      <Field label="On the call">
        {live?.state === "ringing"
          ? "Ringing"
          : taker
            ? taker === email
              ? "You"
              : taker
            : "—"}
      </Field>
    </Box>
  );
}

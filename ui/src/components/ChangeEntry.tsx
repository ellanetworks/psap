import { Typography } from "@mui/material";
import { shortId, type Entry as Change } from "@/queries/incidents";
import { formatTimestamp } from "@/utils/dates";
import { summarizeLocation } from "@/utils/locations";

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

export default function ChangeEntry({ change }: { change: Change }) {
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

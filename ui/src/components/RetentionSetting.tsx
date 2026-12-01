import { useState } from "react";
import { Box, IconButton, Typography } from "@mui/material";
import EditIcon from "@mui/icons-material/Edit";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import RetentionDialog from "@/components/RetentionDialog";
import type { Retention } from "@/queries/texts";

export default function RetentionSetting({
  noun,
  queryKey,
  get,
  update,
}: {
  noun: "text" | "call";
  queryKey: string[];
  get: () => Promise<Retention>;
  update: (days: number) => Promise<Retention>;
}) {
  const client = useQueryClient();
  const retention = useQuery({ queryKey, queryFn: get });
  const [editing, setEditing] = useState(false);

  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <Typography variant="body2" color="textSecondary">
        Retention: <strong>{retention.data?.max_age_days ?? "…"}</strong> days
      </Typography>
      <IconButton
        aria-label={`Edit ${noun} retention`}
        size="small"
        color="primary"
        onClick={() => setEditing(true)}
        disabled={!retention.data}
      >
        <EditIcon fontSize="small" />
      </IconButton>
      {editing && retention.data && (
        <RetentionDialog
          title={`Edit ${noun === "text" ? "Text" : "Call"} Retention`}
          description={`${noun === "text" ? "Texts" : "Ended calls"} older than this many days are deleted.`}
          itemLabel={`${noun}s`}
          failure={`Failed to update the ${noun} retention`}
          initialDays={retention.data.max_age_days}
          onUpdate={(days) =>
            update(days).then((r) => client.setQueryData(queryKey, r))
          }
          onClose={() => setEditing(false)}
        />
      )}
    </Box>
  );
}

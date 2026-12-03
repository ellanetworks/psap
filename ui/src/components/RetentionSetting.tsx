import { useState } from "react";
import { Box, IconButton, Typography } from "@mui/material";
import EditIcon from "@mui/icons-material/Edit";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import RetentionDialog from "@/components/RetentionDialog";
import { getRetention, updateRetention } from "@/queries/incidents";

const queryKey = ["incidents", "retention"];

export default function RetentionSetting() {
  const client = useQueryClient();
  const retention = useQuery({ queryKey, queryFn: getRetention });
  const [editing, setEditing] = useState(false);

  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <Typography variant="body2" color="textSecondary">
        Retention: <strong>{retention.data?.max_age_days ?? "…"}</strong> days
      </Typography>
      <IconButton
        aria-label="Edit retention"
        size="small"
        color="primary"
        onClick={() => setEditing(true)}
        disabled={!retention.data}
      >
        <EditIcon fontSize="small" />
      </IconButton>
      {editing && retention.data && (
        <RetentionDialog
          title="Edit Retention"
          description="Incidents closed more than this many days ago are deleted, with their calls and texts. So are AML reports older than this."
          itemLabel="closed incidents"
          failure="Failed to update the retention"
          initialDays={retention.data.max_age_days}
          onUpdate={(days) =>
            updateRetention(days).then((r) => client.setQueryData(queryKey, r))
          }
          onClose={() => setEditing(false)}
        />
      )}
    </Box>
  );
}

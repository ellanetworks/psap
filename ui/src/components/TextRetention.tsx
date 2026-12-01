import { useState } from "react";
import { Box, IconButton, Typography } from "@mui/material";
import EditIcon from "@mui/icons-material/Edit";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import RetentionDialog from "@/components/RetentionDialog";
import { getTextRetention, updateTextRetention } from "@/queries/texts";

export default function TextRetention() {
  const client = useQueryClient();
  const retention = useQuery({
    queryKey: ["texts", "retention"],
    queryFn: getTextRetention,
  });
  const [editing, setEditing] = useState(false);

  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <Typography variant="body2" color="textSecondary">
        Retention: <strong>{retention.data?.max_age_days ?? "…"}</strong> days
      </Typography>
      <IconButton
        aria-label="Edit text retention"
        size="small"
        color="primary"
        onClick={() => setEditing(true)}
        disabled={!retention.data}
      >
        <EditIcon fontSize="small" />
      </IconButton>
      {editing && retention.data && (
        <RetentionDialog
          title="Edit Text Retention"
          description="Texts older than this many days are deleted."
          itemLabel="texts"
          failure="Failed to update the text retention"
          initialDays={retention.data.max_age_days}
          onUpdate={(days) =>
            updateTextRetention(days).then((r) =>
              client.setQueryData(["texts", "retention"], r),
            )
          }
          onClose={() => setEditing(false)}
        />
      )}
    </Box>
  );
}

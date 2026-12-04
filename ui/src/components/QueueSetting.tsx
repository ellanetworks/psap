import { useState } from "react";
import { Box, IconButton, TextField, Typography } from "@mui/material";
import EditIcon from "@mui/icons-material/Edit";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import EditDialog from "@/components/EditDialog";
import { useSnackbar } from "@/contexts/SnackbarContext";
import { getQueueSettings, updateQueueSettings } from "@/queries/queue";

const queryKey = ["queue", "settings"];
const MIN = 5;
const MAX = 300;

function QueueSettingDialog({
  initial,
  onClose,
}: {
  initial: number;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const [value, setValue] = useState(String(initial));
  const seconds = Number(value);
  const problem =
    !/^[0-9]+$/.test(value) || seconds < MIN || seconds > MAX
      ? `${MIN} to ${MAX} seconds`
      : undefined;
  const mutation = useMutation({
    mutationFn: () => updateQueueSettings({ warning_after_seconds: seconds }),
    onSuccess: (s) => {
      client.setQueryData(queryKey, s);
      showSnackbar("Waiting time updated successfully.", "success");
      onClose();
    },
  });

  return (
    <EditDialog
      title="Edit Waiting Too Long"
      description="An emergency waiting longer than this is marked as waiting too long, and the ring becomes more urgent."
      valid={problem === undefined}
      pending={mutation.isPending}
      error={mutation.error}
      onSubmit={() => mutation.mutate()}
      onClose={onClose}
      failure="Failed to update the waiting time"
    >
      <TextField
        label="Seconds"
        type="number"
        value={value}
        onChange={(e) => setValue(e.target.value)}
        error={problem !== undefined}
        helperText={problem ?? `${MIN} to ${MAX} seconds`}
        slotProps={{ htmlInput: { min: MIN, max: MAX, step: 1 } }}
      />
    </EditDialog>
  );
}

export default function QueueSetting() {
  const settings = useQuery({ queryKey, queryFn: getQueueSettings });
  const [editing, setEditing] = useState(false);

  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <Typography variant="body2" color="textSecondary">
        Waiting too long after:{" "}
        <strong>{settings.data?.warning_after_seconds ?? "…"}</strong> seconds
      </Typography>
      <IconButton
        aria-label="Edit waiting too long"
        size="small"
        color="primary"
        onClick={() => setEditing(true)}
        disabled={!settings.data}
      >
        <EditIcon fontSize="small" />
      </IconButton>
      {editing && settings.data && (
        <QueueSettingDialog
          initial={settings.data.warning_after_seconds}
          onClose={() => setEditing(false)}
        />
      )}
    </Box>
  );
}

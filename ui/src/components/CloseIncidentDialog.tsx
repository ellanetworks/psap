import { useState } from "react";
import { Alert, MenuItem, Stack, TextField } from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import ConfirmDialog from "@/components/ConfirmDialog";
import { errorMessage } from "@/contexts/SnackbarContext";
import { useIncidentCodes } from "@/queries/codes";
import {
  closeIncident,
  MAX_NOTE_LENGTH,
  shortId,
  type Incident,
} from "@/queries/incidents";

export default function CloseIncidentDialog({
  incident,
  onClose,
}: {
  incident: Incident;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const codes = useIncidentCodes();
  const [disposition, setDisposition] = useState(incident.disposition ?? "");
  const [note, setNote] = useState("");

  const close = useMutation({
    mutationFn: () =>
      closeIncident(incident.id, {
        disposition,
        ...(note.trim() && { note: note.trim() }),
      }),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["incidents"] });
      onClose();
    },
  });

  const error = close.error ?? codes.error;

  return (
    <ConfirmDialog
      title={`Close incident ${shortId(incident.id)}?`}
      description="A call or text from this caller after closing opens a new incident."
      confirmLabel="Close"
      pendingLabel="Closing…"
      pending={close.isPending}
      confirmDisabled={disposition === ""}
      confirmColor="success"
      onConfirm={() => close.mutate()}
      onClose={onClose}
      maxWidth="sm"
    >
      <Stack spacing={2} sx={{ mt: 2 }}>
        {error && <Alert severity="error">{errorMessage(error)}</Alert>}
        <TextField
          select
          required
          label="Disposition"
          value={disposition}
          onChange={(e) => setDisposition(e.target.value)}
        >
          {(codes.data?.dispositions ?? []).map((d) => (
            <MenuItem key={d.code} value={d.code}>
              {d.label}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          label="Closing note"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          multiline
          minRows={2}
          maxRows={6}
          slotProps={{ htmlInput: { maxLength: MAX_NOTE_LENGTH } }}
        />
      </Stack>
    </ConfirmDialog>
  );
}

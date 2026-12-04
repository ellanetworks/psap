import { useEffect, useRef, useState } from "react";
import {
  Alert,
  Box,
  Button,
  Paper,
  TextField,
  Typography,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntriesSkeleton } from "@/components/IncidentSkeletons";
import PanelHeader, { PANEL_SX } from "@/components/PanelHeader";
import { errorMessage } from "@/contexts/SnackbarContext";
import {
  addIncidentNote,
  listIncidentNotes,
  MAX_NOTE_LENGTH,
  type Incident,
  type Note,
} from "@/queries/incidents";
import { formatTimestamp } from "@/utils/dates";

export const NOTES_REFRESH_MS = 2000;

export default function IncidentNotes({ incident }: { incident: Incident }) {
  const client = useQueryClient();
  const incidentId = incident.id;
  const merged = incident.state === "merged";
  const notes = useQuery({
    queryKey: ["notes", "incident", incidentId],
    queryFn: () => listIncidentNotes(incidentId),
    refetchInterval: merged ? false : NOTES_REFRESH_MS,
  });
  const [draft, setDraft] = useState("");
  const end = useRef<HTMLDivElement>(null);
  const list = notes.data ?? [];
  const count = list.length;

  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [count]);

  const add = useMutation({
    mutationFn: () => addIncidentNote(incidentId, draft),
    onSuccess: () => {
      setDraft("");
      void client.invalidateQueries({ queryKey: ["notes"] });
      void client.invalidateQueries({ queryKey: ["incidents"] });
    },
  });
  const ready = draft.trim() !== "" && !add.isPending;
  const submit = () => {
    if (ready) add.mutate();
  };

  return (
    <Paper variant="outlined" aria-label="Notes" sx={PANEL_SX}>
      <PanelHeader title="Notes" />
      <Box
        role="log"
        aria-label="Notes of the incident"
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
        {notes.isError && <Alert severity="error">{notes.error.message}</Alert>}
        {list.map((n) => (
          <NoteEntry key={n.id} note={n} />
        ))}
        {notes.isPending && <EntriesSkeleton rows={2} />}
        {count === 0 && !notes.isPending && (
          <Typography variant="body2" color="textSecondary">
            No note yet.
          </Typography>
        )}
        <div ref={end} />
      </Box>
      {!merged && (
        <Box
          component="form"
          onSubmit={(e) => {
            e.preventDefault();
            submit();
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
            label="Note"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            multiline
            maxRows={6}
            fullWidth
            error={add.isError}
            helperText={add.isError ? errorMessage(add.error) : undefined}
            slotProps={{ htmlInput: { maxLength: MAX_NOTE_LENGTH } }}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                submit();
              }
            }}
          />
          <Button
            type="submit"
            variant="contained"
            disabled={!ready}
            sx={{ mt: 1, flexShrink: 0 }}
          >
            Add
          </Button>
        </Box>
      )}
    </Paper>
  );
}

function NoteEntry({ note }: { note: Note }) {
  return (
    <Box
      component="article"
      aria-label={`Note by ${note.author}`}
      sx={{
        py: 1,
        px: 1.5,
        borderRadius: 2,
        border: 1,
        borderColor: "divider",
        bgcolor: "backgroundSubtle",
      }}
    >
      <Typography sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
        {note.text}
      </Typography>
      <Typography variant="caption" color="textSecondary">
        {note.author} · {formatTimestamp(note.created_at)}
      </Typography>
    </Box>
  );
}

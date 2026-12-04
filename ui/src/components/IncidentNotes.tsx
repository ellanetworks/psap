import { useEffect, useRef, useState } from "react";
import {
  Alert,
  Box,
  Button,
  FormHelperText,
  Paper,
  TextField,
  Typography,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import ChangeEntry from "@/components/ChangeEntry";
import { EntriesSkeleton } from "@/components/IncidentSkeletons";
import PanelHeader, { PANEL_SX } from "@/components/PanelHeader";
import { errorMessage } from "@/contexts/SnackbarContext";
import {
  addIncidentNote,
  listIncidentEntries,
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
  const changes = useQuery({
    queryKey: ["incidents", incidentId, "entries"],
    queryFn: () => listIncidentEntries(incidentId),
    refetchInterval: merged ? false : NOTES_REFRESH_MS,
  });
  const [draft, setDraft] = useState("");
  const end = useRef<HTMLDivElement>(null);
  const list = [
    ...(notes.data ?? []).map((n) => ({ at: n.created_at, note: n })),
    ...(changes.data ?? []).map((c, i) => ({ at: c.created_at, change: c, i })),
  ].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  const count = list.length;
  const pending = notes.isPending || changes.isPending;
  const error = notes.error ?? changes.error;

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
    <Paper variant="outlined" aria-label="Notes and history" sx={PANEL_SX}>
      <PanelHeader title="Notes and history" />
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
        {error && <Alert severity="error">{error.message}</Alert>}
        {list.map((e) =>
          "note" in e ? (
            <NoteEntry key={`note-${e.note.id}`} note={e.note} />
          ) : (
            <ChangeEntry key={`change-${e.i}`} change={e.change} />
          ),
        )}
        {pending && <EntriesSkeleton rows={2} />}
        {count === 0 && !pending && (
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
            alignItems: "stretch",
            flexWrap: "wrap",
          }}
        >
          <TextField
            label="Note"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            multiline
            maxRows={6}
            sx={{ flex: "1 1 0", minWidth: 0 }}
            error={add.isError}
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
            sx={{ flexShrink: 0 }}
          >
            Add
          </Button>
          {add.isError && (
            <FormHelperText error sx={{ flexBasis: "100%", mt: 0, mx: 1.75 }}>
              {errorMessage(add.error)}
            </FormHelperText>
          )}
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

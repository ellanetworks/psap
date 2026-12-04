import { useState } from "react";
import {
  Alert,
  Chip,
  InputAdornment,
  List,
  ListItemButton,
  ListItemText,
  TextField,
  Typography,
} from "@mui/material";
import SearchIcon from "@mui/icons-material/Search";
import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import ConfirmDialog from "@/components/ConfirmDialog";
import { errorMessage } from "@/contexts/SnackbarContext";
import { useDebouncedState } from "@/hooks/useDebouncedState";
import {
  listIncidents,
  mergeIncident,
  olderIncident,
  shortId,
  type Incident,
} from "@/queries/incidents";
import { formatDateTime } from "@/utils/dates";

const digits = (n: string) => n.replace(/\D/g, "");

export default function MergeDialog({
  incident,
  onMerged,
  onClose,
}: {
  incident: Incident;
  onMerged: (into: Incident) => void;
  onClose: () => void;
}) {
  const [search, applied, setSearch] = useDebouncedState();
  const [target, setTarget] = useState<Incident | null>(null);
  const q = applied.trim();
  const open = useQuery({
    queryKey: ["incidents", "list", "open", q],
    queryFn: () => listIncidents({ state: "open", q }),
    placeholderData: keepPreviousData,
  });
  const merge = useMutation({
    mutationFn: (other: Incident) => mergeIncident(incident.id, other.id),
    onSuccess: onMerged,
  });
  const numbers = new Set(incident.numbers.map(digits).filter(Boolean));
  const sameCaller = (i: Incident) =>
    i.numbers.some((n) => numbers.has(digits(n)));
  const others = (open.data ?? [])
    .filter((i) => i.id !== incident.id)
    .sort((a, b) => Number(sameCaller(b)) - Number(sameCaller(a)));

  return (
    <ConfirmDialog
      confirmColor="success"
      title={`Merge incident ${shortId(incident.id)}`}
      description="The two become one incident, under the ID of the older one."
      confirmLabel={
        target
          ? `Merge into ${shortId(olderIncident(incident, target).id)}`
          : "Merge"
      }
      pendingLabel="Merging…"
      pending={merge.isPending}
      confirmDisabled={target === null}
      onConfirm={() => target && merge.mutate(target)}
      onClose={onClose}
      maxWidth="sm"
    >
      <TextField
        size="small"
        fullWidth
        placeholder="Number, incident or URN"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        slotProps={{
          htmlInput: { "aria-label": "Search open incidents", maxLength: 200 },
          input: {
            startAdornment: (
              <InputAdornment position="start">
                <SearchIcon fontSize="small" />
              </InputAdornment>
            ),
          },
        }}
        sx={{ mt: 1 }}
      />
      <List
        dense
        aria-label="Open incidents"
        sx={{ maxHeight: 280, overflow: "auto", mt: 1 }}
      >
        {others.map((i) => (
          <ListItemButton
            key={i.id}
            selected={target?.id === i.id}
            onClick={() => setTarget(i)}
          >
            <ListItemText
              primary={`${shortId(i.id)} · ${i.numbers.join(", ") || "Unknown caller"}`}
              secondary={`Started ${formatDateTime(i.created_at)}`}
            />
            {sameCaller(i) && (
              <Chip size="small" variant="outlined" label="Same caller" />
            )}
          </ListItemButton>
        ))}
        {open.isSuccess && others.length === 0 && (
          <Typography variant="body2" color="textSecondary" sx={{ p: 1 }}>
            No other open incident.
          </Typography>
        )}
      </List>
      {merge.isError && (
        <Alert severity="error">{errorMessage(merge.error)}</Alert>
      )}
    </ConfirmDialog>
  );
}

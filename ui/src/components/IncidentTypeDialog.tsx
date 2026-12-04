import { useState } from "react";
import { Autocomplete, TextField } from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import EditDialog from "@/components/EditDialog";
import { useIncidentCodes } from "@/queries/codes";
import {
  setIncidentType,
  type Incident,
  type IncidentCode,
} from "@/queries/incidents";

export default function IncidentTypeDialog({
  incident,
  onClose,
}: {
  incident: Incident;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const codes = useIncidentCodes();
  const types = codes.data?.types ?? [];
  const [picked, setPicked] = useState<IncidentCode | null>(null);
  const value = picked ?? types.find((t) => t.code === incident.type) ?? null;

  const save = useMutation({
    mutationFn: () => setIncidentType(incident.id, value?.code ?? ""),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["incidents"] });
      onClose();
    },
  });

  return (
    <EditDialog
      title={incident.type ? "Change type" : "Set type"}
      valid={value !== null && value.code !== incident.type}
      pending={save.isPending}
      error={save.error ?? codes.error}
      onSubmit={() => save.mutate()}
      onClose={onClose}
      submitLabel="Save"
      pendingLabel="Saving…"
      failure="Could not save the type"
    >
      <Autocomplete
        options={types}
        loading={codes.isPending}
        value={value}
        onChange={(_, v) => setPicked(v)}
        getOptionLabel={(o) => o.label}
        getOptionKey={(o) => o.code}
        isOptionEqualToValue={(a, b) => a.code === b.code}
        filterOptions={(options, { inputValue }) => {
          const q = inputValue.trim().toLowerCase();
          return options.filter(
            (o) =>
              o.label.toLowerCase().includes(q) ||
              o.code.toLowerCase().includes(q),
          );
        }}
        renderOption={({ key, ...props }, o) => (
          <li key={key} {...props}>
            {o.label}
            <span style={{ marginLeft: "auto", paddingLeft: 16, opacity: 0.6 }}>
              {o.code}
            </span>
          </li>
        )}
        renderInput={(params) => (
          <TextField {...params} label="Type" autoFocus />
        )}
      />
    </EditDialog>
  );
}

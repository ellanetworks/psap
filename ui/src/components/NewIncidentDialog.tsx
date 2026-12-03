import { useState } from "react";
import { TextField } from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import EditDialog from "@/components/EditDialog";
import { createIncident, type Incident } from "@/queries/incidents";

const international = /^\+[0-9().-]{1,24}$/;

export default function NewIncidentDialog({
  onCreated,
  onClose,
}: {
  onCreated: (i: Incident) => void;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const [number, setNumber] = useState("");
  const value = number.trim();
  const create = useMutation({
    mutationFn: () => createIncident(value),
    onSuccess: (i) => {
      void client.invalidateQueries({ queryKey: ["incidents"] });
      onCreated(i);
    },
  });

  return (
    <EditDialog
      title="Add Incident"
      valid={value === "" || international.test(value)}
      pending={create.isPending}
      error={create.error}
      onSubmit={() => create.mutate()}
      onClose={onClose}
      submitLabel="Add"
      pendingLabel="Adding…"
      failure="Could not add the incident"
    >
      <TextField
        label="Number"
        value={number}
        onChange={(e) => setNumber(e.target.value)}
        error={value !== "" && !international.test(value)}
        helperText="The number of the person to call or text, in international format, such as +16135550100. Leave empty for none."
        autoFocus
      />
    </EditDialog>
  );
}

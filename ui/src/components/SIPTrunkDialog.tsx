import { useState } from "react";
import { TextField } from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import EditDialog from "@/components/EditDialog";
import { useSnackbar } from "@/contexts/SnackbarContext";
import {
  createSIPTrunk,
  updateSIPTrunk,
  type SIPTrunk,
} from "@/queries/sipTrunks";
import { splitList, validCIDR, validName } from "@/utils/lists";

export default function SIPTrunkDialog({
  trunk,
  onClose,
}: {
  trunk?: SIPTrunk;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const [name, setName] = useState(trunk?.name ?? "");
  const [cidrs, setCIDRs] = useState(trunk?.inbound_cidrs.join(", ") ?? "");

  const params: SIPTrunk = {
    name,
    enabled: trunk?.enabled ?? true,
    inbound_cidrs: splitList(cidrs),
  };

  const save = useMutation({
    mutationFn: () => (trunk ? updateSIPTrunk(params) : createSIPTrunk(params)),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["sipTrunks"] });
      showSnackbar(trunk ? "SIP trunk updated" : "SIP trunk added", "success");
      onClose();
    },
  });

  const errors = {
    name: !trunk && name !== "" && !validName(name),
    cidrs:
      cidrs !== "" &&
      (params.inbound_cidrs.length > 16 ||
        !params.inbound_cidrs.every(validCIDR)),
  };

  const valid =
    (trunk !== undefined || validName(name)) &&
    params.inbound_cidrs.length > 0 &&
    !Object.values(errors).some(Boolean);

  return (
    <EditDialog
      title={trunk ? `Edit ${trunk.name}` : "Add SIP Trunk"}
      valid={valid}
      pending={save.isPending}
      error={save.error}
      onSubmit={() => save.mutate()}
      onClose={onClose}
      submitLabel={trunk ? "Update" : "Add"}
      pendingLabel={trunk ? "Updating…" : "Adding…"}
      failure={trunk ? "Could not update" : "Could not add"}
    >
      <TextField
        label="Name"
        value={name}
        onChange={(e) => setName(e.target.value)}
        disabled={trunk !== undefined}
        error={errors.name}
        helperText="Lowercase letters, digits and inner hyphens, such as ella-ims."
        required
        autoFocus={!trunk}
      />
      <TextField
        label="Inbound networks"
        value={cidrs}
        onChange={(e) => setCIDRs(e.target.value)}
        error={errors.cidrs}
        helperText="Networks that the network's calls come from, separated by commas, such as 10.90.3.0/24."
        required
      />
    </EditDialog>
  );
}

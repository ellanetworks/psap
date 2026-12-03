import { useState } from "react";
import { MenuItem, TextField } from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import EditDialog from "@/components/EditDialog";
import { useSnackbar } from "@/contexts/SnackbarContext";
import {
  createSIPTrunk,
  updateSIPTrunk,
  type SIPTrunk,
} from "@/queries/sipTrunks";
import { listSMSCs } from "@/queries/smscs";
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
  const [callbackURI, setCallbackURI] = useState(trunk?.callback_uri ?? "");
  const [callbackNumber, setCallbackNumber] = useState(
    trunk?.callback_number ?? "",
  );
  const [smsc, setSMSC] = useState(trunk?.smsc ?? "");
  const smscs = useQuery({ queryKey: ["smscs"], queryFn: listSMSCs });
  const names = (smscs.data ?? []).map((s) => s.name);
  if (smsc !== "" && !names.includes(smsc)) names.push(smsc);

  const params: SIPTrunk = {
    name,
    enabled: trunk?.enabled ?? true,
    inbound_cidrs: splitList(cidrs),
    callback_uri: callbackURI.trim(),
    callback_number: callbackNumber.trim(),
    smsc,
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
    callbackURI:
      params.callback_uri !== "" &&
      !/^sips?:[^@\s]+$/i.test(params.callback_uri),
    callbackNumber:
      params.callback_number !== "" &&
      !/^\+[0-9().-]+$/.test(params.callback_number),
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
      <TextField
        label="Callback address"
        value={callbackURI}
        onChange={(e) => setCallbackURI(e.target.value)}
        error={errors.callbackURI}
        helperText="Where callbacks go, as a SIP URI, such as sip:10.90.3.2:5060. Leave empty to place no callbacks."
      />
      <TextField
        label="Callback number"
        value={callbackNumber}
        onChange={(e) => setCallbackNumber(e.target.value)}
        error={errors.callbackNumber}
        helperText="The number callers see on a callback, in international format, such as +16135550100."
      />
      <TextField
        select
        label="SMSC"
        value={smsc}
        onChange={(e) => setSMSC(e.target.value)}
        helperText="The SMSC that texts to this network's callers go through."
      >
        <MenuItem value="">None</MenuItem>
        {names.map((n) => (
          <MenuItem key={n} value={n}>
            {n}
          </MenuItem>
        ))}
      </TextField>
    </EditDialog>
  );
}

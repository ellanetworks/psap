import { useState } from "react";
import { FormControlLabel, Switch, TextField, Typography } from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import EditDialog from "@/components/EditDialog";
import { useSnackbar } from "@/contexts/SnackbarContext";
import {
  createSMSC,
  NO_TLS,
  updateSMSC,
  type Account,
  type SMSC,
  type SMSCParams,
  type TLS,
} from "@/queries/smscs";
import { printable, splitList, validAddress, validName } from "@/utils/lists";

const blank: SMSCParams = {
  name: "",
  enabled: true,
  addresses: [],
  texts: { system_id: "", password: "" },
  aml: null,
  tls: NO_TLS,
};

const paramsOf = (s: SMSC): SMSCParams => ({
  name: s.name,
  enabled: s.enabled,
  addresses: s.addresses,
  texts: s.texts,
  aml: s.aml,
  tls: s.tls,
});

const accountErrors = (a: Account) => ({
  system_id:
    a.system_id !== "" && (a.system_id.length > 15 || !printable(a.system_id)),
  password: a.password.length > 8 || !printable(a.password),
});

export default function SMSCDialog({
  smsc,
  onClose,
}: {
  smsc?: SMSC;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const [p, setP] = useState<SMSCParams>(smsc ? paramsOf(smsc) : blank);
  const [addresses, setAddresses] = useState(p.addresses.join(", "));
  const [aml, setAML] = useState<Account>(
    p.aml ?? { system_id: "", password: "" },
  );

  const set = <K extends keyof SMSCParams>(key: K, value: SMSCParams[K]) =>
    setP((prev) => ({ ...prev, [key]: value }));
  const setTexts = (key: keyof Account, value: string) =>
    setP((prev) => ({ ...prev, texts: { ...prev.texts, [key]: value } }));
  const setTLS = <K extends keyof TLS>(key: K, value: TLS[K]) =>
    setP((prev) => ({ ...prev, tls: { ...prev.tls, [key]: value } }));

  const amlOn = p.aml !== null;
  const params: SMSCParams = {
    ...p,
    addresses: splitList(addresses),
    aml: amlOn ? aml : null,
  };

  const save = useMutation({
    mutationFn: () => (smsc ? updateSMSC(params) : createSMSC(params)),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["smscs"] });
      showSnackbar(smsc ? "SMSC updated" : "SMSC added", "success");
      onClose();
    },
  });

  const textsErrors = accountErrors(p.texts);
  const amlErrors = accountErrors(aml);
  const errors = {
    name: !smsc && p.name !== "" && !validName(p.name),
    addresses:
      addresses !== "" &&
      (params.addresses.length > 8 ||
        !params.addresses.every(validAddress) ||
        new Set(params.addresses).size !== params.addresses.length),
    texts: textsErrors.system_id || textsErrors.password,
    aml:
      amlOn &&
      (aml.system_id === "" || amlErrors.system_id || amlErrors.password),
    tls: p.tls.enabled && (p.tls.certificate === "") !== (p.tls.key === ""),
  };

  const valid =
    (smsc !== undefined || validName(p.name)) &&
    params.addresses.length > 0 &&
    p.texts.system_id !== "" &&
    !Object.values(errors).some(Boolean);

  return (
    <EditDialog
      title={smsc ? `Edit ${smsc.name}` : "Add SMSC"}
      valid={valid}
      pending={save.isPending}
      error={save.error}
      onSubmit={() => save.mutate()}
      onClose={onClose}
      submitLabel={smsc ? "Update" : "Add"}
      pendingLabel={smsc ? "Updating…" : "Adding…"}
      failure={smsc ? "Could not update" : "Could not add"}
      fixedHeight
    >
      <TextField
        label="Name"
        value={p.name}
        onChange={(e) => set("name", e.target.value)}
        disabled={smsc !== undefined}
        error={errors.name}
        helperText="Lowercase letters, digits and inner hyphens, such as ella-smsc."
        required
        autoFocus={!smsc}
      />
      <TextField
        label="Addresses"
        value={addresses}
        onChange={(e) => setAddresses(e.target.value)}
        error={errors.addresses}
        helperText="host:port of each SMSC node, separated by commas, such as 10.90.3.5:2775."
        required
      />
      <Typography variant="subtitle2" component="h3">
        Texts account
      </Typography>
      <TextField
        label="Texts system ID"
        value={p.texts.system_id}
        onChange={(e) => setTexts("system_id", e.target.value)}
        error={textsErrors.system_id}
        helperText="The ESME of the SMSC's emergency text service: 1 to 15 characters."
        required
      />
      <TextField
        label="Texts password"
        value={p.texts.password}
        onChange={(e) => setTexts("password", e.target.value)}
        error={textsErrors.password}
        helperText="At most 8 characters."
      />

      <Typography variant="subtitle2" component="h3">
        AML account
      </Typography>
      <FormControlLabel
        control={
          <Switch
            checked={amlOn}
            onChange={(e) => set("aml", e.target.checked ? aml : null)}
          />
        }
        label="The SMSC sends AML"
      />
      {amlOn && (
        <>
          <TextField
            label="AML system ID"
            value={aml.system_id}
            onChange={(e) => setAML({ ...aml, system_id: e.target.value })}
            error={amlErrors.system_id}
            helperText="The ESME of the SMSC's AML service: 1 to 15 characters."
            required
          />
          <TextField
            label="AML password"
            value={aml.password}
            onChange={(e) => setAML({ ...aml, password: e.target.value })}
            error={amlErrors.password}
            helperText="At most 8 characters."
          />
        </>
      )}

      <Typography variant="subtitle2" component="h3">
        TLS
      </Typography>
      <FormControlLabel
        control={
          <Switch
            checked={p.tls.enabled}
            onChange={(e) => setTLS("enabled", e.target.checked)}
          />
        }
        label="TLS"
      />
      {p.tls.enabled && (
        <>
          <TextField
            label="Server name"
            value={p.tls.server_name}
            onChange={(e) => setTLS("server_name", e.target.value)}
            helperText="Empty for the host of each address."
          />
          <TextField
            label="CA certificate"
            value={p.tls.ca_certificate}
            onChange={(e) => setTLS("ca_certificate", e.target.value)}
            helperText="PEM. Empty for the system's certificates."
            multiline
            minRows={2}
          />
          <TextField
            label="Client certificate"
            value={p.tls.certificate}
            onChange={(e) => setTLS("certificate", e.target.value)}
            error={errors.tls}
            helperText="PEM, for mutual TLS. Set with the key."
            multiline
            minRows={2}
          />
          <TextField
            label="Client key"
            value={p.tls.key}
            onChange={(e) => setTLS("key", e.target.value)}
            error={errors.tls}
            helperText="PEM."
            multiline
            minRows={2}
          />
          <FormControlLabel
            control={
              <Switch
                checked={p.tls.insecure_skip_verify}
                onChange={(e) =>
                  setTLS("insecure_skip_verify", e.target.checked)
                }
              />
            }
            label="Accept any SMSC certificate"
          />
        </>
      )}
    </EditDialog>
  );
}

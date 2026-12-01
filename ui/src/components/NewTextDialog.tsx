import { useState } from "react";
import { TextField } from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import EditDialog from "@/components/EditDialog";
import { useSnackbar } from "@/contexts/SnackbarContext";
import { sendText, textSize, type Text } from "@/queries/texts";

const digits = /^[0-9]{1,20}$/;

export default function NewTextDialog({
  onSent,
  onClose,
}: {
  onSent: (t: Text) => void;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const [to, setTo] = useState("");
  const [from, setFrom] = useState("911");
  const [text, setText] = useState("");
  const size = textSize(text);

  const send = useMutation({
    mutationFn: () => sendText(to, text, from),
    onSuccess: (t) => {
      void client.invalidateQueries({ queryKey: ["texts"] });
      showSnackbar("Text sent", "success");
      onSent(t);
    },
  });

  return (
    <EditDialog
      title="New text"
      valid={digits.test(to) && digits.test(from) && text.trim() !== ""}
      pending={send.isPending}
      error={send.error}
      onSubmit={() => send.mutate()}
      onClose={onClose}
      submitLabel="Send"
      pendingLabel="Sending…"
      failure="Could not send"
    >
      <TextField
        label="To"
        value={to}
        onChange={(e) => setTo(e.target.value)}
        error={to !== "" && !digits.test(to)}
        helperText="The phone's number in international format, digits only, such as 15551230001."
        required
        autoFocus
      />
      <TextField
        label="From"
        value={from}
        onChange={(e) => setFrom(e.target.value)}
        error={!digits.test(from)}
        helperText="The number the phone sees the text from."
        required
      />
      <TextField
        label="Text"
        value={text}
        onChange={(e) => setText(e.target.value)}
        multiline
        minRows={3}
        helperText={`${size.encoding} · ${size.units} · ${size.parts} ${size.parts === 1 ? "part" : "parts"}`}
        required
      />
    </EditDialog>
  );
}

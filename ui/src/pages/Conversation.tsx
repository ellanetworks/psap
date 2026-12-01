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
import { useParams } from "react-router-dom";
import PageHeader from "@/components/PageHeader";
import TextDetailsDialog from "@/components/TextDetailsDialog";
import {
  listConversationTexts,
  sendText,
  textSize,
  type Text,
  type TextStatus,
} from "@/queries/texts";
import { formatDateTime } from "@/utils/dates";

export const THREAD_REFRESH_MS = 2000;

const STATUS_LABELS: Record<TextStatus, string> = {
  received: "Received",
  incomplete: "Incomplete",
  sending: "Sending",
  sent: "Sent",
  delivered: "Delivered",
  failed: "Failed",
};

export default function Conversation() {
  const { msisdn = "" } = useParams();

  return (
    <Box>
      <PageHeader
        id="conversation"
        title={msisdn}
        parent={{ label: "Texts", to: "/texts" }}
      />
      <Thread msisdn={msisdn} />
    </Box>
  );
}

function Thread({ msisdn }: { msisdn: string }) {
  const client = useQueryClient();
  const texts = useQuery({
    queryKey: ["texts", "thread", msisdn],
    queryFn: () => listConversationTexts(msisdn),
    refetchInterval: THREAD_REFRESH_MS,
  });
  const [reply, setReply] = useState("");
  const [details, setDetails] = useState<Text | null>(null);
  const end = useRef<HTMLDivElement>(null);
  const count = texts.data?.length ?? 0;

  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [count]);

  const send = useMutation({
    mutationFn: () => sendText(msisdn, reply),
    onSuccess: () => {
      setReply("");
      void client.invalidateQueries({ queryKey: ["texts"] });
    },
  });

  const size = textSize(reply);
  const lastIn = [...(texts.data ?? [])]
    .reverse()
    .find((t) => t.direction === "in");

  return (
    <Paper
      variant="outlined"
      sx={{
        display: "flex",
        flexDirection: "column",
        maxHeight: "calc(100vh - 260px)",
        minHeight: 400,
      }}
    >
      {lastIn && (
        <Box sx={{ px: 2, py: 1.5, borderBottom: 1, borderColor: "divider" }}>
          <Typography variant="body2" color="textSecondary">
            Texted {lastIn.number} through {lastIn.smsc}
          </Typography>
        </Box>
      )}
      <Box
        role="log"
        aria-label="Messages"
        sx={{
          flexGrow: 1,
          overflow: "auto",
          p: 2,
          display: "flex",
          flexDirection: "column",
          gap: 1,
          minHeight: 240,
        }}
      >
        {texts.isError && <Alert severity="error">{texts.error.message}</Alert>}
        {(texts.data ?? []).map((t) => (
          <Bubble key={t.id} text={t} onOpen={() => setDetails(t)} />
        ))}
        <div ref={end} />
      </Box>
      <Box
        component="form"
        onSubmit={(e) => {
          e.preventDefault();
          if (reply.trim() !== "" && !send.isPending) send.mutate();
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
          label="Reply"
          value={reply}
          onChange={(e) => setReply(e.target.value)}
          multiline
          maxRows={4}
          fullWidth
          error={send.isError}
          helperText={
            send.isError
              ? send.error.message
              : `${size.encoding} · ${size.units} · ${size.parts} ${size.parts === 1 ? "part" : "parts"}`
          }
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              if (reply.trim() !== "" && !send.isPending) send.mutate();
            }
          }}
        />
        <Button
          type="submit"
          variant="contained"
          color="success"
          disabled={reply.trim() === "" || send.isPending}
          sx={{ mt: 1 }}
        >
          Send
        </Button>
      </Box>
      {details && (
        <TextDetailsDialog text={details} onClose={() => setDetails(null)} />
      )}
    </Paper>
  );
}

function Bubble({ text, onOpen }: { text: Text; onOpen: () => void }) {
  const out = text.direction === "out";
  const problem = text.status === "failed" || text.status === "incomplete";

  return (
    <Box
      component="button"
      type="button"
      onClick={onOpen}
      aria-label={`${out ? "Sent" : "Received"} text ${text.id}`}
      sx={{
        alignSelf: out ? "flex-end" : "flex-start",
        maxWidth: "75%",
        textAlign: "left",
        font: "inherit",
        cursor: "pointer",
        border: 1,
        borderColor: problem ? "error.main" : "divider",
        borderRadius: 2,
        px: 1.5,
        py: 1,
        bgcolor: out ? "primary.main" : "backgroundSubtle",
        color: out ? "primary.contrastText" : "text.primary",
      }}
    >
      <Typography sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
        {text.text || "(no text)"}
      </Typography>
      <Typography
        variant="caption"
        sx={{ display: "block", opacity: 0.8, mt: 0.5 }}
      >
        {formatDateTime(text.created_at)}
        {(out || problem) && ` · ${STATUS_LABELS[text.status]}`}
        {text.error && ` · ${text.error}`}
      </Typography>
    </Box>
  );
}

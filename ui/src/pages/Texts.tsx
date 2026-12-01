import { useEffect, useRef, useState } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  List,
  ListItemButton,
  ListItemText,
  Paper,
  TextField,
  Typography,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import NewTextDialog from "@/components/NewTextDialog";
import PageHeader from "@/components/PageHeader";
import TextDetailsDialog from "@/components/TextDetailsDialog";
import TextRetention from "@/components/TextRetention";
import {
  listConversations,
  listConversationTexts,
  sendText,
  textSize,
  type Text,
  type TextStatus,
} from "@/queries/texts";
import { formatDateTime } from "@/utils/dates";

export const TEXTS_REFRESH_MS = 2000;

const STATUS_LABELS: Record<TextStatus, string> = {
  received: "Received",
  incomplete: "Incomplete",
  sending: "Sending",
  sent: "Sent",
  delivered: "Delivered",
  failed: "Failed",
};

export default function Texts() {
  const [selected, setSelected] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const conversations = useQuery({
    queryKey: ["texts", "conversations"],
    queryFn: listConversations,
    refetchInterval: TEXTS_REFRESH_MS,
  });

  const current =
    selected ??
    (conversations.data && conversations.data.length > 0
      ? conversations.data[0].msisdn
      : null);

  return (
    <Box>
      <PageHeader
        id="texts"
        title="Texts"
        description="Emergency texts from phones, and the replies of this PSAP."
        action={
          <Button
            variant="contained"
            color="success"
            onClick={() => setCreating(true)}
          >
            New text
          </Button>
        }
      />
      <Box sx={{ display: "flex", justifyContent: "flex-end", mb: 2 }}>
        <TextRetention />
      </Box>
      {conversations.isError && (
        <Alert severity="error">{conversations.error.message}</Alert>
      )}
      {conversations.data?.length === 0 ? (
        <Paper variant="outlined" sx={{ p: 4, textAlign: "center" }}>
          <Typography color="textSecondary">
            No texts yet. Texts to the emergency numbers of the SMSCs appear
            here.
          </Typography>
        </Paper>
      ) : (
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr", md: "320px 1fr" },
            gap: 2,
          }}
        >
          <Paper variant="outlined" sx={{ overflow: "auto", maxHeight: 640 }}>
            <List aria-label="Conversations" disablePadding>
              {(conversations.data ?? []).map((c) => (
                <ListItemButton
                  key={c.msisdn}
                  selected={c.msisdn === current}
                  onClick={() => setSelected(c.msisdn)}
                  divider
                >
                  <ListItemText
                    primary={
                      <Box
                        sx={{ display: "flex", alignItems: "center", gap: 1 }}
                      >
                        <Typography sx={{ fontWeight: 600 }}>
                          {c.msisdn}
                        </Typography>
                        {c.number && (
                          <Chip
                            label={c.number}
                            size="small"
                            variant="outlined"
                          />
                        )}
                        <Typography
                          variant="caption"
                          color="textSecondary"
                          sx={{ ml: "auto" }}
                        >
                          {formatDateTime(c.last.created_at)}
                        </Typography>
                      </Box>
                    }
                    secondary={`${c.last.direction === "out" ? "You: " : ""}${c.last.text}`}
                    slotProps={{ secondary: { noWrap: true } }}
                  />
                </ListItemButton>
              ))}
            </List>
          </Paper>
          {current && <Thread msisdn={current} />}
        </Box>
      )}
      {creating && (
        <NewTextDialog
          onSent={(t) => {
            setSelected(t.msisdn);
            setCreating(false);
          }}
          onClose={() => setCreating(false)}
        />
      )}
    </Box>
  );
}

function Thread({ msisdn }: { msisdn: string }) {
  const client = useQueryClient();
  const texts = useQuery({
    queryKey: ["texts", "thread", msisdn],
    queryFn: () => listConversationTexts(msisdn),
    refetchInterval: TEXTS_REFRESH_MS,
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
      sx={{ display: "flex", flexDirection: "column", maxHeight: 640 }}
    >
      <Box sx={{ px: 2, py: 1.5, borderBottom: 1, borderColor: "divider" }}>
        <Typography variant="h6" component="h2">
          {msisdn}
        </Typography>
        {lastIn && (
          <Typography variant="body2" color="textSecondary">
            Texted {lastIn.number} through {lastIn.smsc}
          </Typography>
        )}
      </Box>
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

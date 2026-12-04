import {
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  List,
  ListItem,
  ListItemIcon,
  ListItemText,
  ListSubheader,
  Typography,
} from "@mui/material";
import CallIcon from "@mui/icons-material/Call";
import PhoneMissedIcon from "@mui/icons-material/PhoneMissed";
import SmsIcon from "@mui/icons-material/Sms";
import {
  formatWait,
  useNow,
  useQueue,
  waitedSeconds,
} from "@/contexts/QueueContext";
import { useTakeQueueItem } from "@/hooks/useTakeQueueItem";
import { queueKey, type QueueItem } from "@/queries/queue";

const ICONS = {
  call: <CallIcon color="error" />,
  text: <SmsIcon color="error" />,
  abandoned: <PhoneMissedIcon color="warning" />,
  cut_off: <PhoneMissedIcon color="warning" />,
};

const clock = (iso: string) =>
  new Date(iso).toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });

function Row({
  item,
  now,
  label,
  onTake,
}: {
  item: QueueItem;
  now: number;
  label: string;
  onTake: (item: QueueItem) => void;
}) {
  const { queue, offset } = useQueue();
  const waited = waitedSeconds(item.waiting_since, offset, now);
  const late =
    (item.kind === "call" || item.kind === "text") &&
    queue !== null &&
    waited >= queue.warning_after_seconds;
  const what =
    item.kind === "call"
      ? "Call"
      : item.kind === "text"
        ? `Text: ${item.text}`
        : item.kind === "cut_off"
          ? "Cut-off call"
          : "Abandoned call";

  return (
    <ListItem
      secondaryAction={
        <Button
          size="small"
          variant={label === "Answer" ? "contained" : "outlined"}
          color={label === "Answer" ? "success" : "primary"}
          onClick={() => onTake(item)}
        >
          {label}
        </Button>
      }
      sx={{ pr: 12 }}
    >
      <ListItemIcon>{ICONS[item.kind]}</ListItemIcon>
      <ListItemText
        primary={item.number || "Unknown caller"}
        secondary={
          <Box
            component="span"
            sx={{ display: "flex", gap: 1, alignItems: "center" }}
          >
            <Box
              component="span"
              sx={{
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
                maxWidth: 180,
              }}
            >
              {what}
            </Box>
            <Box
              component="span"
              sx={late ? { color: "error.main", fontWeight: 700 } : undefined}
            >
              {formatWait(waited)} · since {clock(item.waiting_since)}
            </Box>
          </Box>
        }
      />
    </ListItem>
  );
}

export default function QueueDialog({ onClose }: { onClose: () => void }) {
  const { queue } = useQueue();
  const { take, label } = useTakeQueueItem();
  const now = useNow(true);

  const items = queue?.items ?? [];
  const abandoned = queue?.abandoned ?? [];
  const onTake = (item: QueueItem) => {
    onClose();
    void take(item);
  };
  const rows = (list: QueueItem[]) =>
    list.map((item) => (
      <Row
        key={queueKey(item)}
        item={item}
        now={now}
        label={label(item)}
        onTake={onTake}
      />
    ));

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>Waiting Emergencies</DialogTitle>
      <DialogContent sx={{ px: 0 }}>
        <List dense aria-label="Waiting and abandoned emergencies">
          <ListSubheader>Waiting</ListSubheader>
          {rows(items)}
          {items.length === 0 && (
            <Typography variant="body2" color="textSecondary" sx={{ px: 2 }}>
              No emergency is waiting.
            </Typography>
          )}
          <ListSubheader>Abandoned, not called back</ListSubheader>
          {rows(abandoned)}
          {abandoned.length === 0 && (
            <Typography variant="body2" color="textSecondary" sx={{ px: 2 }}>
              No abandoned call.
            </Typography>
          )}
        </List>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
}

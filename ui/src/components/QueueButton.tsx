import { useState } from "react";
import {
  Badge,
  Box,
  Button,
  Chip,
  IconButton,
  List,
  ListItem,
  ListItemIcon,
  ListItemText,
  ListSubheader,
  Popover,
  Typography,
} from "@mui/material";
import CallIcon from "@mui/icons-material/Call";
import PhoneMissedIcon from "@mui/icons-material/PhoneMissed";
import SmsIcon from "@mui/icons-material/Sms";
import NotificationsIcon from "@mui/icons-material/Notifications";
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
};

function Row({
  item,
  now,
  onTake,
}: {
  item: QueueItem;
  now: number;
  onTake: (item: QueueItem) => void;
}) {
  const { queue, offset } = useQueue();
  const waited = waitedSeconds(item.waiting_since, offset, now);
  const late =
    item.kind !== "abandoned" &&
    queue !== null &&
    waited >= queue.warning_after_seconds;
  const what =
    item.kind === "call"
      ? "Call"
      : item.kind === "text"
        ? `Text: ${item.text}`
        : "Abandoned call";

  return (
    <ListItem
      secondaryAction={
        <Button
          size="small"
          variant={item.kind === "call" ? "contained" : "outlined"}
          color={item.kind === "call" ? "success" : "primary"}
          onClick={() => onTake(item)}
        >
          {item.kind === "call" ? "Answer" : "Open"}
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
            <span>{formatWait(waited)}</span>
            {late && (
              <Chip
                size="small"
                color="error"
                variant="outlined"
                label="Too long"
              />
            )}
          </Box>
        }
      />
    </ListItem>
  );
}

export default function QueueButton() {
  const { enabled, queue } = useQueue();
  const take = useTakeQueueItem();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const now = useNow(anchor !== null);
  if (!enabled) return null;

  const items = queue?.items ?? [];
  const abandoned = queue?.abandoned ?? [];
  const onTake = (item: QueueItem) => {
    setAnchor(null);
    void take(item);
  };

  return (
    <>
      <IconButton
        color="inherit"
        aria-label={`Waiting emergencies: ${items.length}`}
        aria-haspopup="dialog"
        onClick={(e) => setAnchor(e.currentTarget)}
        sx={{ mr: 1 }}
      >
        <Badge badgeContent={items.length} color="error">
          <NotificationsIcon />
        </Badge>
      </IconButton>
      <Popover
        open={anchor !== null}
        anchorEl={anchor}
        onClose={() => setAnchor(null)}
        anchorOrigin={{ vertical: "bottom", horizontal: "right" }}
        transformOrigin={{ vertical: "top", horizontal: "right" }}
        slotProps={{ paper: { sx: { width: 420, maxWidth: "100vw" } } }}
      >
        <List dense aria-label="Waiting emergencies">
          <ListSubheader>Waiting</ListSubheader>
          {items.map((item) => (
            <Row key={queueKey(item)} item={item} now={now} onTake={onTake} />
          ))}
          {items.length === 0 && (
            <Typography variant="body2" color="textSecondary" sx={{ px: 2 }}>
              No emergency is waiting.
            </Typography>
          )}
          <ListSubheader>Abandoned, not called back</ListSubheader>
          {abandoned.map((item) => (
            <Row key={queueKey(item)} item={item} now={now} onTake={onTake} />
          ))}
          {abandoned.length === 0 && (
            <Typography variant="body2" color="textSecondary" sx={{ px: 2 }}>
              No abandoned call.
            </Typography>
          )}
        </List>
      </Popover>
    </>
  );
}

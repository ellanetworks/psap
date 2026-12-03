import { useEffect, useMemo, useState } from "react";
import { Alert, Box, Button, Stack } from "@mui/material";
import { useNavigate } from "react-router-dom";
import {
  formatWait,
  useNow,
  useQueue,
  waitedSeconds,
} from "@/contexts/QueueContext";
import { useVoice } from "@/contexts/VoiceContext";
import { useAlertSound, type Tone } from "@/hooks/useAlertSound";
import { useAvailability } from "@/hooks/useAvailability";
import { useTakeQueueItem } from "@/hooks/useTakeQueueItem";
import {
  useDesktopNotifications,
  type DesktopAlert,
} from "@/hooks/useDesktopNotifications";
import { incidentPath } from "@/queries/incidents";
import { queueKey } from "@/queries/queue";
import { setWaitingCount } from "@/utils/title";

function useVisible() {
  const [visible, setVisible] = useState(
    () => document.visibilityState === "visible" && document.hasFocus(),
  );
  useEffect(() => {
    const update = () =>
      setVisible(document.visibilityState === "visible" && document.hasFocus());
    document.addEventListener("visibilitychange", update);
    window.addEventListener("focus", update);
    window.addEventListener("blur", update);
    return () => {
      document.removeEventListener("visibilitychange", update);
      window.removeEventListener("focus", update);
      window.removeEventListener("blur", update);
    };
  }, []);
  return visible;
}

export function useAlertTone(): Tone | null {
  const { enabled, queue, connected, offset } = useQueue();
  const { available } = useAvailability();
  const voice = useVoice();
  const waiting = queue?.items ?? [];
  const now = useNow(waiting.length > 0);

  if (!enabled || !available) return null;
  if (!connected) return "soft";
  if (waiting.length === 0) return null;
  if (voice.callId !== null) return "soft";
  const oldest = waitedSeconds(waiting[0].waiting_since, offset, now);
  if (oldest >= (queue?.warning_after_seconds ?? Infinity)) return "urgent";
  return waiting.some((i) => i.kind === "call") ? "ring" : "chime";
}

export default function QueueAlerts() {
  const { enabled, queue, connected, offset } = useQueue();
  const availability = useAvailability();
  const { available } = availability;
  const navigate = useNavigate();
  const take = useTakeQueueItem();
  const visible = useVisible();
  const tone = useAlertTone();
  const sound = useAlertSound(tone);
  const [taking, setTaking] = useState(false);

  const waiting = queue?.items;
  const count = waiting?.length ?? 0;
  const now = useNow(count > 0);

  useEffect(() => {
    setWaitingCount(count);
    return () => setWaitingCount(0);
  }, [count]);

  const alerts = useMemo<DesktopAlert[]>(() => {
    if (!waiting || visible || !available) return [];
    return waiting.map((item) => ({
      key: queueKey(item),
      title:
        item.kind === "call"
          ? `Emergency call from ${item.number || "an unknown caller"}`
          : `Emergency text from ${item.number}`,
      body:
        item.kind === "call"
          ? item.located
            ? "With a location"
            : "Without a location"
          : item.text,
      onClick: () => void navigate(incidentPath(item.incident_id)),
    }));
  }, [waiting, visible, available, navigate]);
  useDesktopNotifications(alerts);

  if (!enabled) return null;

  const oldest = waiting?.[0];
  const longest = oldest ? waitedSeconds(oldest.waiting_since, offset, now) : 0;
  const late = queue !== null && longest >= queue.warning_after_seconds;
  const unstaffed = connected && queue !== null && queue.available === 0;

  return (
    <Box
      sx={{
        position: "sticky",
        top: { xs: 56, sm: 64 },
        zIndex: (t) => t.zIndex.appBar - 1,
      }}
    >
      <Stack component="section" spacing={0} aria-label="Alerts">
        {!connected && (
          <Alert severity="error" variant="filled" square role="alert">
            Not receiving emergencies: the connection to Ella PSAP is lost.
            Retrying…
          </Alert>
        )}
        {oldest && (
          <Alert
            severity="error"
            variant="filled"
            square
            role="alert"
            action={
              <Button
                color="inherit"
                variant="outlined"
                size="small"
                disabled={taking}
                onClick={() => {
                  setTaking(true);
                  void take(oldest).finally(() => setTaking(false));
                }}
              >
                {oldest.kind === "call" ? "Answer" : "Open"}
              </Button>
            }
          >
            {count === 1
              ? `Emergency ${oldest.kind === "call" ? "call" : "text"} waiting`
              : `${count} emergencies waiting`}
            {` · longest ${formatWait(longest)}`}
            {late && " · Waiting too long"}
          </Alert>
        )}
        {unstaffed && (
          <Alert
            severity="warning"
            variant="filled"
            square
            action={
              !available && (
                <Button
                  color="inherit"
                  variant="outlined"
                  size="small"
                  disabled={availability.pending}
                  onClick={() => void availability.set(true)}
                >
                  Make me available
                </Button>
              )
            }
          >
            No call taker is available: incoming emergencies ring for nobody.
          </Alert>
        )}
        {available && sound.blocked && (
          <Alert severity="info" square>
            Sound is off. Click anywhere to turn it on.
          </Alert>
        )}
      </Stack>
    </Box>
  );
}

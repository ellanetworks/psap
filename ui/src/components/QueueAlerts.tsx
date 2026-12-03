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
import {
  useDesktopNotifications,
  type DesktopAlert,
} from "@/hooks/useDesktopNotifications";
import { useTakeQueueItem } from "@/hooks/useTakeQueueItem";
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
  const { available, loaded } = useAvailability();
  const voice = useVoice();
  const waiting = queue?.items ?? [];
  const now = useNow(waiting.length > 0);

  if (!enabled || !loaded || !available) return null;
  if (!connected) return "chime";
  if (waiting.length === 0) return null;
  const oldest = waitedSeconds(waiting[0].waiting_since, offset, now);
  if (oldest >= (queue?.warning_after_seconds ?? Infinity)) return "urgent";
  if (voice.callId !== null) return "soft";
  return waiting.some((i) => i.kind === "call") ? "ring" : "chime";
}

const clock = (iso: string) =>
  new Date(iso).toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });

export default function QueueAlerts() {
  const { enabled, queue, connected, offset } = useQueue();
  const availability = useAvailability();
  const { available } = availability;
  const navigate = useNavigate();
  const { take, label } = useTakeQueueItem();
  const visible = useVisible();
  const tone = useAlertTone();
  const sound = useAlertSound(tone);
  const [taking, setTaking] = useState(false);

  const waiting = queue?.items;
  const abandoned = queue?.abandoned ?? [];
  const count = waiting?.length ?? 0;
  const now = useNow(count > 0);

  useEffect(() => {
    setWaitingCount(count);
    return () => setWaitingCount(0);
  }, [count]);

  const alerts = useMemo<DesktopAlert[]>(() => {
    if (!waiting || !available) return [];
    return waiting.map((item) => ({
      key: queueKey(item),
      title:
        item.kind === "call"
          ? "Emergency call waiting"
          : "Emergency text waiting",
      body: `From ${item.number || "an unknown caller"}. Open Ella PSAP to handle it.`,
      onClick: () => void navigate(incidentPath(item.incident_id)),
    }));
  }, [waiting, available, navigate]);
  useDesktopNotifications(alerts, !visible);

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
                {label(oldest)}
              </Button>
            }
          >
            {count === 1
              ? `Emergency ${oldest.kind === "call" ? "call" : "text"} waiting`
              : `${count} emergencies waiting`}
            {late && " · Waiting too long"}
            {!connected &&
              ` · As of ${clock(queue?.now ?? oldest.waiting_since)}`}
            <span aria-hidden="true">{` · longest ${formatWait(longest)}`}</span>
          </Alert>
        )}
        {abandoned.length > 0 && (
          <Alert
            severity="warning"
            square
            action={
              <Button
                color="inherit"
                size="small"
                onClick={() => void take(abandoned[0])}
              >
                Open
              </Button>
            }
          >
            {abandoned.length === 1
              ? "An abandoned call is not called back yet"
              : `${abandoned.length} abandoned calls are not called back yet`}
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
                  onClick={() => availability.set(true)}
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
          <Alert severity="warning" variant="filled" square>
            Sound is off, so emergencies do not ring. Click anywhere to turn it
            on.
          </Alert>
        )}
      </Stack>
    </Box>
  );
}

import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Alert, Box, Button } from "@mui/material";
import { keyframes } from "@mui/material/styles";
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
import QueueDialog from "@/components/QueueDialog";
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

const pulse = keyframes`
  50% { filter: brightness(0.7); }
`;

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

export default function QueueAlerts() {
  const { enabled, queue, connected, offset } = useQueue();
  const { available } = useAvailability();
  const navigate = useNavigate();
  const { take, label } = useTakeQueueItem();
  const visible = useVisible();
  const tone = useAlertTone();
  const sound = useAlertSound(tone);
  const [taking, setTaking] = useState(false);
  const [showing, setShowing] = useState(false);

  const waiting = queue?.items;
  const abandoned = queue?.abandoned ?? [];
  const count = waiting?.length ?? 0;
  const now = useNow(count > 0);

  useEffect(() => {
    setWaitingCount(available ? count : 0);
    return () => setWaitingCount(0);
  }, [count, available]);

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

  if (!enabled || !available) return null;

  const oldest = waiting?.[0];
  const longest = oldest ? waitedSeconds(oldest.waiting_since, offset, now) : 0;
  const late = queue !== null && longest >= queue.warning_after_seconds;
  const target = oldest ?? abandoned[0];
  const soundOff = sound.blocked
    ? "Sound is off: click anywhere to turn it on."
    : "";

  let banner: { severity: "error" | "warning"; text: ReactNode } | null = null;
  if (!connected) {
    banner = {
      severity: "error",
      text: "Not receiving emergencies: the connection to Ella PSAP is lost. Retrying…",
    };
  } else if (oldest) {
    banner = {
      severity: "error",
      text: (
        <>
          {count === 1
            ? `Emergency ${oldest.kind === "call" ? "call" : "text"} waiting`
            : `${count} emergencies waiting`}
          <Box
            component="span"
            aria-hidden="true"
            sx={{ fontWeight: late ? 700 : undefined }}
          >{` · ${count > 1 ? "oldest " : ""}${formatWait(longest)}`}</Box>
          {abandoned.length > 0 &&
            ` · ${abandoned.length} abandoned, not called back`}
          {soundOff && ` · ${soundOff}`}
        </>
      ),
    };
  } else if (abandoned.length > 0) {
    banner = {
      severity: "warning",
      text: `${abandoned.length === 1 ? "An abandoned call is" : `${abandoned.length} abandoned calls are`} not called back yet.${soundOff && ` ${soundOff}`}`,
    };
  } else if (soundOff) {
    banner = { severity: "warning", text: soundOff };
  }
  if (!banner) return null;

  return (
    <Box
      component="section"
      aria-label="Alerts"
      sx={{
        position: "sticky",
        top: { xs: 56, sm: 64 },
        zIndex: (t) => t.zIndex.appBar - 1,
      }}
    >
      <Alert
        severity={banner.severity}
        variant="filled"
        square
        role={banner.severity === "error" ? "alert" : "status"}
        data-late={connected && late}
        sx={
          connected && late
            ? {
                animation: `${pulse} 1.6s ease-in-out infinite`,
                "@media (prefers-reduced-motion: reduce)": {
                  animation: "none",
                },
              }
            : undefined
        }
        action={
          connected &&
          target && (
            <Box sx={{ display: "flex", gap: 1 }}>
              {count + abandoned.length > 1 && (
                <Button
                  color="inherit"
                  size="small"
                  onClick={() => setShowing(true)}
                >
                  Show all
                </Button>
              )}
              <Button
                color="inherit"
                variant="outlined"
                size="small"
                disabled={taking}
                onClick={() => {
                  setTaking(true);
                  void take(target).finally(() => setTaking(false));
                }}
              >
                {label(target)}
              </Button>
            </Box>
          )
        }
      >
        {banner.text}
      </Alert>
      {showing && <QueueDialog onClose={() => setShowing(false)} />}
    </Box>
  );
}

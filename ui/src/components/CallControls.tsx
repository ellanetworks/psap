import { useEffect, useState, type ReactNode } from "react";
import { Alert, Box, Button, Stack, Typography } from "@mui/material";
import { useQueryClient } from "@tanstack/react-query";
import CallIcon from "@mui/icons-material/Call";
import CallEndIcon from "@mui/icons-material/CallEnd";
import MicIcon from "@mui/icons-material/Mic";
import MicOffIcon from "@mui/icons-material/MicOff";
import PhoneCallbackIcon from "@mui/icons-material/PhoneCallback";
import { useAuth } from "@/contexts/AuthContext";
import { errorMessage } from "@/contexts/SnackbarContext";
import { useVoice, type VoiceStatus } from "@/contexts/VoiceContext";
import { hangUpCall, isLive, type Call } from "@/queries/calls";

const STATUS_TEXT: Record<VoiceStatus, string> = {
  connecting: "Connecting the audio…",
  connected: "Connected",
  lost: "The audio connection was lost.",
};

const SLOT = { minWidth: 140, whiteSpace: "nowrap" } as const;

function elapsed(since: string | null, now: number): string {
  if (!since) return "";
  const s = Math.max(0, Math.floor((now - Date.parse(since)) / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

function useNow(active: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [active]);
  return now;
}

export interface CallControlParts {
  buttons: ReactNode;
  status: string;
  hint: string;
  error: ReactNode;
}

export default function CallControls({
  call,
  callback,
  dial,
  disabled = false,
  children,
}: {
  call?: Call;
  callback?: Call;
  dial?: { incidentId: string; number: string };
  disabled?: boolean;
  children?: (parts: CallControlParts) => ReactNode;
}) {
  const { email } = useAuth();
  const voice = useVoice();
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const here = call !== undefined && voice.callId === call.id;
  const taker = call ? (call.answered_by ?? call.placed_by) : null;
  const mine = taker !== null && taker === email;
  const live = call !== undefined && isLive(call);
  const ringing = call?.state === "ringing";
  const calling = call?.state === "calling";
  const connected = here && voice.status !== null && voice.status !== "lost";
  const now = useNow(call?.state === "answered");
  const { release } = voice;

  useEffect(() => {
    if (here && !live) release();
  }, [here, live, release]);

  const run = (f: () => Promise<unknown>) => async () => {
    setBusy(true);
    setError(null);
    try {
      await f();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
      void queryClient.invalidateQueries({ queryKey: ["calls"] });
      void queryClient.invalidateQueries({ queryKey: ["incidents"] });
    }
  };

  let status = "";
  if (call && ringing) status = "Ringing";
  else if (call && mine && live) {
    status = calling
      ? `Calling ${call.number}…`
      : here && voice.status
        ? `${STATUS_TEXT[voice.status]} ${elapsed(call.answered_at, now)}`
        : "Yours, with no audio in this browser.";
  } else if (call && live && taker) {
    status = `${calling ? "Called back" : "Answered"} by ${taker}${
      call.state === "answered" ? ` · ${elapsed(call.answered_at, now)}` : ""
    }`;
  }

  const controlling = mine && live;

  const hint = disabled
    ? ""
    : callback
      ? `Calls back ${callback.number}`
      : dial
        ? `Calls ${dial.number}`
        : "";
  const text = status || hint;
  const buttons = (
    <Stack
      direction="row"
      spacing={1}
      useFlexGap
      sx={{ alignItems: "center", flexWrap: "wrap" }}
      aria-label="Call controls"
    >
      {ringing && call ? (
        <Button
          variant="contained"
          color="success"
          startIcon={<CallIcon />}
          disabled={busy || disabled}
          onClick={run(() => voice.answer(call.id))}
          sx={SLOT}
        >
          Answer
        </Button>
      ) : callback || !dial ? (
        <Button
          variant="contained"
          startIcon={<PhoneCallbackIcon />}
          disabled={busy || disabled || live || !callback}
          onClick={run(() =>
            callback ? voice.callBack(callback.id) : Promise.resolve(),
          )}
          sx={SLOT}
        >
          Call back
        </Button>
      ) : (
        <Button
          variant="contained"
          startIcon={<CallIcon />}
          disabled={busy || disabled || live}
          onClick={run(() => voice.call(dial.incidentId, dial.number))}
          sx={SLOT}
        >
          Call
        </Button>
      )}
      {controlling && !connected && call ? (
        <Button
          variant="outlined"
          startIcon={<CallIcon />}
          disabled={busy}
          onClick={run(() => voice.answer(call.id))}
          sx={SLOT}
        >
          Reconnect
        </Button>
      ) : (
        <Button
          variant="outlined"
          startIcon={voice.muted && connected ? <MicOffIcon /> : <MicIcon />}
          disabled={!controlling || !connected}
          onClick={voice.toggleMute}
          sx={SLOT}
        >
          {voice.muted && connected ? "Unmute" : "Mute"}
        </Button>
      )}
      <Button
        variant="contained"
        color="error"
        startIcon={<CallEndIcon />}
        disabled={busy || !controlling}
        onClick={run(
          here
            ? voice.hangUp
            : () => (call ? hangUpCall(call.id) : Promise.resolve()),
        )}
        sx={SLOT}
      >
        Hang up
      </Button>
    </Stack>
  );
  const alert = error && (
    <Alert severity="error" onClose={() => setError(null)}>
      {error}
    </Alert>
  );

  if (children) return children({ buttons, status, hint, error: alert });

  return (
    <Stack spacing={1}>
      {buttons}
      <Box sx={{ minHeight: 20 }}>
        <Typography
          variant="body2"
          color={controlling ? "textPrimary" : "textSecondary"}
          aria-live="polite"
        >
          {text}
        </Typography>
      </Box>
      {alert}
    </Stack>
  );
}

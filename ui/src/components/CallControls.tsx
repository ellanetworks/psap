import { useEffect, useState } from "react";
import { Alert, Button, Stack, Typography } from "@mui/material";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import CallIcon from "@mui/icons-material/Call";
import PhoneCallbackIcon from "@mui/icons-material/PhoneCallback";
import CallEndIcon from "@mui/icons-material/CallEnd";
import MicIcon from "@mui/icons-material/Mic";
import MicOffIcon from "@mui/icons-material/MicOff";
import { useAuth } from "@/contexts/AuthContext";
import { errorMessage } from "@/contexts/SnackbarContext";
import { useVoice, type VoiceStatus } from "@/contexts/VoiceContext";
import { hangUpCall, isLive, type Call } from "@/queries/calls";

const STATUS_TEXT: Record<VoiceStatus, string> = {
  connecting: "Connecting the audio…",
  connected: "Connected",
  lost: "The audio connection was lost.",
};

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

export default function CallControls({ call }: { call: Call }) {
  const { email } = useAuth();
  const voice = useVoice();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const here = voice.callId === call.id;
  const taker = call.answered_by ?? call.placed_by;
  const mine = taker === email;
  const live = isLive(call);
  const calling = call.state === "calling";
  const now = useNow(call.state === "answered");
  const { release } = voice;

  useEffect(() => {
    if (here && !live) release();
  }, [here, live, release]);

  const run = (f: () => Promise<void>) => async () => {
    setBusy(true);
    setError(null);
    try {
      await f();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  let content = null;

  if (call.state === "ringing") {
    content = (
      <Button
        variant="contained"
        color="success"
        startIcon={<CallIcon />}
        disabled={busy}
        onClick={run(() => voice.answer(call.id))}
      >
        Answer
      </Button>
    );
  } else if ((call.state === "answered" || calling) && mine) {
    const connected = here && voice.status !== null && voice.status !== "lost";
    content = (
      <>
        <Typography variant="body2" aria-live="polite">
          {calling && here
            ? `Calling ${call.callback}…`
            : here && voice.status
              ? STATUS_TEXT[voice.status]
              : "Yours, with no audio in this browser."}{" "}
          {elapsed(call.answered_at, now)}
        </Typography>
        {connected ? (
          <Button
            variant="outlined"
            startIcon={voice.muted ? <MicOffIcon /> : <MicIcon />}
            onClick={voice.toggleMute}
          >
            {voice.muted ? "Unmute" : "Mute"}
          </Button>
        ) : (
          <Button
            variant="outlined"
            startIcon={<CallIcon />}
            disabled={busy}
            onClick={run(() => voice.answer(call.id))}
          >
            Reconnect
          </Button>
        )}
        <Button
          variant="contained"
          color="error"
          startIcon={<CallEndIcon />}
          disabled={busy}
          onClick={run(
            here
              ? voice.hangUp
              : () =>
                  hangUpCall(call.id).then(() =>
                    queryClient.invalidateQueries({ queryKey: ["calls"] }),
                  ),
          )}
        >
          Hang up
        </Button>
      </>
    );
  } else if (live && taker) {
    content = (
      <Typography variant="body2" color="textSecondary">
        {calling ? "Called back" : "Answered"} by {taker}
        {call.state === "answered" && ` · ${elapsed(call.answered_at, now)}`}
      </Typography>
    );
  } else if (!live && (call.callback.startsWith("+") || taker)) {
    content = (
      <>
        {call.callback.startsWith("+") && (
          <Button
            variant="contained"
            startIcon={<PhoneCallbackIcon />}
            disabled={busy}
            onClick={run(async () => {
              const id = await voice.callBack(call.id);
              void navigate(`/calls/${id}`);
            })}
          >
            Call back
          </Button>
        )}
        {taker && (
          <Typography variant="body2" color="textSecondary">
            {call.direction === "out" ? "Called back" : "Answered"} by{" "}
            {mine ? "you" : taker}
          </Typography>
        )}
      </>
    );
  }

  if (!content && !error) return null;

  return (
    <Stack spacing={1}>
      {content && (
        <Stack
          direction="row"
          spacing={2}
          useFlexGap
          sx={{ alignItems: "center", flexWrap: "wrap" }}
          aria-label="Call controls"
        >
          {content}
        </Stack>
      )}
      {error && (
        <Alert severity="error" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
    </Stack>
  );
}

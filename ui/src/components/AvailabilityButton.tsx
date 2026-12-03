import { useState } from "react";
import { Button } from "@mui/material";
import HeadsetMicIcon from "@mui/icons-material/HeadsetMic";
import HeadsetOffIcon from "@mui/icons-material/HeadsetOff";
import ConfirmDialog from "@/components/ConfirmDialog";
import { useQueue } from "@/contexts/QueueContext";
import { useAvailability } from "@/hooks/useAvailability";

export default function AvailabilityButton() {
  const { enabled, queue } = useQueue();
  const { available, loaded, set, pending } = useAvailability();
  const [confirming, setConfirming] = useState(false);
  if (!enabled) return null;

  const last = available && (queue?.available ?? 0) <= 1;

  return (
    <>
      <Button
        color="inherit"
        variant="outlined"
        size="small"
        disabled={!loaded || pending}
        startIcon={available ? <HeadsetMicIcon /> : <HeadsetOffIcon />}
        aria-label={
          available
            ? "Available: emergencies ring for you. Click to become not available."
            : "Not available: emergencies do not ring for you. Click to become available."
        }
        onClick={() => {
          if (!available) void set(true);
          else if (last) setConfirming(true);
          else void set(false);
        }}
        sx={{ mr: 1, whiteSpace: "nowrap" }}
      >
        {available ? "Available" : "Not available"}
      </Button>
      {confirming && (
        <ConfirmDialog
          title="Become not available?"
          description="You are the only available call taker. Incoming emergencies will ring for nobody."
          confirmLabel="Become not available"
          pendingLabel="Updating…"
          pending={pending}
          onConfirm={() => void set(false).finally(() => setConfirming(false))}
          onClose={() => setConfirming(false)}
        />
      )}
    </>
  );
}

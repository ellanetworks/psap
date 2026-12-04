import { useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
import { useQueue } from "@/contexts/QueueContext";
import { useAvailability } from "@/hooks/useAvailability";

export function useAvailabilityToggle() {
  const { enabled, queue } = useQueue();
  const { available, loaded, set, pending } = useAvailability();
  const [confirming, setConfirming] = useState(false);
  const last = available && (queue?.available ?? 0) <= 1;

  const toggle = () => {
    if (!available) set(true);
    else if (last) setConfirming(true);
    else set(false);
  };

  const dialog = confirming && (
    <ConfirmDialog
      title="Become not available?"
      description="You are the only available call taker. Incoming emergencies will ring for nobody."
      confirmLabel="Become not available"
      pendingLabel="Updating…"
      pending={pending}
      onConfirm={() => set(false, () => setConfirming(false))}
      onClose={() => setConfirming(false)}
    />
  );

  return { enabled, available, ready: loaded && !pending, toggle, dialog };
}

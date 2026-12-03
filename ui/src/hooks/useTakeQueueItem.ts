import { useCallback } from "react";
import { useNavigate } from "react-router-dom";
import { errorMessage, useSnackbar } from "@/contexts/SnackbarContext";
import { useVoice } from "@/contexts/VoiceContext";
import { incidentPath } from "@/queries/incidents";
import type { QueueItem } from "@/queries/queue";

export function useTakeQueueItem() {
  const voice = useVoice();
  const navigate = useNavigate();
  const { showSnackbar } = useSnackbar();
  const onCall = voice.callId !== null;

  const take = useCallback(
    async (item: QueueItem) => {
      if (item.kind === "call" && item.call_id !== null && !onCall) {
        try {
          await voice.answer(item.call_id);
        } catch (err) {
          showSnackbar(`Could not answer: ${errorMessage(err)}`, "error");
          return;
        }
      }
      void navigate(incidentPath(item.incident_id));
    },
    [voice, onCall, navigate, showSnackbar],
  );

  const label = (item: QueueItem) =>
    item.kind === "call" && !onCall ? "Answer" : "Open";

  return { take, label };
}

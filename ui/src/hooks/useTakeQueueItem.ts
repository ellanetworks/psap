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

  return useCallback(
    async (item: QueueItem) => {
      if (item.kind === "call" && item.call_id !== null) {
        try {
          await voice.answer(item.call_id);
        } catch (err) {
          showSnackbar(`Could not answer: ${errorMessage(err)}`, "error");
          return;
        }
      }
      void navigate(incidentPath(item.incident_id));
    },
    [voice, navigate, showSnackbar],
  );
}

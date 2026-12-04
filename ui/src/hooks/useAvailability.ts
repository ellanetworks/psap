import { useCallback } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { errorMessage, useSnackbar } from "@/contexts/SnackbarContext";
import { getMyUser, updateMyAvailability } from "@/queries/users";

export const meKey = ["users", "me"];

export function useAvailability() {
  const client = useQueryClient();
  const { showSnackbar } = useSnackbar();
  const me = useQuery({ queryKey: meKey, queryFn: getMyUser });
  const update = useMutation({
    mutationFn: updateMyAvailability,
    onSuccess: (u) => {
      client.setQueryData(meKey, u);
      void client.invalidateQueries({ queryKey: ["call-takers"] });
    },
    onError: (err) =>
      showSnackbar(
        `Could not change your availability: ${errorMessage(err)}`,
        "error",
      ),
  });
  const { mutate } = update;
  const set = useCallback(
    (available: boolean, onSettled?: () => void) =>
      mutate(available, { onSettled }),
    [mutate],
  );
  return {
    available: me.data?.available ?? false,
    loaded: me.isSuccess,
    set,
    pending: update.isPending,
  };
}

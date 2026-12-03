import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getMyUser, updateMyAvailability } from "@/queries/users";

export const meKey = ["users", "me"];

export function useAvailability() {
  const client = useQueryClient();
  const me = useQuery({ queryKey: meKey, queryFn: getMyUser });
  const update = useMutation({
    mutationFn: updateMyAvailability,
    onSuccess: (u) => {
      client.setQueryData(meKey, u);
      void client.invalidateQueries({ queryKey: ["call-takers"] });
    },
  });
  return {
    available: me.data?.available ?? true,
    loaded: me.isSuccess,
    set: update.mutateAsync,
    pending: update.isPending,
  };
}

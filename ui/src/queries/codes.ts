import { useQuery } from "@tanstack/react-query";
import { getIncidentCodes } from "@/queries/incidents";

export const useIncidentCodes = () =>
  useQuery({
    queryKey: ["codes"],
    queryFn: getIncidentCodes,
    staleTime: Infinity,
  });

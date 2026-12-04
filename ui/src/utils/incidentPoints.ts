import type { Incident } from "@/queries/incidents";
import { centroid } from "@/utils/shapes";

export type PointKind = "emergency" | "caller";

export interface IncidentPoint {
  id: string;
  kind: PointKind;
  latitude: number;
  longitude: number;
}

export function incidentPoint(i: Incident): IncidentPoint | null {
  const emergency = i.location?.shape && centroid(i.location.shape);
  if (emergency)
    return {
      id: i.id,
      kind: "emergency",
      latitude: emergency.latitude,
      longitude: emergency.longitude,
    };
  const caller = i.caller_location;
  const at = caller?.location.shape && centroid(caller.location.shape);
  if (caller && at)
    return {
      id: i.id,
      kind: "caller",
      latitude: at.latitude,
      longitude: at.longitude,
    };
  return null;
}

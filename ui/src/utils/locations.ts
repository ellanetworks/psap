import type { Shape } from "@/queries/calls";
import { formatCivic } from "@/utils/civic";
import { centroid } from "@/utils/shapes";

export function summarizeLocation(l: {
  shape?: Shape | null;
  civic?: { name: string; value: string }[];
}) {
  const civic = l.civic ?? [];
  if (civic.length > 0) {
    const v = Object.fromEntries(civic.map((e) => [e.name, e.value]));
    const street = [v.HNO, v.RD].filter(Boolean).join(" ");
    const short = [street || v.NAM || v.LMK, v.A3].filter(Boolean).join(", ");
    return short || formatCivic(civic);
  }
  const c = l.shape && centroid(l.shape);
  if (!c) return "";
  const at = `${c.latitude.toFixed(5)}, ${c.longitude.toFixed(5)}`;
  return l.shape?.radius ? `${at} ±${Math.round(l.shape.radius)} m` : at;
}

export function locationKind(l: {
  shape?: Shape | null;
  civic?: { name: string; value: string }[];
}) {
  const civic = (l.civic?.length ?? 0) > 0;
  if (l.shape && civic) return "Position and address";
  if (l.shape) return "Position";
  if (civic) return "Address";
  return "Reference";
}

const SHORT_METHODS: Record<string, string> = {
  GPS: "GPS",
  "A-GPS": "assisted GPS",
  Manual: "on file",
  DHCP: "from the access network",
  Triangulation: "triangulated",
  Cell: "cell antenna",
  "802.11": "Wi-Fi access point",
};

export function locationTitle(l: {
  shape?: Shape | null;
  civic?: { name: string; value: string }[];
  method?: string;
}) {
  const kind = locationKind(l);
  if (!l.method) return kind;
  return `${kind} · ${SHORT_METHODS[l.method] ?? l.method}`;
}

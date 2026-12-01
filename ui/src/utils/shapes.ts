import type { Position, Shape } from "@/queries/calls";

const EARTH_RADIUS = 6371008.8;

const toRad = (d: number) => (d * Math.PI) / 180;
const toDeg = (r: number) => (r * 180) / Math.PI;

export function offset(
  p: Position,
  bearing: number,
  distance: number,
): [number, number] {
  const lat = toRad(p.latitude);
  const lon = toRad(p.longitude);
  const b = toRad(bearing);
  const d = distance / EARTH_RADIUS;
  const lat2 = Math.asin(
    Math.sin(lat) * Math.cos(d) + Math.cos(lat) * Math.sin(d) * Math.cos(b),
  );
  const lon2 =
    lon +
    Math.atan2(
      Math.sin(b) * Math.sin(d) * Math.cos(lat),
      Math.cos(d) - Math.sin(lat) * Math.sin(lat2),
    );
  return [toDeg(lat2), toDeg(lon2)];
}

function ellipse(
  c: Position,
  major: number,
  minor: number,
  orientation: number,
): [number, number][] {
  const out: [number, number][] = [];
  for (let i = 0; i < 72; i++) {
    const t = (i * 2 * Math.PI) / 72;
    const x = major * Math.cos(t);
    const y = minor * Math.sin(t);
    out.push(
      offset(c, orientation + toDeg(Math.atan2(y, x)), Math.hypot(x, y)),
    );
  }
  return out;
}

function arcBand(
  c: Position,
  inner: number,
  outer: number,
  start: number,
  opening: number,
): [number, number][] {
  const steps = Math.max(2, Math.ceil(opening / 5));
  const outerArc: [number, number][] = [];
  const innerArc: [number, number][] = [];
  for (let i = 0; i <= steps; i++) {
    const b = start + (opening * i) / steps;
    outerArc.push(offset(c, b, outer));
    innerArc.unshift(offset(c, b, inner));
  }
  return [...outerArc, ...innerArc];
}

export type Outline =
  | { kind: "point"; at: [number, number] }
  | { kind: "circle"; at: [number, number]; radius: number }
  | { kind: "polygon"; points: [number, number][] };

export function outline(s: Shape): Outline | null {
  const c = s.positions[0];
  if (!c) return null;
  const at: [number, number] = [c.latitude, c.longitude];
  switch (s.type) {
    case "Point":
      return { kind: "point", at };
    case "Circle":
    case "Sphere":
      return { kind: "circle", at, radius: s.radius ?? 0 };
    case "Ellipse":
    case "Ellipsoid":
      return {
        kind: "polygon",
        points: ellipse(
          c,
          s.semi_major_axis ?? 0,
          s.semi_minor_axis ?? 0,
          s.orientation ?? 0,
        ),
      };
    case "ArcBand":
      return {
        kind: "polygon",
        points: arcBand(
          c,
          s.inner_radius ?? 0,
          s.outer_radius ?? 0,
          s.start_angle ?? 0,
          s.opening_angle ?? 360,
        ),
      };
    case "Polygon":
    case "Prism":
      return {
        kind: "polygon",
        points: s.positions.map((p) => [p.latitude, p.longitude]),
      };
  }
}

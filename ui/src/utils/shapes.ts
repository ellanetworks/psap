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
        points: corners(s.positions).map((p) => [p.latitude, p.longitude]),
      };
  }
}

const closed = (ps: Position[]) =>
  ps.length > 1 &&
  ps[0].latitude === ps[ps.length - 1].latitude &&
  ps[0].longitude === ps[ps.length - 1].longitude;

export const corners = (ps: Position[]) => (closed(ps) ? ps.slice(0, -1) : ps);

function polygonCentroid(ps: Position[]): Position {
  const pts = corners(ps);
  const lat0 = toRad(pts[0].latitude);
  const xy = pts.map((p) => [
    (p.longitude - pts[0].longitude) * Math.cos(lat0),
    p.latitude - pts[0].latitude,
  ]);
  let area = 0;
  let cx = 0;
  let cy = 0;
  for (let i = 0; i < xy.length; i++) {
    const [x1, y1] = xy[i];
    const [x2, y2] = xy[(i + 1) % xy.length];
    const cross = x1 * y2 - x2 * y1;
    area += cross;
    cx += (x1 + x2) * cross;
    cy += (y1 + y2) * cross;
  }
  if (area === 0) {
    const n = pts.length;
    return {
      latitude: pts.reduce((a, p) => a + p.latitude, 0) / n,
      longitude: pts.reduce((a, p) => a + p.longitude, 0) / n,
    };
  }
  return {
    latitude: pts[0].latitude + cy / (3 * area),
    longitude: pts[0].longitude + cx / (3 * area) / Math.cos(lat0),
  };
}

export function centroid(s: Shape): Position | undefined {
  const c = s.positions[0];
  if (!c) return undefined;
  switch (s.type) {
    case "Polygon":
    case "Prism":
      return polygonCentroid(s.positions);
    case "ArcBand": {
      const r = s.inner_radius ?? 0;
      const R = s.outer_radius ?? 0;
      const o = toRad(s.opening_angle ?? 360);
      if (o === 0 || R + r === 0) return c;
      const d =
        (4 * Math.sin(o / 2) * (R * R + R * r + r * r)) / (3 * o * (R + r));
      const [latitude, longitude] = offset(
        c,
        (s.start_angle ?? 0) + toDeg(o) / 2,
        d,
      );
      return { latitude, longitude };
    }
    default:
      return c;
  }
}

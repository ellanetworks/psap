import { describe, expect, it } from "vitest";
import { centroid, offset, outline } from "@/utils/shapes";

describe("shapes", () => {
  it("moves 1 km north by about 0.009 degrees", () => {
    const [lat, lon] = offset({ latitude: 0, longitude: 0 }, 0, 1000);
    expect(lat).toBeCloseTo(0.008993, 5);
    expect(lon).toBeCloseTo(0, 9);
  });

  it("draws an arc band between its radii", () => {
    const o = outline({
      type: "ArcBand",
      positions: [{ latitude: 0, longitude: 0 }],
      inner_radius: 1000,
      outer_radius: 2000,
      start_angle: 0,
      opening_angle: 90,
    });
    expect(o?.kind).toBe("polygon");
    if (o?.kind !== "polygon") return;
    expect(o.points[0][0]).toBeCloseTo(0.017986, 5);
    expect(o.points[o.points.length - 1][0]).toBeCloseTo(0.008993, 5);
  });

  it("keeps a circle a circle", () => {
    expect(
      outline({
        type: "Circle",
        positions: [{ latitude: 1, longitude: 2 }],
        radius: 50,
      }),
    ).toEqual({ kind: "circle", at: [1, 2], radius: 50 });
  });

  it("finds the centroid of an arc band away from its site", () => {
    const c = centroid({
      type: "ArcBand",
      positions: [{ latitude: 0, longitude: 0 }],
      inner_radius: 1000,
      outer_radius: 2000,
      start_angle: 0,
      opening_angle: 0.0001,
    });
    expect(c?.latitude).toBeCloseTo(
      offset({ latitude: 0, longitude: 0 }, 0, 1555.6)[0],
      4,
    );
  });

  it("finds the centroid of a closed square", () => {
    const c = centroid({
      type: "Polygon",
      positions: [
        { latitude: 0, longitude: 0 },
        { latitude: 0, longitude: 0.002 },
        { latitude: 0.002, longitude: 0.002 },
        { latitude: 0.002, longitude: 0 },
        { latitude: 0, longitude: 0 },
      ],
    });
    expect(c?.latitude).toBeCloseTo(0.001, 6);
    expect(c?.longitude).toBeCloseTo(0.001, 6);
  });
});

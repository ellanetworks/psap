import { describe, expect, it } from "vitest";
import { offset, outline } from "@/utils/shapes";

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
});

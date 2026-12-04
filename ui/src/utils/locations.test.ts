import { describe, expect, it } from "vitest";
import {
  locationKind,
  locationTitle,
  summarizeLocation,
} from "@/utils/locations";

describe("summarizeLocation", () => {
  it("prefers a short address", () => {
    expect(
      summarizeLocation({
        civic: [
          { name: "HNO", value: "12" },
          { name: "RD", value: "Main St" },
          { name: "A3", value: "Ottawa" },
          { name: "country", value: "CA" },
        ],
      }),
    ).toBe("12 Main St, Ottawa");
    expect(
      summarizeLocation({ civic: [{ name: "LMK", value: "City Hall" }] }),
    ).toBe("City Hall");
  });

  it("falls back to coordinates and accuracy", () => {
    expect(
      summarizeLocation({
        shape: {
          type: "Circle",
          positions: [{ latitude: 45.4, longitude: -75.7 }],
          radius: 50,
        },
      }),
    ).toBe("45.40000, -75.70000 ±50 m");
    expect(summarizeLocation({})).toBe("");
  });
});

describe("locationKind", () => {
  it("names what a location holds", () => {
    const shape = {
      type: "Point" as const,
      positions: [{ latitude: 1, longitude: 1 }],
    };
    const civic = [{ name: "RD", value: "Main" }];
    expect(locationKind({ shape, civic })).toBe("Position and address");
    expect(locationKind({ shape })).toBe("Position");
    expect(locationKind({ civic })).toBe("Address");
    expect(locationKind({})).toBe("Reference");
  });
});

describe("locationTitle", () => {
  it("names a location by what it holds and how it was found", () => {
    expect(
      locationTitle({
        shape: { type: "Point", positions: [{ latitude: 1, longitude: 1 }] },
        method: "Cell",
      }),
    ).toBe("Position · cell antenna");
    expect(
      locationTitle({
        civic: [{ name: "RD", value: "Main" }],
        method: "Manual",
      }),
    ).toBe("Address · on file");
    expect(locationTitle({ civic: [{ name: "RD", value: "Main" }] })).toBe(
      "Address",
    );
  });
});

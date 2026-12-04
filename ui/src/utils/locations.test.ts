import { describe, expect, it } from "vitest";
import { summarizeLocation } from "@/utils/locations";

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

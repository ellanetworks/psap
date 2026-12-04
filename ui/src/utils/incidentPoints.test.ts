import { describe, expect, it } from "vitest";
import { incident } from "@/test/fixtures";
import { incidentPoint } from "@/utils/incidentPoints";

const caller = {
  source: "aml" as const,
  id: 1,
  at: "2026-12-01T10:00:00Z",
  location: {
    shape: {
      type: "Circle" as const,
      positions: [{ latitude: 45.4, longitude: -75.7 }],
      radius: 8,
    },
  },
};

describe("incidentPoint", () => {
  it("prefers the emergency location to the caller's", () => {
    expect(
      incidentPoint({
        ...incident,
        caller_location: caller,
        location: {
          shape: {
            type: "Point",
            positions: [{ latitude: 45.5, longitude: -75.6 }],
          },
          civic: [],
          method: "Manual",
          verified: false,
          source: { kind: "manual" },
          set_by: "a@example.com",
          set_at: "2026-12-01T10:01:00Z",
        },
      }),
    ).toEqual({
      id: incident.id,
      kind: "emergency",
      latitude: 45.5,
      longitude: -75.6,
    });
  });

  it("falls back to the caller location, and skips an incident without coordinates", () => {
    expect(incidentPoint({ ...incident, caller_location: caller })).toEqual({
      id: incident.id,
      kind: "caller",
      latitude: 45.4,
      longitude: -75.7,
    });
    expect(
      incidentPoint({
        ...incident,
        location: {
          shape: null,
          civic: [{ name: "RD", value: "Main St" }],
          method: "Manual",
          verified: false,
          source: { kind: "manual" },
          set_by: "a@example.com",
          set_at: "2026-12-01T10:01:00Z",
        },
      }),
    ).toBeNull();
  });
});

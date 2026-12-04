import { describe, expect, it } from "vitest";
import { formatClock, formatElapsed } from "@/utils/dates";

describe("formatClock", () => {
  it("leaves out today's date", () => {
    const now = new Date(2026, 11, 3, 20, 0);
    expect(formatClock(new Date(2026, 11, 3, 19, 8).toISOString(), now)).toBe(
      "19:08",
    );
    expect(formatClock(new Date(2026, 11, 2, 9, 5).toISOString(), now)).toBe(
      "2026-12-02 09:05",
    );
  });
});

describe("formatElapsed", () => {
  it("reads as a duration, not a time of day", () => {
    expect(formatElapsed(0)).toBe("0 s");
    expect(formatElapsed(45)).toBe("45 s");
    expect(formatElapsed(754)).toBe("12 min 34 s");
    expect(formatElapsed(3725)).toBe("1 h 02 min");
    expect(formatElapsed(-5)).toBe("0 s");
  });
});

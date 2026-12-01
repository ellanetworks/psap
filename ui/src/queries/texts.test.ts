import { describe, expect, it } from "vitest";
import { textSize } from "@/queries/texts";

describe("textSize", () => {
  it("counts GSM 7-bit septets and parts", () => {
    expect(textSize("")).toEqual({ encoding: "GSM 7-bit", units: 0, parts: 1 });
    expect(textSize("a".repeat(160))).toMatchObject({ units: 160, parts: 1 });
    expect(textSize("a".repeat(161))).toMatchObject({ parts: 2 });
    expect(textSize("€")).toMatchObject({ encoding: "GSM 7-bit", units: 2 });
  });

  it("switches to UCS-2", () => {
    expect(textSize("ж".repeat(70))).toEqual({
      encoding: "UCS-2",
      units: 70,
      parts: 1,
    });
    expect(textSize("ж".repeat(71))).toMatchObject({ parts: 2 });
    expect(textSize("😀")).toMatchObject({ units: 2 });
  });
});

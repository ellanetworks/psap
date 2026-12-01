import { describe, expect, it } from "vitest";
import { formatCivic } from "@/utils/civic";

describe("formatCivic", () => {
  it("writes the address in postal order", () => {
    expect(
      formatCivic([
        { name: "country", value: "CA" },
        { name: "A1", value: "ON" },
        { name: "A3", value: "Ottawa" },
        { name: "HNO", value: "111" },
        { name: "RD", value: "Wellington" },
        { name: "STS", value: "St" },
        { name: "FLR", value: "3" },
      ]),
    ).toBe("Floor 3, 111 Wellington St, Ottawa, ON, CA");
  });
});

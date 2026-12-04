import { describe, expect, it } from "vitest";
import {
  civicDetails,
  civicFromForm,
  formatCivic,
  formFromCivic,
} from "@/utils/civic";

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

  it("puts the house number on the most specific road", () => {
    expect(
      formatCivic([
        { name: "RD", value: "Alice" },
        { name: "STS", value: "Parade" },
        { name: "PRD", value: "W" },
        { name: "RDSEC", value: "Section 2" },
        { name: "HNO", value: "7" },
        { name: "HNS", value: "1/2" },
      ]),
    ).toBe("7 1/2 Section 2, W Alice Parade");
  });

  it("lists what the summary leaves out", () => {
    expect(
      civicDetails([
        { name: "RD", value: "Main" },
        { name: "LMK", value: "City Hall" },
        { name: "urn:example:Other", value: "1" },
      ]),
    ).toBe("Landmark: City Hall · urn:example:Other: 1");
  });
});

describe("formFromCivic", () => {
  it("round trips through the address form, keeping other elements", () => {
    const civic = [
      { name: "STS", value: "St" },
      { name: "HNO", value: "12" },
      { name: "RD", value: "Main" },
      { name: "A3", value: "Ottawa" },
    ];
    const { form, extra } = formFromCivic(civic);
    expect(form.HNO).toBe("12");
    expect(form.country).toBe("");
    expect(extra).toEqual([{ name: "STS", value: "St" }]);
    expect(civicFromForm({ ...form, UNIT: " 4 " }, extra)).toEqual([
      { name: "STS", value: "St" },
      { name: "HNO", value: "12" },
      { name: "RD", value: "Main" },
      { name: "UNIT", value: "4" },
      { name: "A3", value: "Ottawa" },
    ]);
  });
});

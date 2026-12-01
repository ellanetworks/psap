import { describe, expect, it } from "vitest";
import {
  printable,
  splitList,
  validAddress,
  validName,
  validNumbers,
} from "@/utils/lists";

describe("lists", () => {
  it("splits on commas, spaces and new lines", () => {
    expect(splitList(" 911, 999\n112  ")).toEqual(["911", "999", "112"]);
    expect(splitList("")).toEqual([]);
  });

  it("validates names", () => {
    expect(validName("psap-a")).toBe(true);
    expect(validName("PSAP")).toBe(false);
    expect(validName("-a")).toBe(false);
    expect(validName("a".repeat(64))).toBe(false);
  });

  it("validates numbers", () => {
    expect(validNumbers(["911", "112"])).toBe(true);
    expect(validNumbers(["91a"])).toBe(false);
    expect(validNumbers(["911", "911"])).toBe(false);
  });

  it("validates addresses", () => {
    expect(validAddress("10.0.0.1:2775")).toBe(true);
    expect(validAddress("[2001:db8::1]:2775")).toBe(true);
    expect(validAddress("smsc")).toBe(false);
    expect(validAddress("smsc:0")).toBe(false);
    expect(validAddress("smsc:65536")).toBe(false);
  });

  it("checks printable ASCII", () => {
    expect(printable("tcc 1")).toBe(true);
    expect(printable("tc\tc")).toBe(false);
  });
});

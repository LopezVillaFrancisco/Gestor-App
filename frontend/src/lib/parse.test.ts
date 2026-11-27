import { describe, expect, it } from "vitest";
import { normalizeAmount, parseAmount } from "./parse";

describe("normalizeAmount", () => {
  it.each([
    ["150.000", "150000"],
    ["1.500.000,50", "1500000.50"],
    ["1500,5", "1500.5"],
    ["12.5", "12.5"],
    ["13,38", "13.38"],
    ["1,234.5", "1234.5"],
    ["$ 20.620", "20620"],
    ["500", "500"],
  ])("%s → %s", (input, out) => {
    expect(normalizeAmount(input)).toBe(out);
  });

  it("parseAmount devuelve null si no es un número", () => {
    expect(parseAmount("abc")).toBeNull();
    expect(parseAmount("1.2.3")).toBeNull();
    expect(parseAmount("2.500")).toBe(2500);
  });
});

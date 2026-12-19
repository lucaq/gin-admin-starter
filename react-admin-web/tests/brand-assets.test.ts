import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { isStockBrandAsset, resolveBrandAsset } from "@/styles/brandAssets";

describe("palette stock branding", () => {
  for (const kind of ["logo", "favicon"] as const) {
    it(`uses palette variants for original ${kind} artwork only`, () => {
      const read = (name: string) =>
        readFileSync(
          new URL(`../public/brand/${name}.svg`, import.meta.url),
          "utf8",
        );
      const original = read(kind);
      expect(isStockBrandAsset(kind, original)).toBe(true);
      expect(read(`${kind}-green`)).toBe(original);
      expect(read(`${kind}-blue`)).toBe(
        original.replace("#12b961", "#53a8ff").replace("#04733a", "#337ecc"),
      );
      expect(resolveBrandAsset(kind, `/brand/${kind}.svg`, "blue", true)).toBe(
        `/brand/${kind}-blue.svg`,
      );
      expect(resolveBrandAsset(kind, `/brand/${kind}.svg`, "green", true)).toBe(
        `/brand/${kind}-green.svg`,
      );
      const replaced = original.replace("M18 44", "M19 44");
      expect(isStockBrandAsset(kind, replaced)).toBe(false);
      expect(resolveBrandAsset(kind, `/brand/${kind}.svg`, "blue", false)).toBe(
        `/brand/${kind}.svg`,
      );
      expect(
        resolveBrandAsset(
          kind,
          "https://example.com/custom.svg",
          "green",
          true,
        ),
      ).toBe("https://example.com/custom.svg");
    });
  }
});

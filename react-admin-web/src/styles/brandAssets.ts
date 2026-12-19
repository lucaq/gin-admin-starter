import { useEffect, useState } from "react";
import { usePalette, type PaletteName } from "@/styles/palette";

export type BrandAsset = "logo" | "favicon";

const originalArtwork = {
  logo: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-label="Gin Admin Starter">
  <defs><linearGradient id="a" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse"><stop stop-color="#12b961"/><stop offset="1" stop-color="#04733a"/></linearGradient></defs>
  <rect width="64" height="64" rx="15" fill="url(#a)"/>
  <path d="M18 44 31.8 17 46 44h-8l-2.7-6H28l3.5-7.2h.6L28 22.5 17.5 44H18Z" fill="#fff"/>
</svg>`,
  favicon: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
  <defs><linearGradient id="a" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse"><stop stop-color="#12b961"/><stop offset="1" stop-color="#04733a"/></linearGradient></defs>
  <rect width="64" height="64" rx="15" fill="url(#a)"/>
  <path d="M18 44 31.8 17 46 44h-8l-2.7-6H28l3.5-7.2h.6L28 22.5 17.5 44H18Z" fill="#fff"/>
</svg>`,
};
function normalizeSvg(text: string) {
  return text.trim().replace(/>\s+</g, "><");
}
export function isStockBrandAsset(kind: BrandAsset, text: string) {
  return normalizeSvg(text) === normalizeSvg(originalArtwork[kind]);
}
export function resolveBrandAsset(
  kind: BrandAsset,
  configured: string,
  palette: PaletteName,
  stock: boolean,
) {
  return configured === `/brand/${kind}.svg` && stock
    ? `/brand/${kind}-${palette}.svg`
    : configured;
}

const checks = new Map<BrandAsset, Promise<boolean>>();
function detectStock(kind: BrandAsset, configured: string) {
  // Never fetch configured custom/remote brand URLs for identification.
  if (configured !== `/brand/${kind}.svg` || typeof window === "undefined") {
    return Promise.resolve(false);
  }
  const cached = checks.get(kind);
  if (cached) return cached;
  const check = fetch(configured, {
    credentials: "same-origin",
    redirect: "error",
  })
    .then(
      async (response) =>
        response.ok && isStockBrandAsset(kind, await response.text()),
    )
    .catch(() => false);
  checks.set(kind, check);
  return check;
}

export function useThemedBrandAsset(kind: BrandAsset, configured: string) {
  const palette = usePalette();
  const [matched, setMatched] = useState<{
    configured: string;
    stock: boolean;
  } | null>(null);
  useEffect(() => {
    let active = true;
    void detectStock(kind, configured).then((stock) => {
      if (active) setMatched({ configured, stock });
    });
    return () => {
      active = false;
    };
  }, [kind, configured]);
  return resolveBrandAsset(
    kind,
    configured,
    palette,
    matched?.configured === configured && matched.stock,
  );
}

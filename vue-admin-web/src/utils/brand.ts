import type { Palette } from '@/utils/palette'

export type BrandAsset = 'logo' | 'favicon'

const stockSvg = {
  logo: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-label="Gin Admin Starter">
  <defs>
    <linearGradient id="a" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse">
      <stop stop-color="#53a8ff"/>
      <stop offset="1" stop-color="#337ecc"/>
    </linearGradient>
  </defs>
  <rect width="64" height="64" rx="15" fill="url(#a)"/>
  <path d="M18 44 31.8 17 46 44h-8l-2.7-6H28l3.5-7.2h.6L28 22.5 17.5 44H18Z" fill="#fff"/>
</svg>`,
  favicon: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
  <defs>
    <linearGradient id="a" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse">
      <stop stop-color="#53a8ff"/>
      <stop offset="1" stop-color="#337ecc"/>
    </linearGradient>
  </defs>
  <rect width="64" height="64" rx="15" fill="url(#a)"/>
  <path d="M18 44 31.8 17 46 44h-8l-2.7-6H28l3.5-7.2h.6L28 22.5 17.5 44H18Z" fill="#fff"/>
</svg>`,
}

const normalizeSvg = (value: string) => value.trim().replace(/>\s+</g, '><')

export function brandAssetUrl(
  kind: BrandAsset,
  configured: string,
  palette: Palette,
  isStock: boolean,
) {
  return configured === `/brand/${kind}.svg` && isStock
    ? `/brand/${kind}-${palette}.svg`
    : configured
}

export async function checkStockBrand(
  kind: BrandAsset,
  configured: string,
  request: typeof fetch = fetch,
): Promise<boolean> {
  if (configured !== `/brand/${kind}.svg`) return false
  try {
    const response = await request(configured, {
      credentials: 'same-origin',
      redirect: 'error',
      cache: 'no-cache',
    })
    return response.ok && normalizeSvg(await response.text()) === normalizeSvg(stockSvg[kind])
  } catch {
    return false
  }
}

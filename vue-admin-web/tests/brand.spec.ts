/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { describe, expect, it, vi } from 'vitest'
import { brandAssetUrl, checkStockBrand, type BrandAsset } from '@/utils/brand'

const mockResponse = (body: string) =>
  vi.fn(async () => ({ ok: true, text: async () => body }) as Response)

describe('themed stock branding', () => {
  for (const kind of ['logo', 'favicon'] as BrandAsset[]) {
    it('recognizes the bundled default ' + kind + ' and picks the selected variant', async () => {
      const original = readFileSync('public/brand/' + kind + '.svg', 'utf8')
      const request = mockResponse(original)
      const path = '/brand/' + kind + '.svg'
      expect(await checkStockBrand(kind, path, request)).toBe(true)
      expect(request).toHaveBeenCalledWith(path, expect.objectContaining({ redirect: 'error' }))
      expect(brandAssetUrl(kind, path, 'green', true)).toBe('/brand/' + kind + '-green.svg')
      expect(brandAssetUrl(kind, path, 'blue', true)).toBe('/brand/' + kind + '-blue.svg')
      const green = readFileSync('public/brand/' + kind + '-green.svg', 'utf8')
      expect(green).toBe(original.replace('#53a8ff', '#12b961').replace('#337ecc', '#04733a'))
    })

    it('preserves custom configured URLs, including a replaced default asset, and fetch failure', async () => {
      const path = '/brand/' + kind + '.svg'
      const request = mockResponse('<svg><circle /></svg>')
      expect(await checkStockBrand(kind, '/custom/company.svg', request)).toBe(false)
      expect(request).not.toHaveBeenCalled()
      expect(await checkStockBrand(kind, path, request)).toBe(false)
      expect(brandAssetUrl(kind, path, 'green', false)).toBe(path)
      expect(brandAssetUrl(kind, '/custom/company.svg', 'green', true)).toBe('/custom/company.svg')
      const badRequest = vi.fn(async () => {
        throw Error('unavailable')
      })
      expect(await checkStockBrand(kind, path, badRequest)).toBe(false)
    })
  }
})

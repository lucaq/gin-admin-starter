import { appConfig, buildPageTitle, storageKey } from '@/config/app'

describe('application brand config', () => {
  it('provides complete brand values', () => {
    expect(appConfig.name).not.toBe('')
    expect(appConfig.shortName).not.toBe('')
    expect(appConfig.mark).not.toBe('')
    expect(appConfig.logo).toMatch(/^\//)
  })

  it('builds page titles from the configured product name', () => {
    expect(buildPageTitle()).toBe(appConfig.name)
    expect(buildPageTitle('工作台')).toBe(`工作台 - ${appConfig.name}`)
  })

  it('isolates browser storage by project prefix', () => {
    expect(storageKey('session', 3)).toBe(`${appConfig.storagePrefix}:session:v3`)
  })
})

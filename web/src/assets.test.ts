import { describe, expect, it } from 'vitest'
import { ASSET_CATEGORIES, WARRANTY_EXPIRING_DAYS, warrantyChip } from './assets'

describe('assets helpers', () => {
  it('lists every category from the API contract and the 30-day expiring window', () => {
    expect(ASSET_CATEGORIES).toEqual(['electronics', 'appliance', 'furniture', 'garden', 'vehicle', 'hobby', 'other'])
    expect(WARRANTY_EXPIRING_DAYS).toBe(30)
  })

  it('wordings the warranty chip per status with the theme colour', () => {
    // Active: neutral chip with the end date; 2029 is another year, so the year shows.
    expect(warrantyChip({ warrantyStatus: 'active', warrantyUntil: '2029-12-20' }, new Date(2026, 10, 29)))
      .toEqual({ text: 'gwarancja do 20 gru 2029', color: undefined })
    // Expiring: warning chip, no year when the date is in the current year.
    expect(warrantyChip({ warrantyStatus: 'expiring', warrantyUntil: '2026-12-05' }, new Date(2026, 10, 29)))
      .toEqual({ text: 'kończy się 5 gru', color: 'warning' })
    // Expired: error chip without the date.
    expect(warrantyChip({ warrantyStatus: 'expired', warrantyUntil: '2026-01-01' }, new Date(2026, 10, 29)))
      .toEqual({ text: 'po gwarancji', color: 'error' })
    // Without a warranty there is no chip at all.
    expect(warrantyChip({ warrantyStatus: 'none', warrantyUntil: null })).toEqual({ text: '', color: undefined })
  })
})

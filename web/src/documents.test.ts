import { afterEach, describe, expect, it, vi } from 'vitest'
import { DOCUMENT_CATEGORIES, EXPIRING_DAYS, formatSize, saveDownload, validityChip, validityOf } from './documents'

describe('validityOf', () => {
  const now = new Date(2026, 10, 29) // 2026-11-29

  it('has no validity without a date', () => {
    expect(validityOf({ validUntil: null }, now)).toBeNull()
  })

  it('marks dates after the window as ok', () => {
    expect(validityOf({ validUntil: '2027-01-01' }, now)).toBe('ok')
  })

  it('marks the reminder window (30 days) as soon', () => {
    const limit = new Date(2026, 10, 29 + EXPIRING_DAYS)
    const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
    expect(validityOf({ validUntil: iso(limit) }, now)).toBe('soon')
    expect(validityOf({ validUntil: iso(new Date(2026, 11, 5)) }, now)).toBe('soon')
  })

  it('marks past dates as expired', () => {
    expect(validityOf({ validUntil: '2026-11-28' }, now)).toBe('expired')
  })
})

describe('formatSize', () => {
  it('formats bytes and multiples, as the locale writes them', () => {
    expect(formatSize(500)).toBe('500 B')
    expect(formatSize(1024 * 10)).toMatch(/10 kB/)
    expect(formatSize(1024 * 1024 * 2.5)).toMatch(/2,5 MB|2.5 MB/)
  })
})

describe('saveDownload', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('clicks a blob link carrying the filename, then frees the URL', () => {
    // jsdom does not implement blob URLs, so the whole pair is stubbed.
    const url = 'blob:x'
    const createObjectURL = vi.fn(() => url)
    const revokeObjectURL = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, configurable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, configurable: true })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const blob = new Blob(['pdf'])
    saveDownload({ blob, filename: 'polisa.pdf' })
    // saveDownload removes the anchor after clicking it; the spy saw it just before that.
    const a = click.mock.instances[0] as unknown as HTMLAnchorElement
    expect(a.download).toBe('polisa.pdf')
    expect(a.href).toBe(url)
    expect(createObjectURL).toHaveBeenCalledWith(blob)
    expect(click).toHaveBeenCalledOnce()
    expect(revokeObjectURL).toHaveBeenCalledWith(url)
  })
})

describe('validityChip', () => {
  const now = new Date(2026, 10, 29)

  it('stays empty without a date and colours each window', () => {
    expect(validityChip({ validUntil: null }, now)).toEqual({ text: '', color: undefined })
    expect(validityChip({ validUntil: '2026-11-01' }, now).color).toBe('error')
    expect(validityChip({ validUntil: '2026-12-10' }, now).color).toBe('warning')
    expect(validityChip({ validUntil: '2027-06-01' }, now).color).toBeUndefined()
  })

  it('builds the text with the prefix and the short date', () => {
    const chip = validityChip({ validUntil: '2026-12-10' }, now)
    expect(chip.text.length).toBeGreaterThan(0)
    expect(chip.text).toContain('10') // dzień z krótkiej daty (reszta zależy od słownika i Intl)
  })
})

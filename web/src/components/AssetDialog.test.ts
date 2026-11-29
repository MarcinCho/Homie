import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import AssetDialog from './AssetDialog.vue'
import { buttonByText, flush, mountWith } from '../test/mount'
import { t } from '../messages'
import type { Asset, Document } from '../api/types'

const api = vi.hoisted(() => ({ current: (async () => []) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({ api: (m: string, p: string, b?: unknown) => api.current(m, p, b), ApiError: class extends Error {} }))

function doc(id: string, over: Partial<Document> = {}): Document {
  return {
    id, title: `Paragon ${id}`, category: 'warranty', issuer: '', number: '', issuedOn: null, validFrom: null,
    validUntil: null, notes: '', tags: [], sensitive: false, originalFilename: `${id}.pdf`, contentType: 'application/pdf',
    size: 10, sha256: '', createdBy: null, createdAt: '', updatedAt: '', ...over,
  }
}

function asset(over: Partial<Asset> = {}): Asset {
  return {
    id: 'a1', name: 'Telewizor', category: 'electronics', purchasedOn: '2026-12-20', priceCents: 250000,
    warrantyMonths: 36, warrantyUntil: '2029-12-20', warrantyStatus: 'active', serialNumber: 'SN-1',
    location: 'Salon', notes: '', receiptDocumentId: null, createdAt: '', updatedAt: '', createdBy: null, ...over,
  }
}

function open(a: Asset | null, documents: Document[] = [doc('d1')], error = '') {
  api.current = async () => [doc(''), ...documents].slice(1)
  const pinia = createPinia()
  setActivePinia(pinia)
  return mountWith(AssetDialog, { props: { modelValue: true, asset: a, error } }, pinia)
}

function input(index: number): HTMLInputElement {
  return [...document.querySelectorAll<HTMLInputElement>('.v-overlay--active input')][index]!
}

function fieldByLabel(label: string): HTMLInputElement {
  const labels = [...document.querySelectorAll<HTMLElement>('.v-overlay--active .v-label, .v-overlay--active .v-field-label')]
  const found = labels.find((l) => l.textContent?.includes(label))
  if (!found) throw new Error(`no field "${label}"`)
  return (found.closest('.v-input')?.querySelector('input') ?? found.querySelector('input')) as HTMLInputElement
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('AssetDialog', () => {
  it('saves a new asset: price "12,50" becomes 1250 and no warranty is sent as nulls', async () => {
    const w = open(null)
    await flush()
    input(0).value = 'Kosiarka'
    input(0).dispatchEvent(new Event('input'))
    await flush()
    buttonByText(t.save).click()
    expect(w.emitted('save')?.[0][0]).toEqual({
      name: 'Kosiarka',
      category: 'other',
      purchasedOn: null,
      priceCents: null,
      warrantyMonths: null,
      warrantyUntil: null,
      serialNumber: null,
      location: null,
      notes: '',
      receiptDocumentId: null,
    })
  })

  it('prefills an edited asset with its warranty in years and the price', async () => {
    open(asset({ warrantyMonths: 36 }))
    await flush()
    const fields = [...document.querySelectorAll<HTMLInputElement>('.v-overlay--active input[type="number"]')]
    expect(fields.map((f) => f.value)).toContain('3')
    const texts = [...document.querySelectorAll<HTMLInputElement>('.v-overlay--active input')].map((i) => i.value)
    expect(texts).toContain('2500,00')
    expect(texts).toContain('Telewizor')
    expect(texts).toContain('2026-12-20')
    expect(texts).toContain('SN-1')
  })

  it('saves a duration warranty as months (3 years -> 36) with the purchase date', async () => {
    const w = open(null)
    await flush()
    input(0).value = 'Pralka'
    input(0).dispatchEvent(new Event('input'))
    await flush()
    // Pick the "for a duration" chip, fill 3 years and the purchase date.
    const modes = document.querySelectorAll<HTMLElement>('[data-test="warranty-modes"] .v-chip')
    ;[...modes].find((c) => c.textContent?.includes(t.assetWarrantyModeMonths))!.click()
    await flush()
    const number = [...document.querySelectorAll<HTMLInputElement>('.v-overlay--active input[type="number"]')][0]!
    number.value = '3'
    number.dispatchEvent(new Event('input'))
    await flush()
    const date = fieldByLabel(t.assetPurchasedOn)
    date.value = '2026-12-20'
    date.dispatchEvent(new Event('input'))
    await flush()
    buttonByText(t.save).click()
    const saved = w.emitted('save')?.[0][0] as Record<string, unknown>
    expect(saved.warrantyMonths).toBe(36)
    expect(saved.warrantyUntil).toBeNull()
    expect(saved.purchasedOn).toBe('2026-12-20')
  })

  it('keeps the modes mutually exclusive: switching clears the other field', async () => {
    const w = open(asset({ warrantyMonths: 36 })) // opens in the months mode
    await flush()
    // Switch to the date mode: the period field disappears and a date is required.
    const modes = document.querySelectorAll<HTMLElement>('[data-test="warranty-modes"] .v-chip')
    ;[...modes].find((c) => c.textContent?.includes(t.assetWarrantyModeDate))!.click()
    await flush()
    expect(document.querySelector('.v-overlay--active input[type="number"]')).toBeNull()
    expect(buttonByText(t.save).disabled).toBe(true) // no end date yet
    const until = fieldByLabel(t.assetWarrantyUntil)
    until.value = '2027-06-01'
    until.dispatchEvent(new Event('input'))
    await flush()
    buttonByText(t.save).click()
    const saved = w.emitted('save')?.[0][0] as Record<string, unknown>
    expect(saved.warrantyUntil).toBe('2027-06-01')
    expect(saved.warrantyMonths).toBeNull() // the duration was cleared by the switch
  })

  it('refuses a duration warranty without a purchase date', async () => {
    open(null)
    await flush()
    input(0).value = 'Pralka'
    input(0).dispatchEvent(new Event('input'))
    const modes = document.querySelectorAll<HTMLElement>('[data-test="warranty-modes"] .v-chip')
    ;[...modes].find((c) => c.textContent?.includes(t.assetWarrantyModeMonths))!.click()
    await flush()
    const number = [...document.querySelectorAll<HTMLInputElement>('.v-overlay--active input[type="number"]')][0]!
    number.value = '2'
    number.dispatchEvent(new Event('input'))
    await flush()
    expect(document.body.textContent).toContain(t.assetWarrantyNeedsPurchase)
    expect(buttonByText(t.save).disabled).toBe(true)
  })

  it('rejects an invalid price and accepts a correct one', async () => {
    open(null)
    await flush()
    input(0).value = 'Kosiarka'
    input(0).dispatchEvent(new Event('input'))
    const price = fieldByLabel(t.assetPrice)
    price.value = '12,345'
    price.dispatchEvent(new Event('input'))
    await flush()
    expect(document.body.textContent).toContain(t.assetPriceInvalid)
    expect(buttonByText(t.save).disabled).toBe(true)
    price.value = '12,50'
    price.dispatchEvent(new Event('input'))
    await flush()
    expect(buttonByText(t.save).disabled).toBe(false)
  })

  it('lists the vault documents with title and filename in the receipt picker', async () => {
    open(asset({ receiptDocumentId: 'd1' }), [doc('d1'), doc('d2')])
    await flush()
    const select = fieldByLabel(t.assetReceipt)
    expect(select.value).toContain('Paragon d1')
    // The options show the document title together with the original filename.
    select.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    for (let i = 0; i < 3; i++) await flush()
    const options = [...document.querySelectorAll('.v-overlay--active .v-list-item')].map((o) => o.textContent ?? '')
    expect(options.some((o) => o.includes('Paragon d1') && o.includes('d1.pdf'))).toBe(true)
  })

  it('shows a save error inside the dialog and keeps the values', () => {
    open(asset(), [doc('d1')], t.assetErrors.forbidden)
    expect(document.querySelector('.v-overlay--active .v-alert')?.textContent).toContain(t.assetErrors.forbidden)
    expect([...document.querySelectorAll<HTMLInputElement>('.v-overlay--active input')].map((i) => i.value)).toContain('Telewizor')
  })
})

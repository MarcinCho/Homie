import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent } from 'vue'
import AssetsView from './AssetsView.vue'
import { fakeApi, flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
import { t } from '../messages'
import { useNotice } from '../stores/notice'
import type { Asset, Document } from '../api/types'

const api = vi.hoisted(() => ({ current: (async () => ({ items: [] })) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => api.current(m, p, b),
  upload: vi.fn(async () => ({})),
  downloadFile: vi.fn(async () => ({ blob: new Blob(), filename: 'x' })),
  ApiError: class extends Error {
    constructor(public status: number, public code: string, message: string, public retryAfter?: number) {
      super(message)
    }
  },
}))

const Stub = defineComponent({ render: () => null })

const receipt = { id: 'd1', title: 'Paragon TV', originalFilename: 'paragon.pdf' } as Document

function asset(id: string, over: Partial<Asset> = {}): Asset {
  return {
    id, name: `Sprzęt ${id}`, category: 'electronics', purchasedOn: '2026-01-20', priceCents: null,
    warrantyMonths: null, warrantyUntil: null, warrantyStatus: 'none', serialNumber: null, location: null,
    notes: '', receiptDocumentId: null, createdAt: '', updatedAt: '', createdBy: null, ...over,
  }
}

const items = [
  asset('a1', { name: 'Telewizor', warrantyUntil: '2029-12-20', warrantyStatus: 'active', priceCents: 250000, location: 'Salon' }),
  asset('a2', { name: 'Kosiarka', category: 'garden', warrantyUntil: '2026-12-05', warrantyStatus: 'expiring' }),
  asset('a3', { name: 'Rowerek', category: 'hobby', warrantyUntil: '2020-01-01', warrantyStatus: 'expired', receiptDocumentId: 'd1' }),
  asset('a4', { name: 'Półka', category: 'furniture', notes: 'Ikea Billy' }),
]

function routesFor(list: Asset[] = items) {
  return fakeApi({
    'GET /assets': () => ({ items: list }),
    'POST /assets': (b) => ({ ...(b as object), id: 'new', warrantyStatus: 'active', createdAt: '', updatedAt: '', createdBy: null }),
    'PATCH /assets/a4': (b) => ({ ...asset('a4'), ...(b as object) }),
    'DELETE /assets/a4': () => ({}),
  })
}

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountAssets(f: ReturnType<typeof fakeApi> = routesFor()) {
  api.current = f.fn
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/assets', name: 'assets', component: AssetsView },
      { path: '/documents/:id', name: 'document', component: Stub },
    ],
  })
  await router.push('/assets')
  await router.isReady()
  const w = mountWith(AssetsView, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return { w, calls: f.calls, notice: useNotice(pinia) }
}

describe('AssetsView', () => {
  it('renders rows with name, category label, warranty chip, price and room', async () => {
    const { w } = await mountAssets()
    const rows = w.findAll('.note-row')
    expect(rows.map((r) => r.find('.note-row__label').text())).toEqual([
      t.assetCategories.electronics, t.assetCategories.garden, t.assetCategories.hobby, t.assetCategories.furniture,
    ])
    const text = document.body.textContent ?? ''
    expect(text).toContain('Telewizor')
    expect(text).toContain('gwarancja do 20 gru 2029') // active: neutral, future year shows
    expect(text).toContain('kończy się') // expiring
    expect(text).toContain('po gwarancji') // expired
    expect(text).toContain('2500,00')
    expect(text).toContain('Salon')
    expect(text).toContain('Ikea Billy')
  })

  it('shows the warranty chips with the theme colours per status', async () => {
    const { w } = await mountAssets()
    const rows = w.findAll('.note-row')
    // active: a plain chip without a status colour
    expect(rows[0].find('.v-chip').classes().some((c) => c.startsWith('bg-'))).toBe(false)
    // expiring: warning, expired: error, none: no chip at all
    expect(rows[1].find('.v-chip.bg-warning').exists()).toBe(true)
    expect(rows[2].find('.v-chip.bg-error').exists()).toBe(true)
    expect(rows[3].findAll('.v-chip')).toHaveLength(0)
  })

  it('links the receipt to the vault document', async () => {
    await mountAssets()
    const link = document.querySelector<HTMLAnchorElement>('a.asset-receipt')!
    expect(link.getAttribute('href')).toBe('/documents/d1')
    expect(link.getAttribute('title')).toBe(t.assetReceipt)
  })

  it('shows an empty state with an invitation to add', async () => {
    await mountAssets(routesFor([]))
    expect(document.body.textContent).toContain(t.noAssets)
    expect(document.body.textContent).toContain(t.noAssetsHint)
  })

  it('asks the server with the filters: q, category and the 30-day window', async () => {
    const f = routesFor()
    await mountAssets(f)
    const q = [...document.querySelectorAll<HTMLInputElement>('.asset-filters input')].find((i) => i.type !== 'checkbox')!
    q.value = 'telewizor'
    q.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    expect(f.calls.some((c) => c.path === '/assets?q=telewizor')).toBe(true)

    const toggle = document.querySelector<HTMLInputElement>('.asset-filters input[type="checkbox"]')!
    toggle.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(f.calls.some((c) => c.path.includes('warranty_expiring_within=30'))).toBe(true)
  })

  it('filters by category from the select', async () => {
    const f = routesFor()
    await mountAssets(f)
    const input = document.querySelector<HTMLInputElement>('.asset-category input')!
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    for (let i = 0; i < 3; i++) await flush()
    const option = [...document.querySelectorAll('.v-overlay--active .v-list-item')].find((o) => o.textContent?.includes(t.assetCategories.vehicle))
    expect(option).toBeTruthy()
    ;(option as HTMLElement).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(f.calls.some((c) => c.path === '/assets?category=vehicle')).toBe(true)
  })

  it('shows "no matches" with an active filter', async () => {
    const f = fakeApi({
      'GET /assets': () => ({ items: [asset('a1')] }),
      'GET /assets?q=nic': () => ({ items: [] }),
    })
    api.current = f.fn
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/assets', name: 'assets', component: AssetsView }] })
    await router.push('/assets')
    await router.isReady()
    mountWith(AssetsView, { global: { plugins: [router] } }, pinia)
    for (let i = 0; i < 4; i++) await flush()
    const q = [...document.querySelectorAll<HTMLInputElement>('.asset-filters input')].find((i) => i.type !== 'checkbox')!
    q.value = 'nic'
    q.dispatchEvent(new Event('input', { bubbles: true }))
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.noAssetsFound)
    expect(document.body.textContent).not.toContain(t.noAssetsHint)
  })

  it('shows a translated error when the list fails', async () => {
    api.current = async () => { throw new ApiError(500, 'internal', 'boom') }
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/assets', name: 'assets', component: AssetsView }] })
    await router.push('/assets')
    await router.isReady()
    mountWith(AssetsView, { global: { plugins: [router] } }, pinia)
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.errors.internal)
  })

  it('saves an edited asset through the dialog and reloads the list', async () => {
    const { calls, notice } = await mountAssets()
    // open the dialog on the last row (Półka)
    const rows = [...document.querySelectorAll<HTMLElement>('.asset-body')]
    rows[3].click()
    for (let i = 0; i < 3; i++) await flush()
    expect(document.querySelector('.v-overlay--active')?.textContent).toContain(t.editAsset)
    // save through the dialog: the name field is prefilled
    const name = [...document.querySelectorAll<HTMLInputElement>('.v-overlay--active input')][0]!
    name.value = 'Fotel'
    name.dispatchEvent(new Event('input'))
    const save = [...document.querySelectorAll<HTMLButtonElement>('.v-overlay--active button')].find((b) => b.textContent?.trim() === t.save)!
    save.click()
    for (let i = 0; i < 5; i++) await flush()
    const patch = calls.find((c) => c.method === 'PATCH')
    expect(patch?.path).toBe('/assets/a4')
    expect(patch?.body).toMatchObject({ name: 'Fotel' })
    expect(document.querySelector('.v-overlay--active')).toBeNull()
    expect(notice.text).toContain('Fotel')
  })

  it('shows a 403 on a sensitive receipt inside the dialog and saves nothing', async () => {
    const f = fakeApi({
      'GET /assets': () => ({ items: [asset('a1', { receiptDocumentId: 'd1' })] }),
      'PATCH /assets/a1': () => { throw new ApiError(403, 'forbidden', 'sensitive receipt') },
    })
    api.current = f.fn
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/assets', name: 'assets', component: AssetsView }, { path: '/documents/:id', name: 'document', component: Stub }] })
    await router.push('/assets')
    await router.isReady()
    const w = mountWith(AssetsView, { global: { plugins: [router] } }, pinia)
    for (let i = 0; i < 4; i++) await flush()
    ;[...document.querySelectorAll<HTMLElement>('.asset-body')][0].click()
    for (let i = 0; i < 3; i++) await flush()
    const save = [...document.querySelectorAll<HTMLButtonElement>('.v-overlay--active button')].find((b) => b.textContent?.trim() === t.save)!
    save.click()
    for (let i = 0; i < 5; i++) await flush()
    expect(f.calls.filter((c) => c.method === 'PATCH')).toHaveLength(1)
    expect(document.querySelector('.v-overlay--active .v-alert')?.textContent).toContain(t.assetErrors.forbidden)
    // the dialog stays open with the values, so the user can fix the receipt
    expect(document.querySelector('.v-overlay--active')?.textContent).toContain(t.editAsset)
    expect(w.text()).toContain('Sprzęt a1')
  })
})

import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent } from 'vue'
import DocumentsView from './DocumentsView.vue'
import { fakeApi, flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
import { t } from '../messages'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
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

const doc = {
  id: 'd1',
  title: 'Polisa mieszkaniowa',
  category: 'insurance',
  issuer: 'PZU',
  number: 'PL-001',
  issuedOn: null,
  validFrom: null,
  validUntil: '2027-01-31',
  notes: '',
  tags: ['dom'],
  sensitive: false,
  originalFilename: 'polisa.pdf',
  contentType: 'application/pdf',
  size: 12345,
  sha256: 'ab',
  createdBy: null,
  createdAt: '2026-11-01T12:00:00Z',
  updatedAt: '2026-11-01T12:00:00Z',
}

function routesFor(items: unknown, usage: { filesBytes: number; quotaBytes: number | null } = { filesBytes: 0, quotaBytes: null }) {
  return fakeApi({ 'GET /documents': () => items, 'GET /household/usage': () => usage })
}

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountDocuments(f: ReturnType<typeof fakeApi>, path = '/documents') {
  api.current = f.fn
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/documents', name: 'documents', component: DocumentsView },
      { path: '/documents/new', name: 'document-new', component: Stub },
      { path: '/documents/:id', name: 'document', component: Stub },
    ],
  })
  await router.push(path)
  await router.isReady()
  const w = mountWith(DocumentsView, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return w
}

describe('DocumentsView', () => {
  it('renders rows with title, category label, validity and tags', async () => {
    await mountDocuments(routesFor([doc]))
    const row = document.querySelector('.note-row')!
    expect(row.textContent).toContain('Polisa mieszkaniowa')
    expect(row.textContent).toContain(t.documentCategories.insurance)
    // 2027 is a future year: shortDate shows the date with the year.
    expect(row.textContent).toContain('do')
    expect(row.textContent).toContain('2027')
    expect(row.textContent).toContain('dom')
    // The row links to the reading view.
    expect(document.querySelector('a.doc-link')!.getAttribute('href')).toBe('/documents/d1')
  })

  it('shows an empty state with an invitation to add', async () => {
    await mountDocuments(routesFor([]))
    expect(document.body.textContent).toContain(t.noDocuments)
    expect(document.body.textContent).toContain(t.noDocumentsHint)
  })

  it('highlights validity lost within 30 days and after the date', async () => {
    const soon = new Date()
    soon.setDate(soon.getDate() + 10)
    const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
    await mountDocuments(routesFor([
      { ...doc, id: 'd2', title: 'Gwarancja', validUntil: iso(soon) },
      { ...doc, id: 'd3', title: 'Po terminie', validUntil: '2020-01-01' },
      { ...doc, id: 'd4', title: 'Bez terminu', validUntil: null },
    ]))
    const rows = [...document.querySelectorAll('a.doc-link')]
    expect(rows).toHaveLength(3)
    // Chips carry the theme colors: warning for the 30-day window, error for expired dates,
    // and no color chip for a validity far away or absent.
    const soonRow = document.querySelector('a[href="/documents/d2"]')!
    expect(soonRow.querySelector('.v-chip.text-warning, .v-chip.bg-warning')).toBeTruthy()
    const lateRow = document.querySelector('a[href="/documents/d3"]')!
    expect(lateRow.querySelector('.v-chip.text-error, .v-chip.bg-error')).toBeTruthy()
    expect(lateRow.textContent).toContain(t.documentExpired)
  })

  it('shows the sensitive badge for the admin', async () => {
    await mountDocuments(routesFor([{ ...doc, sensitive: true }]))
    expect(document.body.textContent).toContain(t.documentSensitiveBadge)
  })

  it('asks the server with the filters: q, category and the expiring window', async () => {
    const f = routesFor([doc])
    await mountDocuments(f)
    const search = document.querySelector('input[type="text"]') as HTMLInputElement
    // The search field is the first input; type into it.
    const inputs = [...document.querySelectorAll<HTMLInputElement>('.doc-filters input')]
    const q = inputs.find((i) => i.getAttribute('type') !== 'checkbox')!
    q.value = 'polisa'
    q.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    expect(f.calls.some((c) => c.path === '/documents?q=polisa')).toBe(true)
  })

  it('filters by category from the select', async () => {
    const f = routesFor([doc])
    await mountDocuments(f)
    // Open the category select and pick the vehicle category.
    const input = document.querySelector<HTMLInputElement>('.doc-category input')!
    input.click()
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    for (let i = 0; i < 3; i++) await flush()
    const option = [...document.querySelectorAll('.v-overlay--active .v-list-item')].find((o) => o.textContent?.includes(t.documentCategories.vehicle))
    expect(option).toBeTruthy()
    ;(option as HTMLElement).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(f.calls.some((c) => c.path === '/documents?category=vehicle')).toBe(true)
  })

  it('uses expiring_within=30 for the expiring switch', async () => {
    const f = routesFor([doc])
    await mountDocuments(f)
    const toggle = document.querySelector('.doc-filters input[type="checkbox"]') as HTMLInputElement
    toggle.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(f.calls.some((c) => c.path === '/documents?expiring_within=30')).toBe(true)
  })

  it('shows a translated error and keeps the empty message away', async () => {
    api.current = async () => { throw new ApiError(413, 'too_large', 'too big') }
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/documents', name: 'documents', component: DocumentsView },
        { path: '/documents/new', name: 'document-new', component: Stub },
      ],
    })
    await router.push('/documents')
    await router.isReady()
    mountWith(DocumentsView, { global: { plugins: [router] } }, pinia)
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.documentErrors.too_large)
    expect(document.body.textContent).not.toContain(t.noDocuments)
  })

  it('hides the usage bar when the household has no quota', async () => {
    await mountDocuments(routesFor([doc], { filesBytes: 123, quotaBytes: null }))
    expect(document.querySelector('.usage-bar')).toBeNull()
    expect(document.body.textContent).not.toContain(t.vaultUsage)
  })

  it('shows the usage bar with sizes at 60% and no warning colour', async () => {
    await mountDocuments(routesFor([doc], { filesBytes: 600, quotaBytes: 1000 }))
    const bar = document.querySelector('.usage-bar')!
    expect(bar.textContent).toContain(t.vaultUsage)
    expect(bar.textContent).toContain('600 B')
    expect(bar.textContent).toContain('1000 B')
    expect(bar.querySelector('.v-progress-linear.bg-error, .v-progress-linear.text-error')).toBeNull()
  })

  it('turns the usage bar error-red at 100%', async () => {
    await mountDocuments(routesFor([doc], { filesBytes: 1000, quotaBytes: 1000 }))
    const bar = document.querySelector('.usage-bar')!
    expect(bar.querySelector('.v-progress-linear')).toBeTruthy()
    expect(bar.querySelector('.bg-error, .text-error')).toBeTruthy()
  })
})

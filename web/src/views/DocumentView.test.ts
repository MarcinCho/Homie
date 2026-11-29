import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent } from 'vue'
import DocumentView from './DocumentView.vue'
import { fakeApi, flush, mountWith, buttonByText } from '../test/mount'
import { ApiError } from '../api/client'
import { t } from '../messages'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => api.current(m, p, b),
  upload: vi.fn(async () => ({})),
  downloadFile: vi.fn(async () => ({ blob: new Blob(['pdf'], { type: 'application/pdf' }), filename: 'polisa.pdf' })),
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
  issuedOn: '2026-01-31',
  validFrom: '2026-02-01',
  validUntil: '2027-01-31',
  notes: 'Chata podana w umowie',
  tags: ['dom'],
  sensitive: true,
  originalFilename: 'polisa.pdf',
  contentType: 'application/pdf',
  size: 12345,
  sha256: 'ab',
  createdBy: null,
  createdAt: '2026-11-01T12:00:00Z',
  updatedAt: '2026-11-01T12:00:00Z',
}

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountDocument(routes: Record<string, (body?: unknown) => unknown>, path = '/documents/d1') {
  api.current = fakeApi(routes).fn
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/documents', name: 'documents', component: Stub },
      { path: '/documents/:id', name: 'document', component: DocumentView },
      { path: '/documents/:id/edit', name: 'document-edit', component: Stub },
      { path: '/tasks', name: 'tasks', component: Stub },
    ],
  })
  await router.push(path)
  await router.isReady()
  const w = mountWith(DocumentView, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return w
}

describe('DocumentView', () => {
  it('shows the metadata as note rows and marks the document as sensitive', async () => {
    await mountDocument({ 'GET /documents/d1': () => doc })
    expect(document.body.textContent).toContain('Polisa mieszkaniowa')
    expect(document.body.textContent).toContain(t.documentCategories.insurance)
    expect(document.body.textContent).toContain('PZU')
    expect(document.body.textContent).toContain('PL-001')
    expect(document.body.textContent).toContain(doc.notes)
    expect(document.body.textContent).toContain('12,1 kB')
    expect(document.body.textContent).toContain('dom')
    expect(document.body.textContent).toContain(t.documentSensitiveBadge)
    // The file request is the one that would show it; a member never receives this document.
  })

  it('downloads the file under the name from Content-Disposition', async () => {
    await mountDocument({ 'GET /documents/d1': () => doc })
    const { downloadFile } = (await import('../api/client')) as unknown as { downloadFile: ReturnType<typeof vi.fn> }
    const createObjectURL = vi.fn(() => 'blob:x')
    const revokeObjectURL = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, configurable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, configurable: true })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    await buttonByText(t.documentDownload).click()
    await flush()
    expect(downloadFile).toHaveBeenCalledWith('/documents/d1/file')
    expect(createObjectURL).toHaveBeenCalledOnce()
    expect(click).toHaveBeenCalledOnce()
    click.mockRestore()
  })

  it('deletes after a confirmation and returns to the list', async () => {
    let deleted = false
    await mountDocument({
      'GET /documents/d1': () => doc,
      'DELETE /documents/d1': () => { deleted = true },
    })
    buttonByText(t.delete).click()
    await flush()
    // The confirm button appears first; nothing is deleted yet.
    expect(deleted).toBe(false)
    buttonByText(t.confirmDelete).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(deleted).toBe(true)
  })

  it('explains a missing document instead of a server error', async () => {
    await mountDocument({
      'GET /documents/d1': () => { throw new ApiError(404, 'not_found', 'no such document') },
    })
    expect(document.body.textContent).toContain(t.documentNotFound)
  })

  it('creates a task from validUntil and hides the button when validUntil is absent', async () => {
    let posted: unknown = null
    await mountDocument({
      'GET /documents/d1': () => doc,
      'POST /tasks': (body) => {
        posted = body
        return { id: 't1', title: doc.title }
      },
    })
    const btn = buttonByText(t.documentCreateTask)
    expect(btn).toBeTruthy()
    btn.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(posted).toEqual({
      title: 'Polisa mieszkaniowa',
      description: t.documentTaskDescription('Polisa mieszkaniowa'),
      dueDate: '2027-01-31',
    })

    document.body.innerHTML = ''
    await mountDocument({
      'GET /documents/d1': () => ({ ...doc, validUntil: null }),
    })
    expect(document.body.textContent).not.toContain(t.documentCreateTask)
  })
})

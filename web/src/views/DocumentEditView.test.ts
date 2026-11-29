import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent } from 'vue'
import DocumentEditView from './DocumentEditView.vue'
import { flush, mountWith, buttonByText } from '../test/mount'
import { t } from '../messages'
import { useSession } from '../stores/session'

const client = vi.hoisted(() => ({
  api: vi.fn(async (_m: string, _p: string, _b?: unknown) => ({})),
  upload: vi.fn(async (_p: string, _f: FormData) => ({})),
  downloadFile: vi.fn(async (_p: string) => ({ blob: new Blob(), filename: 'x' })),
}))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => client.api(m, p, b),
  upload: (p: string, f: FormData) => client.upload(p, f),
  downloadFile: (p: string) => client.downloadFile(p),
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
  validFrom: null,
  validUntil: '2027-01-31',
  notes: 'Chata podana w umowie',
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

afterEach(() => {
  document.body.innerHTML = ''
  vi.clearAllMocks()
})

async function mountEdit(role: 'admin' | 'member', path: string, docToLoad?: unknown) {
  const pinia = createPinia()
  setActivePinia(pinia)
  useSession().$patch({
    me: { user: { id: 'u1', login: 'x', displayName: 'Ola' }, household: { id: 'h1', name: 'Dom' }, role },
    loaded: true,
  } as never)
  if (docToLoad !== undefined) client.api.mockResolvedValue(docToLoad as never)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/documents', name: 'documents', component: Stub },
      { path: '/documents/new', name: 'document-new', component: DocumentEditView },
      { path: '/documents/:id', name: 'document', component: Stub },
      { path: '/documents/:id/edit', name: 'document-edit', component: DocumentEditView },
    ],
  })
  await router.push(path)
  await router.isReady()
  const w = mountWith(DocumentEditView, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return { w, router }
}

function setFile(input: HTMLInputElement, file: File) {
  Object.defineProperty(input, 'files', { value: [file], configurable: true })
  input.dispatchEvent(new Event('change', { bubbles: true }))
}

async function submit() {
  buttonByText(t.save).click()
  for (let i = 0; i < 4; i++) await flush()
}

describe('DocumentEditView', () => {
  it('uploads a new document: file and metadata as multipart form values', async () => {
    client.upload.mockResolvedValue({ ...doc, id: 'd1' })
    const { router } = await mountEdit('admin', '/documents/new')
    const title = document.querySelector('input[type="text"]')! as HTMLInputElement
    title.value = 'Polisa mieszkaniowa'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    const file = new File(['pdf'], 'polisa.pdf', { type: 'application/pdf' })
    setFile(document.querySelector('input[type="file"]')!, file)
    await flush()
    await submit()
    expect(client.upload).toHaveBeenCalledTimes(1)
    const form = client.upload.mock.calls[0][1]
    expect(form.get('file')).toBe(file)
    expect(form.get('title')).toBe('Polisa mieszkaniowa')
    expect(form.get('category')).toBe('other')
    // The checkbox is there for the admin but stays off by default.
    expect(form.get('sensitive')).toBe('false')
    // 201 response navigates to the reading view.
    expect(router.currentRoute.value.name).toBe('document')
  })

  it('marks a document sensitive only for an admin', async () => {
    const { router } = await mountEdit('admin', '/documents/new')
    const title = document.querySelector('input[type="text"]') as HTMLInputElement
    title.value = 'Skrytka'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    const checkbox = document.querySelector('input[type="checkbox"]') as HTMLInputElement
    expect(checkbox).toBeTruthy()
    checkbox.click()
    await flush()
    setFile(document.querySelector('input[type="file"]')!, new File(['x'], 's.pdf', { type: 'application/pdf' }))
    await flush()
    client.upload.mockResolvedValue({ ...doc })
    await submit()
    const form = client.upload.mock.calls[0][1]
    expect(form.get('sensitive')).toBe('true')
    expect(router.currentRoute.value.name).toBe('document')
  })

  it('hides the sensitive checkbox from a member and sends "false"', async () => {
    await mountEdit('member', '/documents/new')
    expect(document.querySelector('input[type="checkbox"]')).toBeNull()
    expect(document.body.textContent).toContain(t.documentSensitiveAdminOnly)
    const title = document.querySelector('input[type="text"]') as HTMLInputElement
    title.value = 'Umowa'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    setFile(document.querySelector('input[type="file"]')!, new File(['x'], 'u.pdf', { type: 'application/pdf' }))
    await flush()
    client.upload.mockResolvedValue({ ...doc })
    await submit()
    const form = client.upload.mock.calls[0][1]
    expect(form.get('sensitive')).toBe('false')
  })

  it('refuses to upload without a file', async () => {
    await mountEdit('admin', '/documents/new')
    const title = document.querySelector('input[type="text"]') as HTMLInputElement
    title.value = 'Polisa'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    await submit()
    expect(client.upload).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain(t.documentFileRequired)
  })

  it('refuses an oversized file without a round trip', async () => {
    await mountEdit('admin', '/documents/new')
    const title = document.querySelector('input[type="text"]') as HTMLInputElement
    title.value = 'Duży plik'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    const big = new File([new ArrayBuffer(1)], 'big.pdf', { type: 'application/pdf' })
    Object.defineProperty(big, 'size', { value: 26 * 1024 * 1024 })
    setFile(document.querySelector('input[type="file"]')!, big)
    await flush()
    await submit()
    expect(client.upload).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain(t.documentErrors.too_large)
  })

  it('translates too_large (413) and unsupported_type (415) from the server', async () => {
    const ApiErrorCtor = (await import('../api/client')).ApiError
    await mountEdit('admin', '/documents/new')
    const title = document.querySelector('input[type="text"]') as HTMLInputElement
    title.value = 'Duży plik'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    setFile(document.querySelector('input[type="file"]')!, new File(['x'], 'a.pdf', { type: 'application/pdf' }))
    await flush()
    client.upload.mockRejectedValue(new ApiErrorCtor(413, 'too_large', 'file too big'))
    await submit()
    expect(document.body.textContent).toContain(t.documentErrors.too_large)
    client.upload.mockRejectedValue(new ApiErrorCtor(415, 'unsupported_type', 'bad type'))
    await submit()
    expect(document.body.textContent).toContain(t.documentErrors.unsupported_type)
  })

  it('patches an existing document without a file, dates clearable', async () => {
    await mountEdit('admin', '/documents/d1/edit', doc)
    expect(client.api).toHaveBeenCalledWith('GET', '/documents/d1', undefined)
    const issued = document.querySelector('input[type="date"]') as HTMLInputElement
    // issuedOn loads from the document (2026-01-31); the member sees no checkbox but admin does.
    expect(issued.value).toBe('2026-01-31')
    expect(document.querySelector('input[type="checkbox"]')).toBeTruthy()
    issued.value = ''
    issued.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    await submit()
    expect(client.api).toHaveBeenCalledWith('PATCH', '/documents/d1', expect.objectContaining({
      title: 'Polisa mieszkaniowa',
      issuedOn: '',
      validFrom: '',
      validUntil: '2027-01-31',
      sensitive: false,
    }))
  })
})

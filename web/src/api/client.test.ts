import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, downloadFile, ApiError, setCsrfToken, setOnUnauthenticated, upload } from './client'

function reply(status: number, body?: unknown, headers: Record<string, string> = {}) {
  return Promise.resolve(new Response(body === undefined ? null : JSON.stringify(body), { status, headers }))
}

afterEach(() => {
  vi.unstubAllGlobals()
  setCsrfToken('')
  setOnUnauthenticated(null)
})

describe('api client', () => {
  it('sends JSON bodies and the CSRF header on writes only', async () => {
    const fetchMock = vi.fn(() => reply(200, { ok: true }))
    vi.stubGlobal('fetch', fetchMock)
    setCsrfToken('tok')
    await api('POST', '/auth/invites', { role: 'member' })
    await api('GET', '/auth/me')
    const [, post] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    const [, get] = fetchMock.mock.calls[1] as unknown as [string, RequestInit]
    expect((post.headers as Record<string, string>)['X-CSRF-Token']).toBe('tok')
    expect((post.headers as Record<string, string>)['Content-Type']).toBe('application/json')
    expect(post.body).toBe('{"role":"member"}')
    expect((get.headers as Record<string, string>)['X-CSRF-Token']).toBeUndefined()
  })

  it('returns undefined for 204', async () => {
    vi.stubGlobal('fetch', vi.fn(() => reply(204)))
    expect(await api('POST', '/auth/logout')).toBeUndefined()
  })

  it('throws ApiError with code, message and Retry-After', async () => {
    vi.stubGlobal('fetch', vi.fn(() => reply(429, { code: 'rate_limited', message: 'slow down' }, { 'Retry-After': '7' })))
    await expect(api('POST', '/auth/login', {})).rejects.toMatchObject({
      status: 429, code: 'rate_limited', message: 'slow down', retryAfter: 7,
    })
  })

  it('wraps non-JSON failures', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('<html>', { status: 502 }))))
    const err = await api('GET', '/auth/me').catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err.status).toBe(502)
  })

  it('normalizes lowercase methods for CSRF and skips HEAD/OPTIONS', async () => {
    const fetchMock = vi.fn(() => reply(204))
    vi.stubGlobal('fetch', fetchMock)
    setCsrfToken('tok')
    await api('post', '/recipes', { a: 1 })
    await api('head', '/recipes')
    const [, post] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    const [, head] = fetchMock.mock.calls[1] as unknown as [string, RequestInit]
    expect(post.method).toBe('POST')
    expect((post.headers as Record<string, string>)['X-CSRF-Token']).toBe('tok')
    expect(head.method).toBe('HEAD')
    expect((head.headers as Record<string, string>)['X-CSRF-Token']).toBeUndefined()
  })

  it('invokes onUnauthenticated for 401 outside auth endpoints', async () => {
    const onUnauth = vi.fn()
    setOnUnauthenticated(onUnauth)
    vi.stubGlobal('fetch', vi.fn(() => reply(401, { code: 'unauthenticated', message: 'no' })))
    await expect(api('GET', '/auth/me')).rejects.toBeInstanceOf(ApiError)
    await expect(api('POST', '/auth/login', {})).rejects.toBeInstanceOf(ApiError)
    expect(onUnauth).not.toHaveBeenCalled()
    await expect(api('GET', '/recipes')).rejects.toBeInstanceOf(ApiError)
    expect(onUnauth).toHaveBeenCalledTimes(1)
  })
})

describe('api client (multipart and files)', () => {
  it('uploads multipart with CSRF but without a JSON content type', async () => {
    const fetchMock = vi.fn(() => reply(201, { id: 'd1' }))
    vi.stubGlobal('fetch', fetchMock)
    setCsrfToken('tok')
    const form = new FormData()
    form.append('title', 'Polisa')
    await upload('/documents', form)
    const [, post] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(post.method).toBe('POST')
    // No Content-Type here: the browser adds the multipart boundary itself.
    expect(post.headers).toEqual({ 'X-CSRF-Token': 'tok' })
    expect(post.body).toBe(form)
  })

  it('reads the UTF-8 filename from Content-Disposition', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('pdf', {
      status: 200,
      headers: { 'Content-Disposition': "attachment; filename*=UTF-8''zg%C5%82oszenie.pdf" },
    }))))
    const d = await downloadFile('/documents/d1/file')
    expect(d.filename).toBe('zgłoszenie.pdf')
    // Structural checks: Blob constructors differ between jsdom, undici and Node
    // depending on the Node version, so instanceof is not version-stable here.
    expect(d.blob.size).toBe(3)
    expect(await d.blob.text()).toBe('pdf')
  })

  it('falls back to the plain filename and to the path', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('x', {
      status: 200,
      headers: { 'Content-Disposition': 'attachment; filename="p.pdf"' },
    }))))
    expect((await downloadFile('/documents/d1/file')).filename).toBe('p.pdf')
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('x', { status: 200 }))))
    expect((await downloadFile('/documents/d1/file')).filename).toBe('file')
  })

  it('reports API errors from a failed download', async () => {
    vi.stubGlobal('fetch', vi.fn(() => reply(415, { code: 'unsupported_type', message: 'no' })))
    await expect(downloadFile('/documents/d1/file')).rejects.toMatchObject({ status: 415, code: 'unsupported_type' })
  })
})

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public retryAfter?: number,
  ) {
    super(message)
  }
}

let csrfToken = ''
let onUnauthenticated: (() => void) | null = null

export function setCsrfToken(token: string) {
  csrfToken = token
}

export function setOnUnauthenticated(cb: (() => void) | null) {
  onUnauthenticated = cb
}

// Shared tail of every call: 401 handling, error decoding, JSON decoding.
async function finish<T>(res: Response, path: string): Promise<T> {
  if (res.status === 401 && path !== '/auth/login' && path !== '/auth/me' && path !== '/auth/status') {
    onUnauthenticated?.()
  }
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new ApiError(
      res.status,
      data.code ?? 'unknown',
      data.message ?? res.statusText,
      Number(res.headers.get('Retry-After')) || undefined,
    )
  }
  return data as T
}

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const m = (method || 'GET').toUpperCase()
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (csrfToken && m !== 'GET' && m !== 'HEAD' && m !== 'OPTIONS') headers['X-CSRF-Token'] = csrfToken
  const res = await fetch('/api/v1' + path, {
    method: m,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: 'same-origin',
  })
  return finish<T>(res, path)
}

// Upload sends multipart/form-data. The browser must set the Content-Type itself (it carries the
// multipart boundary), so no header is set here — only CSRF, like on every other write.
export async function upload<T = void>(path: string, form: FormData): Promise<T> {
  const res = await fetch('/api/v1' + path, {
    method: 'POST',
    headers: csrfToken ? { 'X-CSRF-Token': csrfToken } : {},
    body: form,
    credentials: 'same-origin',
  })
  return finish<T>(res, path)
}

export interface Download {
  blob: Blob
  // Name from the Content-Disposition header, falling back to the last path segment.
  filename: string
}

// downloadFile fetches raw bytes (documents, exports). A failed call still speaks JSON errors,
// so it goes through the same handling as api().
export async function downloadFile(path: string): Promise<Download> {
  const res = await fetch('/api/v1' + path, { method: 'GET', credentials: 'same-origin' })
  if (!res.ok) return finish<Download>(res, path)
  const blob = await res.blob()
  return { blob, filename: filenameFromDisposition(res.headers.get('Content-Disposition'), path) }
}

// "attachment; filename*=UTF-8''zg%C5%82oszenie.pdf" (and the plain filename="x" form).
function filenameFromDisposition(header: string | null, path: string): string {
  if (header) {
    const star = /filename\*=(?:UTF-8|utf-8)''([^;]+)/.exec(header)
    if (star) {
      try {
        return decodeURIComponent(star[1].trim().replace(/^"|"$/g, ''))
      } catch {
        // malformed encoding: fall through to the plain form
      }
    }
    const plain = /filename="?([^";]+)"?/.exec(header)
    if (plain) return plain[1]
  }
  const last = path.split('/').pop() ?? ''
  return last.split('?')[0] || 'file'
}

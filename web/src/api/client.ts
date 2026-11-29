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

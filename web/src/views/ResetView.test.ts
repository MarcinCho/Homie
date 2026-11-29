import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import { VApp } from 'vuetify/components'
import ResetView from './ResetView.vue'
import { buttonByText, fakeApi, flush, mountWith } from '../test/mount'
import { t } from '../messages'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => api.current(m, p, b),
  upload: vi.fn(async () => ({})),
  setCsrfToken: vi.fn(),
  downloadFile: vi.fn(async () => ({ blob: new Blob(), filename: 'x' })),
  ApiError: class extends Error {
    constructor(public status: number, public code: string, message: string, public retryAfter?: number) {
      super(message)
    }
  },
}))

const Stub = defineComponent({ render: () => null })
// Vuetify layout components need a v-app around them.
const Shell = defineComponent({ render: () => h(VApp, () => h(ResetView)) })

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountReset() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/reset/:token', name: 'reset', component: ResetView },
      { path: '/login', name: 'login', component: Stub },
    ],
  })
  await router.push('/reset/tok')
  await router.isReady()
  mountWith(Shell, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return router
}

describe('ResetView', () => {
  it('sets the new password and returns to the login with a notice', async () => {
    const f = fakeApi({ 'POST /auth/reset': () => undefined })
    api.current = f.fn
    const router = await mountReset()
    const input = document.querySelector<HTMLInputElement>('input[type="password"]')!
    input.value = 'another-long-password'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    buttonByText(t.resetSubmit).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.notice).toBe('reset')
    const call = f.calls.find((c) => c.method === 'POST')
    expect(call?.path).toBe('/auth/reset')
    expect(call?.body).toEqual({ token: 'tok', newPassword: 'another-long-password' })
  })

  it('checks the password length in the browser before any round trip', async () => {
    const f = fakeApi({ 'POST /auth/reset': () => undefined })
    api.current = f.fn
    await mountReset()
    const input = document.querySelector<HTMLInputElement>('input[type="password"]')!
    input.value = 'short'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await flush()
    buttonByText(t.resetSubmit).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.passwordTooShort)
    expect(f.calls.some((c) => c.method === 'POST')).toBe(false)
  })
})

import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import { VApp } from 'vuetify/components'
import ForgotView from './ForgotView.vue'
import { buttonByText, fakeApi, flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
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
const Shell = defineComponent({ render: () => h(VApp, () => h(ForgotView)) })

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountForgot() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/forgot', name: 'forgot', component: ForgotView },
      { path: '/login', name: 'login', component: Stub },
    ],
  })
  await router.push('/forgot')
  await router.isReady()
  mountWith(Shell, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
}

async function typeInto(input: HTMLInputElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
}

describe('ForgotView', () => {
  it('always shows the same neutral message after 202', async () => {
    const f = fakeApi({ 'POST /auth/forgot': () => undefined })
    api.current = f.fn
    await mountForgot()
    await typeInto(document.querySelector<HTMLInputElement>('input')!, 'ala@example.com')
    buttonByText(t.forgotSubmit).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.forgotSent)
    expect(document.body.textContent).not.toContain(t.forgotSubmit)
    const call = f.calls.find((c) => c.method === 'POST')
    expect(call?.path).toBe('/auth/forgot')
    expect(call?.body).toEqual({ login: 'ala@example.com' })
  })

  it('explains a server without e-mail delivery', async () => {
    api.current = async () => {
      throw new ApiError(409, 'email_unavailable', 'email delivery is not configured')
    }
    await mountForgot()
    await typeInto(document.querySelector<HTMLInputElement>('input')!, 'ala@example.com')
    buttonByText(t.forgotSubmit).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.errors.email_unavailable)
    expect(document.body.textContent).not.toContain(t.forgotSent)
  })
})

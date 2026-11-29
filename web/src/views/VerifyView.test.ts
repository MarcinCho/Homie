import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import { VApp } from 'vuetify/components'
import VerifyView from './VerifyView.vue'
import { fakeApi, flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
import { t } from '../messages'
import { useNotice } from '../stores/notice'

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
const Shell = defineComponent({ render: () => h(VApp, () => h(VerifyView)) })

const me = {
  user: { id: 'u1', login: 'ala', displayName: 'Ala' },
  household: { id: 'h1', name: 'Dom' },
  role: 'admin',
  csrfToken: 'tok',
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('VerifyView', () => {
  it('verifies the token, loads the profile and lands on the home like after a login', async () => {
    const f = fakeApi({
      'POST /auth/verify': () => me,
      'GET /auth/me': () => me,
    })
    api.current = f.fn
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', name: 'home', component: Stub },
        { path: '/register/:token', name: 'register-verify', component: VerifyView },
        { path: '/register', name: 'register', component: Stub },
      ],
    })
    await router.push('/register/tok')
    await router.isReady()
    mountWith(Shell, { global: { plugins: [router] } }, pinia)
    for (let i = 0; i < 6; i++) await flush()
    expect(router.currentRoute.value.name).toBe('home')
    // The welcome notice was raised for the shell to show.
    expect(useNotice().text).toBe(t.registerVerified)
    const verify = f.calls.find((c) => c.method === 'POST')
    expect(verify?.path).toBe('/auth/verify')
    expect(verify?.body).toEqual({ token: 'tok' })
  })

  it('explains an expired link and points back to registration', async () => {
    api.current = async () => {
      throw new ApiError(410, 'register_token_invalid', 'verification token is invalid or expired')
    }
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', name: 'home', component: Stub },
        { path: '/register/:token', name: 'register-verify', component: VerifyView },
        { path: '/register', name: 'register', component: Stub },
      ],
    })
    await router.push('/register/tok')
    await router.isReady()
    mountWith(Shell, { global: { plugins: [router] } }, pinia)
    for (let i = 0; i < 6; i++) await flush()
    expect(router.currentRoute.value.name).toBe('register-verify')
    expect(document.body.textContent).toContain(t.errors.register_token_invalid)
    const link = [...document.querySelectorAll('a')].find((a) => a.textContent?.includes(t.verifyRegisterAgain))
    expect(link).toBeTruthy()
  })
})

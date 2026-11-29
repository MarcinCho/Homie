import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import { VApp } from 'vuetify/components'
import LoginView from './LoginView.vue'
import { flush, mountWith } from '../test/mount'
import { t } from '../messages'
import { useSession } from '../stores/session'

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
const Shell = defineComponent({ render: () => h(VApp, () => h(LoginView)) })

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountLogin(query = '') {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/login', name: 'login', component: LoginView },
      { path: '/forgot', name: 'forgot', component: Stub },
      { path: '/register', name: 'register', component: Stub },
      { path: '/regulamin', name: 'terms', component: Stub },
      { path: '/prywatnosc', name: 'privacy', component: Stub },
    ],
  })
  await router.push('/login' + query)
  await router.isReady()
  mountWith(Shell, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return pinia
}

function linkTo(name: string): HTMLAnchorElement | undefined {
  return document.querySelector<HTMLAnchorElement>(`a[href*="${name}"]`) ?? undefined
}

describe('LoginView', () => {
  it('offers the password reset and hides the sign-up link while registration is closed', async () => {
    await mountLogin()
    expect(linkTo('forgot')).toBeTruthy()
    expect(linkTo('/register')).toBeUndefined()
    expect(document.body.textContent).toContain(t.forgotPassword)
  })

  it('shows the sign-up link only when the status reports open registration', async () => {
    const pinia = await mountLogin()
    useSession(pinia).registration = 'open'
    await flush()
    const link = linkTo('/register')
    expect(link).toBeTruthy()
    expect(link?.textContent).toContain(t.registerLink)
  })

  it('links the terms and the privacy policy in the footer', async () => {
    await mountLogin()
    expect(linkTo('/regulamin')?.textContent).toContain(t.footerTerms)
    expect(linkTo('/prywatnosc')?.textContent).toContain(t.footerPrivacy)
  })

  it('greets back after a password reset with a notice in the query', async () => {
    await mountLogin('?notice=reset')
    expect(document.body.textContent).toContain(t.resetDone)
  })
})

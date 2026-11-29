import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import { VApp } from 'vuetify/components'
import RegisterView from './RegisterView.vue'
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
const Shell = defineComponent({ render: () => h(VApp, () => h(RegisterView)) })

async function typeInto(input: HTMLInputElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
}

async function mountRegister() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/register', name: 'register', component: RegisterView },
      { path: '/login', name: 'login', component: Stub },
    ],
  })
  await router.push('/register')
  await router.isReady()
  mountWith(Shell, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return router
}

// Fields in template order: household name, display name, login; the password is the password input.
function textFields(): HTMLInputElement[] {
  return [...document.querySelectorAll<HTMLInputElement>('input')].filter((i) => i.type === 'text')
}

async function fill(password = 'long-enough-password') {
  const [household, name, login] = textFields()
  await typeInto(household, 'Dom')
  await typeInto(name, 'Ala')
  await typeInto(login, 'ala')
  await typeInto(document.querySelector<HTMLInputElement>('input[type="password"]')!, password)
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('RegisterView', () => {
  it('sends the form and shows the check-your-email screen', async () => {
    const f = fakeApi({ 'POST /auth/register': () => ({ status: 'verification_sent' }) })
    api.current = f.fn
    await mountRegister()
    await fill()
    buttonByText(t.createAccount).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.checkEmailTitle)
    expect(document.body.textContent).toContain(t.checkEmailText)
    const call = f.calls.find((c) => c.method === 'POST')
    expect(call?.path).toBe('/auth/register')
    expect(call?.body).toEqual({ householdName: 'Dom', displayName: 'Ala', login: 'ala', password: 'long-enough-password' })
  })

  it('explains a closed registration', async () => {
    api.current = async () => {
      throw new ApiError(409, 'registration_closed', 'registration is closed')
    }
    await mountRegister()
    await fill()
    buttonByText(t.createAccount).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.errors.registration_closed)
    expect(document.body.textContent).not.toContain(t.checkEmailTitle)
  })

  it('explains that the server has no e-mail configured', async () => {
    api.current = async () => {
      throw new ApiError(409, 'email_unavailable', 'email delivery is not configured')
    }
    await mountRegister()
    await fill()
    buttonByText(t.createAccount).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.errors.email_unavailable)
  })

  it('checks the password length in the browser before any round trip', async () => {
    const f = fakeApi({ 'POST /auth/register': () => ({ status: 'verification_sent' }) })
    api.current = f.fn
    await mountRegister()
    await fill('too-short')
    buttonByText(t.createAccount).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.passwordTooShort)
    expect(f.calls.some((c) => c.method === 'POST')).toBe(false)
  })
})

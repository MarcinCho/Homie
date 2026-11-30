import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent } from 'vue'
import AccountView from './AccountView.vue'
import { buttonByText, fakeApi, flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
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

const settings = { enabled: false, goal: { kcal: null, protein: null, carbs: null, fat: null } }
const trackingWithFactor = { enabled: true, goal: { kcal: 2000, protein: null, carbs: null, fat: null }, portionFactor: 2 }
const trackingWithoutFactor = { enabled: true, goal: { kcal: 2000, protein: null, carbs: null, fat: null }, portionFactor: null }

afterEach(() => {
  document.body.innerHTML = ''
})

async function typeInto(input: HTMLInputElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flush()
}

async function mountAccount(routes: Record<string, (body?: unknown) => unknown> = {}) {
  const f = fakeApi({ 'GET /me/nutrition': () => settings, ...routes })
  api.current = f.fn
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/account', name: 'account', component: AccountView },
      { path: '/login', name: 'login', component: Stub },
    ],
  })
  await router.push('/account')
  await router.isReady()
  mountWith(AccountView, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return { router, pinia, f }
}

// Password inputs on the page: change-password form first, the delete confirmation field last.
function passwordInputs(): HTMLInputElement[] {
  return [...document.querySelectorAll<HTMLInputElement>('input[type="password"]')]
}

describe('AccountView', () => {
  it('hides the portion field while scaling is off and saves the factor when turned on', async () => {
    const { f } = await mountAccount({
      'GET /me/nutrition': () => trackingWithoutFactor,
      'PUT /me/nutrition': (b) => b,
    })
    // Off by default: no numeric field yet.
    expect(document.querySelector('[data-test="portion-factor"]')).toBeNull()
    document.querySelector<HTMLInputElement>('[data-test="portion-switch"] input')!.click()
    await flush()
    const field = document.querySelector<HTMLInputElement>('[data-test="portion-factor"] input')!
    expect(field).not.toBeNull()
    await typeInto(field, '2')
    buttonByText(t.save).click()
    for (let i = 0; i < 4; i++) await flush()
    const put = f.calls.find((c) => c.method === 'PUT')
    expect(put?.path).toBe('/me/nutrition')
    expect(put?.body).toEqual({ enabled: true, goal: { kcal: 2000, protein: null, carbs: null, fat: null }, portionFactor: 2 })
  })

  it('loads the saved factor into the field and sends null after switching scaling off', async () => {
    const { f } = await mountAccount({
      'GET /me/nutrition': () => trackingWithFactor,
      'PUT /me/nutrition': (b) => b,
    })
    expect(document.querySelector<HTMLInputElement>('[data-test="portion-switch"] input')!.checked).toBe(true)
    const field = document.querySelector<HTMLInputElement>('[data-test="portion-factor"] input')!
    expect(field.value).toBe('2')
    // Switching off hides the field and clears the factor on save.
    document.querySelector<HTMLInputElement>('[data-test="portion-switch"] input')!.click()
    await flush()
    expect(document.querySelector('[data-test="portion-factor"]')).toBeNull()
    buttonByText(t.save).click()
    for (let i = 0; i < 4; i++) await flush()
    const put = f.calls.find((c) => c.method === 'PUT')
    expect(put?.body).toEqual({ enabled: true, goal: { kcal: 2000, protein: null, carbs: null, fat: null }, portionFactor: null })
  })

  it('changes the password and confirms with the saved alert', async () => {
    const { f } = await mountAccount({ 'POST /auth/password': () => undefined })
    const [current, next] = passwordInputs()
    await typeInto(current, 'correct-horse-battery')
    await typeInto(next, 'another-long-password')
    buttonByText(t.changePasswordTitle).click()
    for (let i = 0; i < 4; i++) await flush()
    const call = f.calls.find((c) => c.method === 'POST')
    expect(call?.path).toBe('/auth/password')
    expect(call?.body).toEqual({ currentPassword: 'correct-horse-battery', newPassword: 'another-long-password' })
    expect(document.body.textContent).toContain(t.saved)
  })

  it('explains a wrong current password', async () => {
    await mountAccount({
      'POST /auth/password': () => {
        throw new ApiError(403, 'invalid_credentials', 'current password is invalid')
      },
    })
    const [current, next] = passwordInputs()
    await typeInto(current, 'wrong-password-1')
    await typeInto(next, 'another-long-password')
    buttonByText(t.changePasswordTitle).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.wrongPassword)
  })

  it('deletes the account after a second click and the password, then lands on the login', async () => {
    const { f, router, pinia } = await mountAccount({ 'DELETE /auth/account': () => undefined })
    useSession(pinia).$patch({
      me: { user: { id: 'u1', login: 'ola', displayName: 'Ola' }, household: { id: 'h1', name: 'Dom' }, role: 'member' } as never,
      loaded: true,
    })
    // First click only reveals the confirmation.
    buttonByText(t.deleteAccountTitle).click()
    await flush()
    expect(f.calls.some((c) => c.method === 'DELETE')).toBe(false)
    expect(document.body.textContent).toContain(t.deleteAccountConfirm)
    await typeInto(passwordInputs().at(-1)!, 'correct-horse-battery')
    buttonByText(t.deleteAccountSubmit).click()
    for (let i = 0; i < 4; i++) await flush()
    const call = f.calls.find((c) => c.method === 'DELETE')
    expect(call?.path).toBe('/auth/account')
    expect(call?.body).toEqual({ password: 'correct-horse-battery' })
    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.notice).toBe('deleted')
    expect(useSession(pinia).me).toBeNull()
  })

  it('refuses to delete the last admin', async () => {
    const { router } = await mountAccount({
      'DELETE /auth/account': () => {
        throw new ApiError(409, 'last_admin', 'the household must keep at least one admin')
      },
    })
    buttonByText(t.deleteAccountTitle).click()
    await flush()
    await typeInto(passwordInputs().at(-1)!, 'correct-horse-battery')
    buttonByText(t.deleteAccountSubmit).click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.body.textContent).toContain(t.errors.last_admin)
    expect(router.currentRoute.value.name).toBe('account')
  })
})

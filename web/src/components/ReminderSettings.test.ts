import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import ReminderSettings from './ReminderSettings.vue'
import { flush, mountWith } from '../test/mount'
import { t } from '../messages'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({ api: (m: string, p: string, b?: unknown) => api.current(m, p, b), ApiError: class extends Error {} }))

// A short base64url key ('AQIDBAU' decodes to bytes 1,2,3,4,5) — enough to check the conversion.
const VAPID = 'AQIDBAU'

interface SubJson {
  endpoint: string
  keys: { p256dh: string; auth: string }
}

interface PushStub {
  subscribe: ReturnType<typeof vi.fn>
  getSubscription: ReturnType<typeof vi.fn>
}

function stubPush(options: { subscription?: (SubJson & { unsubscribe?: () => Promise<boolean> }) | null; subscribeReturns?: SubJson } = {}) {
  const sub: SubJson = options.subscribeReturns ?? {
    endpoint: 'https://push.example/abc',
    keys: { p256dh: 'k1', auth: 'k2' },
  }
  const subscribe = vi.fn(async (_options?: { userVisibleOnly?: boolean; applicationServerKey?: BufferSource }) => ({
    endpoint: sub.endpoint,
    keys: sub.keys,
    toJSON: () => ({ endpoint: sub.endpoint, keys: sub.keys }),
  }))
  const getSubscription = vi.fn(async () => (options.subscription === undefined ? null : options.subscription))
  const registration = { pushManager: { subscribe, getSubscription } }
  const register = vi.fn(async () => registration)
  Object.defineProperty(navigator, 'serviceWorker', {
    value: { getRegistration: vi.fn(async () => registration), register },
    configurable: true,
  })
  ;(window as unknown as Record<string, unknown>).PushManager = function PushManager() {}
  return { subscribe, getSubscription, register }
}

function stubNotification(permission: NotificationPermission) {
  const requestPermission = vi.fn(async () => permission)
  ;(window as unknown as Record<string, unknown>).Notification = { requestPermission }
  return requestPermission
}

function mockApi(handler: (method: string, path: string, body?: unknown) => unknown) {
  const calls: { method: string; path: string; body?: unknown }[] = []
  api.current = async (method: string, path: string, body?: unknown) => {
    calls.push({ method, path, body })
    return handler(method, path, body)
  }
  return calls
}

const remindersRoute = (vapidPublicKey = VAPID, pushActive = false) => (_m: string, p: string) => {
  if (p === '/me/reminders') return { enabled: false, hour: 18, vapidPublicKey, pushActive }
  if (p.startsWith('/me/push-subscription')) return undefined
  return {}
}

async function show(handler = remindersRoute()) {
  const calls = mockApi(handler)
  const pinia = createPinia()
  setActivePinia(pinia)
  const w = mountWith(ReminderSettings, {}, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return { w, calls }
}

afterEach(() => {
  document.body.innerHTML = ''
  delete (window as unknown as Record<string, unknown>).Notification
  delete (window as unknown as Record<string, unknown>).PushManager
  delete (navigator as unknown as Record<string, unknown>).serviceWorker
})

const switchInput = () => document.querySelector<HTMLInputElement>('[data-test="reminders-switch"] input, .v-switch input')!

describe('ReminderSettings', () => {
  it('loads the reminder state and saves the switch plus the hour', async () => {
    const { w, calls } = await show()
    expect(w.find('[data-test="reminders-switch"]').exists()).toBe(true)
    expect(calls.some((c) => c.path === '/me/reminders' && c.method === 'GET')).toBe(true)

    switchInput().click()
    await flush()
    // Open the hour picker and take 07:00.
    const hourInput = document.querySelector<HTMLInputElement>('.reminders-hour input')!
    hourInput.click()
    hourInput.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    for (let i = 0; i < 3; i++) await flush()
    const option = [...document.querySelectorAll('.v-overlay--active .v-list-item')].find((o) => o.textContent?.includes('07:00'))
    expect(option).toBeTruthy()
    ;(option as HTMLElement).click()
    for (let i = 0; i < 3; i++) await flush()

    document.querySelector<HTMLElement>('.v-btn')!.click()
    for (let i = 0; i < 3; i++) await flush()
    const put = calls.find((c) => c.method === 'PUT')
    expect(put?.body).toEqual({ enabled: true, hour: 7 })
    expect(document.body.textContent).toContain(t.settingSaved)
  })

  it('enables push when the permission is granted and posts the subscription with the VAPID key', async () => {
    const requestPermission = stubNotification('granted')
    const { subscribe } = stubPush()
    const { calls } = await show()

    document.querySelector<HTMLElement>('[data-test="push-enable"]')!.click()
    for (let i = 0; i < 4; i++) await flush()

    expect(requestPermission).toHaveBeenCalledOnce()
    expect(subscribe).toHaveBeenCalledOnce()
    const options = subscribe.mock.calls[0]![0]!
    expect(options.userVisibleOnly).toBe(true)
    expect(Array.from(options.applicationServerKey as unknown as Uint8Array)).toEqual([1, 2, 3, 4, 5])
    const post = calls.find((c) => c.method === 'POST' && c.path === '/me/push-subscription')
    expect(post?.body).toEqual({ endpoint: 'https://push.example/abc', keys: { p256dh: 'k1', auth: 'k2' } })
    expect(document.querySelector('[data-test="push-state"]')?.textContent).toContain(t.pushActive)
  })

  it('registers the worker when no registration exists yet', async () => {
    stubNotification('granted')
    const { register } = stubPush()
    Object.defineProperty(navigator, 'serviceWorker', {
      value: { getRegistration: vi.fn(async () => undefined), register },
      configurable: true,
    })
    await show()
    document.querySelector<HTMLElement>('[data-test="push-enable"]')!.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(register).toHaveBeenCalledWith('/sw.js')
  })

  it('explains a denied permission and posts nothing', async () => {
    stubNotification('denied')
    const { subscribe } = stubPush()
    const { calls } = await show()
    document.querySelector<HTMLElement>('[data-test="push-enable"]')!.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(document.querySelector('[data-test="push-msg"]')?.textContent).toContain(t.pushDenied)
    expect(subscribe).not.toHaveBeenCalled()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
  })

  it('explains a browser without push support and hides the buttons', async () => {
    await show((m, p) => {
      if (p === '/me/reminders') return { enabled: false, hour: 18, vapidPublicKey: VAPID, pushActive: false }
      return {}
    })
    expect(document.querySelector('[data-test="push-unsupported"]')?.textContent).toContain(t.pushUnsupported)
    expect(document.querySelector('[data-test="push-enable"]')).toBeNull()
  })

  it('explains a missing VAPID key instead of offering the button', async () => {
    stubNotification('granted') // supported browser...
    stubPush() // ...but the server has no key to offer
    await show(remindersRoute(''))
    expect(document.querySelector('[data-test="push-no-vapid"]')?.textContent).toContain(t.pushNoVapid)
    expect(document.querySelector('[data-test="push-enable"]')).toBeNull()
  })

  it('disables push with the endpoint of the local subscription', async () => {
    stubNotification('granted')
    const unsubscribe = vi.fn(async () => true)
    stubPush({ subscription: { endpoint: 'https://push.example/abc', keys: { p256dh: 'k1', auth: 'k2' }, unsubscribe } })
    const { calls } = await show(remindersRoute(VAPID, true))
    document.querySelector<HTMLElement>('[data-test="push-disable"]')!.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(calls.some((c) => c.method === 'DELETE' && c.path === '/me/push-subscription?endpoint=https%3A%2F%2Fpush.example%2Fabc')).toBe(true)
    expect(unsubscribe).toHaveBeenCalledOnce()
    expect(document.querySelector('[data-test="push-enable"]')).toBeTruthy()
  })
})

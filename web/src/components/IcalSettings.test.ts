import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import IcalSettings from './IcalSettings.vue'
import { fakeApi, flush, mountWith, type Routes } from '../test/mount'
import { t } from '../messages'
import { useSession } from '../stores/session'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({ api: (m: string, p: string, b?: unknown) => api.current(m, p, b), ApiError: class extends Error {} }))

const FEED_PATH = '/ical/h1/tok123.ics'

function routes(active = false, feedPath = FEED_PATH): Routes {
  return {
    'GET /household/calendar-token': () => ({ active }),
    'POST /household/calendar-token': () => ({ token: 'tok123', feedPath }),
    'DELETE /household/calendar-token': () => undefined,
  }
}

async function show(role: 'admin' | 'member', r: Routes = routes()) {
  const f = fakeApi(r)
  api.current = f.fn
  const pinia = createPinia()
  setActivePinia(pinia)
  useSession().$patch({ me: { user: { id: 'u1', login: 'x', displayName: 'X' }, household: { id: 'h1', name: 'Dom' }, role } as never, loaded: true })
  const w = mountWith(IcalSettings, {}, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return { w, calls: f.calls }
}

const state = () => document.querySelector('[data-test="ical-state"]')?.textContent?.trim()

afterEach(() => {
  document.body.innerHTML = ''
  Reflect.deleteProperty(navigator, 'clipboard')
})

describe('IcalSettings', () => {
  it('shows the admin the feed status and a generate button', async () => {
    const { w, calls } = await show('admin')
    expect(w.text()).toContain(t.icalTitle)
    expect(state()).toBe(t.icalOff)
    expect(calls.some((c) => c.path === '/household/calendar-token')).toBe(true)
    expect(document.querySelector('[data-test="ical-generate"]')).toBeTruthy()
  })

  it('generates a link, shows the full URL once with the password warning and copy', async () => {
    const { calls } = await show('admin')
    document.querySelector<HTMLElement>('[data-test="ical-generate"]')!.click()
    for (let i = 0; i < 3; i++) await flush()
    const link = document.querySelector('[data-test="ical-link"]')?.textContent ?? ''
    expect(link).toBe(`${location.origin}${FEED_PATH}`)
    expect(document.body.textContent).toContain(t.icalLinkOnce)
    expect(calls.some((c) => c.method === 'POST' && c.path === '/household/calendar-token')).toBe(true)
    expect(state()).toBe(t.icalActive)
    expect(document.querySelector('[data-test="ical-copy"]')).toBeTruthy()
    // An active feed offers the revoke with a confirmation step.
    expect(document.querySelector('[data-test="ical-revoke"]')?.textContent).toContain(t.icalRevoke)
  })

  it('copies the link to the clipboard', async () => {
    const writeText = vi.fn(async () => undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    await show('admin')
    document.querySelector<HTMLElement>('[data-test="ical-generate"]')!.click()
    for (let i = 0; i < 3; i++) await flush()
    document.querySelector<HTMLElement>('[data-test="ical-copy"]')!.click()
    for (let i = 0; i < 2; i++) await flush()
    expect(writeText).toHaveBeenCalledWith(`${location.origin}${FEED_PATH}`)
    expect(document.querySelector('[data-test="ical-copy"]')?.textContent).toContain(t.copied)
  })

  it('revokes an active feed after a confirmation click', async () => {
    const { calls } = await show('admin', routes(true))
    expect(state()).toBe(t.icalActive)
    const revoke = document.querySelector<HTMLElement>('[data-test="ical-revoke"]')!
    revoke.click()
    await flush()
    // First click asks, second click does it.
    expect(document.querySelector('[data-test="ical-revoke"]')?.textContent).toContain(t.icalRevokeConfirm)
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
    document.querySelector<HTMLElement>('[data-test="ical-revoke"]')!.click()
    for (let i = 0; i < 3; i++) await flush()
    expect(calls.some((c) => c.method === 'DELETE' && c.path === '/household/calendar-token')).toBe(true)
    expect(state()).toBe(t.icalOff)
  })

  it('shows nothing to a member, not even a status fetch', async () => {
    const { w, calls } = await show('member')
    expect(w.text()).not.toContain(t.icalTitle)
    expect(calls.some((c) => c.path === '/household/calendar-token')).toBe(false)
  })
})

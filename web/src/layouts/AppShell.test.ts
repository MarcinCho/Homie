import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import { VApp } from 'vuetify/components'
import AppShell from './AppShell.vue'
import { flush, mountWith, setViewportWidth } from '../test/mount'
import { t } from '../messages'
import { useSession } from '../stores/session'

vi.mock('../api/client', () => ({ api: vi.fn(async () => ({})), ApiError: class extends Error {} }))

const Stub = defineComponent({ render: () => null })
// Vuetify layout components need a v-app around them.
const Shell = defineComponent({ render: () => h(VApp, () => h(AppShell)) })

// Desktop shows all 9 sections; the phone bottom bar keeps the 5 daily sections and the avatar
// menu gets Sprzęty and Kalendarz (browse surfaces, not daily actions) plus Domownicy and Konto.
const DESKTOP_SECTIONS = [t.navToday, t.navFood, t.navDocuments, t.navTasks, t.navPayments, t.navAssets, t.navCalendar, t.navMembers, t.account]
const PHONE_SECTIONS = [t.navToday, t.navFood, t.navDocuments, t.navTasks, t.navPayments]
const FOOD = [t.navRecipes, t.navPlan, t.navShopping, t.navPantry, t.navPrep, t.navProducts]

afterEach(() => {
  document.body.innerHTML = ''
  setViewportWidth(1024)
})

async function mountShell(path: string, width: number, householdName = 'Dom') {
  const pinia = createPinia()
  setActivePinia(pinia)
  useSession().$patch({ me: { user: { id: 'u1', login: 'x', displayName: 'Ola' }, household: { id: 'h1', name: householdName }, role: 'admin' } as never, loaded: true })
  const names = ['home', 'plan', 'prep', 'recipes', 'shopping', 'pantry', 'account', 'products', 'members', 'household', 'documents', 'tasks', 'payments', 'assets', 'calendar']
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...names.map((name) => ({ path: name === 'home' ? '/' : `/${name}`, name, component: Stub })),
      // The documents module has detail pages under the same section prefix.
      { path: '/documents/new', name: 'document-new', component: Stub },
      { path: '/documents/:id', name: 'document', component: Stub },
      { path: '/documents/:id/edit', name: 'document-edit', component: Stub },
    ],
  })
  await router.push(path)
  await router.isReady()
  setViewportWidth(width)
  mountWith(Shell, { global: { plugins: [router] } }, pinia)
  await flush()
  return router
}

const navs = () => document.querySelectorAll<HTMLElement>(`nav[aria-label="${t.navMain}"]`)
// The bar mixes links (Dziś, Domownicy, Konto) with the food menu button.
const entries = (nav: Element) => [...nav.querySelectorAll('a, button')].map((a) => a.textContent?.trim())
const foodToggle = () => [...document.querySelectorAll<HTMLButtonElement>('nav button')].find((b) => b.textContent?.trim() === t.navFood)!
const openFoodMenu = async () => {
  foodToggle().click()
  for (let i = 0; i < 3; i++) await flush()
}

async function openAccountMenu() {
  document.querySelector<HTMLButtonElement>(`button[title="${t.account}"]`)!.click()
  for (let i = 0; i < 3; i++) await flush()
}

describe('AppShell', () => {
  it('shows nine sections in the top bar on desktop', async () => {
    await mountShell('/', 1440)
    expect(navs()).toHaveLength(1)
    expect(entries(navs()[0])).toEqual(DESKTOP_SECTIONS)
    expect(document.querySelector('.v-navigation-drawer')).toBeNull()
  })

  it.each([1440, 390])('opens the food menu with the six food modules at %i px', async (width) => {
    const router = await mountShell('/', width)
    await openFoodMenu()
    const menu = document.querySelector('.v-overlay--active .v-list')
    expect(menu).not.toBeNull()
    expect([...menu!.querySelectorAll('.v-list-item')].map((i) => i.textContent?.trim())).toEqual(FOOD)
    // Choosing a module navigates and closes the menu.
    ;[...menu!.querySelectorAll<HTMLElement>('.v-list-item')].find((i) => i.textContent?.includes(t.navPlan))!.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(router.currentRoute.value.name).toBe('plan')
    expect(document.querySelector('.v-overlay--active .v-list')).toBeNull()
  })

  it('shows five daily tabs at the bottom on a phone and moves Kalendarz, Domownicy and Konto to the avatar menu', async () => {
    await mountShell('/', 390)
    expect(navs()).toHaveLength(1)
    expect(navs()[0].closest('.v-bottom-navigation')).not.toBeNull()
    expect(entries(navs()[0])).toEqual(PHONE_SECTIONS)
    await openAccountMenu()
    const menuText = document.querySelector('.v-overlay--active .v-list')?.textContent ?? ''
    expect(menuText).toContain(t.navAssets)
    expect(menuText).toContain(t.navCalendar)
    expect(menuText).toContain(t.navMembers)
    expect(menuText).toContain(t.account)
  })

  it('marks Zadania and Płatności active on their pages', async () => {
    await mountShell('/tasks', 1440)
    let active = document.querySelectorAll('a[aria-current="page"]')
    expect(active).toHaveLength(1)
    expect(active[0].textContent?.trim()).toBe(t.navTasks)
    document.body.innerHTML = ''
    await mountShell('/payments', 1440)
    active = document.querySelectorAll('a[aria-current="page"]')
    expect(active).toHaveLength(1)
    expect(active[0].textContent?.trim()).toBe(t.navPayments)
  })

  it('marks the Dokumenty section active on its pages', async () => {
    await mountShell('/documents', 1440)
    const active = document.querySelectorAll('a[aria-current="page"]')
    expect(active).toHaveLength(1)
    expect(active[0].textContent?.trim()).toBe(t.navDocuments)
    // Two mounts in one test: drop the first shell so the queries see only the fresh one.
    document.body.innerHTML = ''
    await mountShell('/documents/new', 1440)
    // The detail views highlight the section without claiming to be the page itself.
    expect(document.querySelectorAll('a[aria-current="page"]')).toHaveLength(0)
    const link = [...document.querySelectorAll<HTMLElement>('a.nav-link')].find((a) => a.textContent?.trim() === t.navDocuments)!
    expect(link.classList.contains('on')).toBe(true)
  })

  it.each([1440, 390])('marks Dziś active only for an exact match at %i px', async (width) => {
    await mountShell('/plan', width)
    expect(document.querySelectorAll('a[aria-current="page"]')).toHaveLength(0)
    const toggle = foodToggle()
    expect(toggle.classList.contains('on')).toBe(true)
    await mountShell('/', width)
    const active = document.querySelectorAll('a[aria-current="page"]')
    expect(active).toHaveLength(1)
    expect(active[0].textContent?.trim()).toBe(t.navToday)
  })

  it('marks the Domownicy section active on its page', async () => {
    await mountShell('/members', 1440)
    const active = document.querySelectorAll('a[aria-current="page"]')
    expect(active).toHaveLength(1)
    expect(active[0].textContent?.trim()).toBe(t.navMembers)
  })

  it('marks Sprzęty active on its page', async () => {
    await mountShell('/assets', 1440)
    const active = document.querySelectorAll('a[aria-current="page"]')
    expect(active).toHaveLength(1)
    expect(active[0].textContent?.trim()).toBe(t.navAssets)
  })

  it('marks Kalendarz active on its page, in the bar and in the phone avatar menu', async () => {
    await mountShell('/calendar', 1440)
    const active = document.querySelectorAll('a[aria-current="page"]')
    expect(active).toHaveLength(1)
    expect(active[0].textContent?.trim()).toBe(t.navCalendar)
    document.body.innerHTML = ''
    // On a phone the calendar lives in the avatar menu; Vuetify sets aria-current on the item.
    await mountShell('/calendar', 390)
    await openAccountMenu()
    const item = [...document.querySelectorAll('.v-overlay--active .v-list-item')].find((i) => i.textContent?.includes(t.navCalendar))
    expect(item?.getAttribute('aria-current')).toBe('page')
  })

  it('shows the household name in the bar on wide screens', async () => {
    await mountShell('/', 1440)
    const name = document.querySelector('.v-app-bar .household-name')
    expect(name?.textContent?.trim()).toBe('Dom')
    expect(name?.getAttribute('title')).toBe('Dom')
    await openAccountMenu()
    expect(document.querySelector('.v-overlay--active .household-name')).toBeNull()
  })

  it.each([1000, 390])('moves the household name into the account menu at %i px', async (width) => {
    await mountShell('/', width)
    expect(document.querySelector('.v-app-bar .household-name')).toBeNull()
    await openAccountMenu()
    expect(document.querySelector('.v-overlay--active .household-name')?.textContent?.trim()).toBe('Dom')
  })

  it('keeps a long household name whole in the title', async () => {
    await mountShell('/', 1440, 'D'.repeat(100))
    expect(document.querySelector('.household-name')?.getAttribute('title')).toHaveLength(100)
  })

  it('closes the account menu when one of its links opens a page', async () => {
    const router = await mountShell('/', 1024)
    await openAccountMenu()
    const link = [...document.querySelectorAll<HTMLElement>('.v-list-item')].find((e) => e.textContent?.includes(t.householdSettings))
    expect(link).toBeTruthy()
    link!.click()
    for (let i = 0; i < 4; i++) await flush()
    expect(router.currentRoute.value.name).toBe('household')
    expect(document.querySelector('.v-overlay--active .v-list')).toBeNull()
  })
})

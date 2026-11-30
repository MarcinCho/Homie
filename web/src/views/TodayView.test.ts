import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createRouter, createMemoryHistory } from 'vue-router'
import { createPinia, setActivePinia } from 'pinia'
import TodayView from './TodayView.vue'
import { buttonByText, clickable, fakeApi, flush, mountWith, openDialog, setViewportWidth, type Routes } from '../test/mount'
import { t } from '../messages'
import { portions, shortDate } from '../polish'
import { formatPln } from '../payments'
import { useSession } from '../stores/session'
import type { Asset, DaySummary, Document, Payment, PaymentSummary, PlanEntry, PrepSession, Recipe, Task } from '../api/types'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({ api: (m: string, p: string, b?: unknown) => api.current(m, p, b), ApiError: class extends Error {} }))

const today = '2026-11-11' // a Wednesday; the week starts on 2026-11-09
const entries: PlanEntry[] = [
  { id: 'e1', date: today, slot: 'lunch', recipeId: 'r1', freeText: '', servings: 4, cookUserId: null, done: false, kind: 'meal' },
  { id: 'e2', date: today, slot: 'dinner', recipeId: 'r1', freeText: '', servings: 2, cookUserId: null, done: false, kind: 'prep', prepDishId: 'd1' },
  { id: 'e3', date: today, slot: 'breakfast', recipeId: null, freeText: '', servings: 2, cookUserId: null, done: true, kind: 'out' },
]

function session(date: string, remaining: number): PrepSession {
  return { id: 's1', date, name: 'Gotowanie', week: '2026-11-09', cooked: true, remaining, dishes: [] }
}

const macros = (kcal: number | null) => ({ kcal, protein: 10, carbs: 20, fat: 5 })
function daySummary(date: string, over: Partial<DaySummary> = {}): DaySummary {
  return {
    date,
    total: macros(500),
    goal: macros(2000),
    remaining: macros(1500),
    meals: [],
    log: [],
    missingMeals: 0,
    missingLog: 0,
    incomplete: { kcal: false, protein: false, carbs: false, fat: false },
    approximate: false,
    ...over,
  }
}

// Mock data of the dashboard sections (tasks, payments, documents); a fixed date keeps
// the query strings deterministic: due_before = 2026-11-18, month = 2026-11.
function task(id: string, over: Partial<Task> = {}): Task {
  return {
    id, title: `Zadanie ${id}`, description: '', assigneeId: null, dueDate: '2026-11-12', priority: 'normal',
    category: 'chores', recurrenceInterval: null, recurrenceUnit: null, status: 'open', doneAt: null, doneBy: null,
    createdAt: '', updatedAt: '', createdBy: null, ...over,
  }
}
function payment(id: string, over: Partial<Payment> = {}): Payment {
  return {
    id, title: `Płatność ${id}`, direction: 'out', amountCents: 10000, category: 'utilities', dueDate: '2026-11-12',
    recurInterval: null, recurUnit: null, status: 'pending', paidOn: null, paidBy: null, notes: '',
    createdAt: '', updatedAt: '', createdBy: null, ...over,
  }
}
function doc(id: string, over: Partial<Document> = {}): Document {
  return {
    id, title: `Dokument ${id}`, category: 'insurance', issuer: '', number: '', issuedOn: null, validFrom: null,
    validUntil: '2026-11-20', notes: '', tags: [], sensitive: false, originalFilename: '', contentType: '', size: 0,
    sha256: '', createdBy: null, createdAt: '', updatedAt: '', ...over,
  }
}
function asset(id: string, over: Partial<Asset> = {}): Asset {
  return {
    id, name: `Sprzęt ${id}`, category: 'electronics', purchasedOn: '2026-01-20', priceCents: 250000,
    warrantyMonths: 12, warrantyUntil: '2026-11-20', warrantyStatus: 'expiring', serialNumber: null,
    location: null, notes: '', receiptDocumentId: null, createdAt: '', updatedAt: '', createdBy: null, ...over,
  }
}

type RouteOpts = Partial<{
  sessions: PrepSession[]
  reviewedAt: string | null
  items: number
  entries: PlanEntry[]
  recipes: Pick<Recipe, 'id' | 'title' | 'tags'>[]
  members: { id: string; displayName: string }[]
  nutrition: { enabled: boolean; days: DaySummary[] }
  failRecipesOnce: boolean
  tasks: Task[]
  payments: Payment[]
  summary: PaymentSummary | null
  documents: Document[]
  assets: Asset[]
  failDashOnce: boolean // the dashboard tasks endpoint fails on the first call
}>

function routes(over: RouteOpts = {}): Routes {
  const list = over.entries ?? entries
  let failed = false
  let dashFailed = false
  const dashTasks = () => {
    if (over.failDashOnce && !dashFailed) {
      dashFailed = true
      throw new Error('boom')
    }
    return over.tasks ?? []
  }
  return {
    'GET /recipes': () => {
      if (over.failRecipesOnce && !failed) {
        failed = true
        throw new Error('boom')
      }
      return over.recipes ?? [{ id: 'r1', title: 'Gulasz', tags: [] }]
    },
    'GET /household/members': () => over.members ?? [{ id: 'u1', displayName: 'Marc' }],
    'GET /plan/2026-11-09': () => ({ week: '2026-11-09', entries: list }),
    'GET /me/nutrition': () => ({ enabled: over.nutrition?.enabled ?? false, goal: null }),
    'GET /me/nutrition/days?from=2026-11-09&to=2026-11-15': () => ({ days: over.nutrition?.days ?? [] }),
    'GET /pantry': () => ({ items: Array.from({ length: over.items ?? 0 }, (_, i) => ({ id: `p${i}`, name: 'x', productId: 'x', quantity: 1, unit: 'g', staple: false, expiresOn: null })), reviewedAt: over.reviewedAt ?? null }),
    'GET /prep/sessions': () => ({ sessions: over.sessions ?? [] }),
    'GET /freezer': () => ({ items: [] }),
    'GET /household/settings': () => ({ portionsPerMeal: 2 }),
    'GET /tasks?status=open&due_before=2026-11-18': () => ({ items: dashTasks() }),
    'GET /payments?status=pending&due_before=2026-11-18': () => ({ items: over.payments ?? [] }),
    'GET /payments/summary?month=2026-11': () => (over.summary === undefined ? { inCents: 0, outCents: 0, byCategory: {} } : over.summary),
    'GET /documents?expiring_within=30': () => over.documents ?? [],
    'GET /assets?warranty_expiring_within=30': () => ({ items: over.assets ?? [] }),
    'PUT /plan/2026-11-09/entries/e1': (b) => ({ ...list[0], ...(b as object) }),
    'DELETE /me/food-log/l1': () => ({}),
  }
}

async function show(r: Routes) {
  const f = fakeApi(r)
  api.current = f.fn
  const pinia = createPinia()
  setActivePinia(pinia)
  useSession().$patch({ me: { user: { id: 'u1', login: 'marc', displayName: 'Marc' }, household: { id: 'h1', name: 'Dom' }, role: 'admin' } as never, loaded: true })
  const router = createRouter({ history: createMemoryHistory(), routes: ['setup','login','invite','home','plan','prep','recipes','recipe-import','recipe-new','recipe','recipe-edit','shopping','pantry','account','products','members','tasks','payments','documents','assets'].map((name) => ({ name, path: `/${name}/:id?`, component: { template: '<div/>' } })) })
  await router.push('/home')
  const w = mountWith(TodayView, { global: { plugins: [router] } }, pinia)
  for (let i = 0; i < 5; i++) await flush()
  return { w, calls: f.calls }
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date(`${today}T09:00:00`))
})
afterEach(() => {
  setViewportWidth(1024)
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('TodayView', () => {
  it('lists the day with recipe, prep and eaten-out titles and puts the next meal first', async () => {
    const { w } = await show(routes())
    const titles = w.findAll('.meal-title').map((x) => x.text())
    expect(titles).toEqual([t.entryOut, 'Gulasz', 'Gulasz'])
    expect(w.find('.hero-title').text()).toBe('Gulasz')
    expect(w.text()).toContain('Marc')
  })

  it('marks the hero meal done with the whole entry sent back', async () => {
    const { calls } = await show(routes())
    buttonByText(t.markDone).click()
    for (let i = 0; i < 3; i++) await flush()
    const put = calls.find((c) => c.method === 'PUT')
    expect(put?.path).toBe('/plan/2026-11-09/entries/e1')
    expect(put?.body).toMatchObject({ done: true, recipeId: 'r1', servings: 4, kind: 'meal' })
  })

  it('opens the recipe reading view at the planned servings', async () => {
    await show(routes())
    const link = [...document.querySelectorAll('a')].find((a) => a.textContent?.trim() === t.openRecipe)
    expect(link?.getAttribute('href')).toContain('/recipe/r1')
    expect(link?.getAttribute('href')).toContain('servings=4')
  })

  it('reminds about the pantry review and leftover portions when they are due', async () => {
    const { w } = await show(routes({ items: 2, reviewedAt: '2026-10-01T10:00:00Z', sessions: [session('2026-11-05', 3)] }))
    expect(w.text()).toContain(t.pantryReviewDue)
    expect(w.text()).toContain(t.prepStaleToday)
  })

  it('stays quiet when the pantry is fresh and the session is recent or used up', async () => {
    const { w } = await show(routes({ items: 2, reviewedAt: '2026-11-01T10:00:00Z', sessions: [session('2026-11-09', 3), { ...session('2026-11-01', 0), id: 's2' }] }))
    expect(w.text()).not.toContain(t.pantryReviewDue)
    expect(w.text()).not.toContain(t.prepStaleToday)
  })

  it('offers a retry when loading fails', async () => {
    const { w } = await show(routes({ failRecipesOnce: true }))
    expect(w.text()).toContain(t.retry)
    clickable(t.retry).click()
    for (let i = 0; i < 5; i++) await flush()
    expect(w.find('.hero-title').text()).toBe('Gulasz')
  })

  it('shows a progress bar while loading', async () => {
    const { w } = await show({ ...routes(), 'GET /recipes': () => new Promise(() => {}) })
    expect(w.find('.v-progress-linear').exists()).toBe(true)
  })

  it('shows the finished and the empty hero', async () => {
    const done = await show(routes({ entries: entries.map((e) => ({ ...e, done: true })) }))
    expect(done.w.text()).toContain(t.allCooked)
    done.w.unmount()
    const empty = await show(routes({ entries: [] }))
    expect(empty.w.text()).toContain(t.nothingPlanned)
    expect(empty.w.text()).toContain(t.nothingPlannedHint)
  })

  it('switches the day with the strip', async () => {
    const { w } = await show(routes())
    const days = w.findAll('button[aria-pressed]')
    expect(days).toHaveLength(7)
    expect(days[2].attributes('aria-pressed')).toBe('true')
    expect(days[2].find('i:not(.off)').exists()).toBe(true)
    expect(days[3].find('i.off').exists()).toBe(true)
    await days[3].trigger('click')
    expect(days[3].attributes('aria-pressed')).toBe('true')
    expect(w.text()).toContain(t.nothingPlanned)
  })

  it('opens a meal for editing', async () => {
    const { w } = await show(routes())
    await w.find('.meal-title').trigger('click')
    await flush()
    expect(openDialog()?.textContent).toContain(t.editEntryTitle)
  })

  it('toggles a meal without opening it', async () => {
    const { calls } = await show(routes())
    document.querySelector<HTMLElement>(`button[aria-label="${t.markDone}: Gulasz"]`)!.click()
    for (let i = 0; i < 3; i++) await flush()
    const put = calls.find((c) => c.method === 'PUT')
    expect(put?.path).toBe('/plan/2026-11-09/entries/e1')
    expect(put?.body).toMatchObject({ done: true })
    expect(document.querySelector('.v-overlay--active')).toBeNull()
  })

  it('opens the meal nutrition from the calorie chip', async () => {
    const meal = { entryId: 'e1', title: 'Gulasz', slot: 'lunch' as const, values: macros(500), sources: { kcal: 'recipe', protein: 'recipe', carbs: 'recipe', fat: 'recipe' } as const, approximate: false, missing: false }
    await show(routes({ nutrition: { enabled: true, days: [daySummary(today, { meals: [meal] })] } }))
    document.querySelector<HTMLElement>(`[title="${t.mealNutritionTitle}"]`)!.click()
    await flush()
    const dialog = openDialog()
    expect(dialog).not.toBeNull()
    expect(dialog?.textContent).not.toContain(t.editEntryTitle)
  })

  it('shows who cooks', async () => {
    const { w } = await show(routes({ entries: entries.map((e) => (e.id === 'e1' ? { ...e, cookUserId: 'u1' } : e)) }))
    const badge = w.find('[title="Marc"]')
    expect(badge.exists()).toBe(true)
    expect(badge.text()).toContain('M')
  })

  it('skips an unknown cook', async () => {
    const { w } = await show(routes({ entries: entries.map((e) => (e.id === 'e1' ? { ...e, cookUserId: 'gone' } : e)) }))
    expect(w.text()).not.toContain('undefined')
    expect(w.findAll('[title="Marc"]')).toHaveLength(0)
  })

  it('adds a meal in a free slot', async () => {
    await show(routes({ entries: entries.filter((e) => e.slot !== 'dinner') }))
    clickable(`${t.addMeal}: ${t.slotNames.dinner.toLowerCase()}`).click()
    await flush()
    expect(openDialog()?.textContent).toContain(t.addEntryTitle)
  })

  it('logs food in the day summary', async () => {
    const log = [{ id: 'l1', productId: 'p1', name: 'Jabłko', quantity: 100, unit: 'g' as const, values: macros(52), missing: false }]
    const { w, calls } = await show(routes({ nutrition: { enabled: true, days: [daySummary(today, { log })] } }))
    expect(w.text()).toContain(t.daySummary)
    buttonByText(t.logAdd).click()
    await flush()
    expect(openDialog()).not.toBeNull()
    document.body.querySelectorAll('.v-overlay--active').forEach((o) => o.remove())
    document.querySelector<HTMLElement>(`button[title="${t.logRemove}"]`)!.click()
    for (let i = 0; i < 3; i++) await flush()
    expect(calls.some((c) => c.method === 'DELETE' && c.path === '/me/food-log/l1')).toBe(true)
  })

  it('shows the portion factor chip only when scaling is on', async () => {
    const withFactor = await show(routes({ nutrition: { enabled: true, days: [daySummary(today, { portionFactor: 2 })] } }))
    expect(withFactor.w.text()).toContain(t.portionFactorChip('2'))
    // Without a factor the chip is absent.
    const without = await show(routes({ nutrition: { enabled: true, days: [daySummary(today)] } }))
    expect(without.w.text()).not.toContain(t.portionFactorChip('2'))
    // A factor of exactly 1 changes nothing and shows no chip either.
    const one = await show(routes({ nutrition: { enabled: true, days: [daySummary(today, { portionFactor: 1 })] } }))
    expect(one.w.text()).not.toContain(t.portionFactorChip('1'))
  })

  it('shows the empty state without recipes', async () => {
    const { w } = await show(routes({ recipes: [], entries: [] }))
    expect(w.text()).toContain(t.noRecipes)
    expect([...document.querySelectorAll('a')].some((a) => a.getAttribute('href')?.includes('/recipe-new'))).toBe(true)
  })

  it('offers quick add', async () => {
    await show(routes())
    expect(document.querySelector(`input[placeholder="${t.quickPlaceholder}"]`)).not.toBeNull()
  })

  it('shows the side panel only on desktop', async () => {
    setViewportWidth(1280)
    const wide = await show(routes())
    expect(wide.w.text()).toContain(t.cooksThisWeek)
    expect([...document.querySelectorAll('a')].some((a) => a.textContent?.trim() === t.openShopping)).toBe(true)
    wide.w.unmount()
    setViewportWidth(390)
    const narrow = await show(routes())
    expect(narrow.w.text()).not.toContain(t.cooksThisWeek)
    expect([...document.querySelectorAll('a')].some((a) => a.textContent?.trim() === t.openShopping)).toBe(false)
  })

  it('shows the next meal in a note card', async () => {
    const { w } = await show(routes())
    const card = w.find('.note-card')
    expect(card.find('.note-card__label').text()).toBe(`${t.todayOn} ${t.slotOn.lunch}`)
    expect(card.find('.hero-title').text()).toBe('Gulasz')
    expect(card.text()).toContain(portions(4))
    expect(card.findAll('button').some((b) => b.text() === t.markDone)).toBe(true)
    expect(card.findAll('a').some((a) => a.text() === t.openRecipe)).toBe(true)
  })

  it('lists the day as ruled rows with the meal time on the left', async () => {
    // freeSlots offers the main meals only (snacks stay optional), so the free row here is the dinner.
    const { w } = await show(routes({ entries: entries.filter((e) => e.slot !== 'dinner') }))
    const rows = w.findAll('.note-row').filter((r) => r.find('.meal-title').exists())
    expect(rows.map((r) => r.find('.note-row__label').text())).toEqual([t.slotNames.breakfast, t.slotNames.lunch])
    const free = w.findAll('.note-row').find((r) => r.find('.note-row__label').text() === t.slotNames.dinner)
    expect(free?.findAll('button').some((b) => b.text().includes(t.addMeal))).toBe(true)
    expect(w.find('.meal-title').element.tagName).toBe('BUTTON')
  })

  it('shows this week as rows with today highlighted', async () => {
    setViewportWidth(1280)
    const { w } = await show(routes())
    expect(w.findAll('aside .note-row')).toHaveLength(7)
    const hot = w.findAll('aside .note-row--highlighted')
    expect(hot).toHaveLength(1)
    expect(hot[0].attributes('aria-current')).toBe('date')
    expect(hot[0].text()).toContain(t.dayNames[2])
    expect(hot[0].text()).toContain('11')
    expect(hot[0].text()).toContain('Gulasz')
  })

  it('has no side panel on a phone', async () => {
    setViewportWidth(390)
    const { w } = await show(routes())
    expect(w.find('aside').exists()).toBe(false)
    expect(w.findAll('button[aria-pressed]')).toHaveLength(7)
  })

  // ---------- Pulpit: sekcje pod posiłkami ----------

  it('fetches all five dashboard endpoints in parallel with the meals', async () => {
    const { calls } = await show(routes())
    const paths = calls.filter((c) => c.method === 'GET').map((c) => c.path)
    expect(paths).toEqual(expect.arrayContaining([
      '/tasks?status=open&due_before=2026-11-18',
      '/payments?status=pending&due_before=2026-11-18',
      '/payments/summary?month=2026-11',
      '/documents?expiring_within=30',
      '/assets?warranty_expiring_within=30',
    ]))
  })

  it('lists tasks with the overdue ones first, the assignee and the today mark', async () => {
    const { w } = await show(routes({
      tasks: [
        task('t1', { title: 'Wynieś śmieci', dueDate: '2026-11-12', assigneeId: 'u1' }),
        task('t2', { title: 'Zaległe', dueDate: '2026-11-10' }),
        task('t3', { title: 'Na dziś', dueDate: '2026-11-11' }),
      ],
    }))
    const card = w.find('.dash-card--tasks')
    const titles = card.findAll('.dash-title').map((x) => x.text())
    expect(titles).toEqual(['Zaległe', 'Na dziś', 'Wynieś śmieci'])
    const rows = card.findAll('.note-row')
    expect(rows[0].classes()).toContain('dash-row--overdue')
    expect(rows[2].classes()).not.toContain('dash-row--overdue')
    expect(card.find('[title="Marc"]').exists()).toBe(true) // the assignee badge (Marc)
    expect(card.text()).toContain(t.today) // the mark on the task due today
    expect(card.text()).toContain(t.taskOverdue)
    expect(card.text()).toContain(shortDate('2026-11-12'))
  })

  it('shows the quiet text when no task is near', async () => {
    const { w } = await show(routes())
    expect(w.find('.dash-card--tasks').text()).toContain(t.dashTasksEmpty)
  })

  it('sums the pending payments and puts the overdue one first', async () => {
    const { w } = await show(routes({
      payments: [
        payment('p1', { title: 'Prąd', amountCents: 15000, dueDate: '2026-11-15' }),
        payment('p2', { title: 'Czynsz', amountCents: 5000, dueDate: '2026-11-10' }),
      ],
    }))
    const card = w.find('.dash-card--payments')
    expect(card.find('.note-card__subheader').text()).toContain(formatPln(20000))
    const titles = card.findAll('.dash-title').map((x) => x.text())
    expect(titles).toEqual(['Czynsz', 'Prąd'])
    expect(card.text()).toContain(formatPln(15000))
    expect(card.text()).toContain(t.paymentOverdue)
    expect(card.text()).toContain(shortDate('2026-11-15'))
  })

  it('shows the quiet payments text when nothing is due', async () => {
    const { w } = await show(routes())
    expect(w.find('.dash-card--payments').text()).toContain(t.dashPaymentsEmpty)
  })

  it('lists expiring documents with validity and the sensitive badge', async () => {
    const { w } = await show(routes({
      documents: [
        doc('d1', { title: 'Polisa', validUntil: '2026-12-10' }),
        doc('d2', { title: 'Dowód', category: 'identity', validUntil: '2026-11-05', sensitive: true }),
      ],
    }))
    const card = w.find('.dash-card--documents')
    const titles = card.findAll('.dash-title').map((x) => x.text())
    expect(titles).toEqual(['Dowód', 'Polisa']) // the expired one first
    expect(card.text()).toContain(`${t.documentExpired} ${shortDate('2026-11-05')}`)
    expect(card.text()).toContain(`${t.documentValidToShort} ${shortDate('2026-12-10')}`)
    expect(card.text()).toContain(t.documentSensitiveBadge)
    expect(card.text()).toContain(t.documentCategories.identity)
  })

  it('shows the quiet documents text when nothing expires', async () => {
    const { w } = await show(routes())
    expect(w.find('.dash-card--documents').text()).toContain(t.dashDocumentsEmpty)
  })

  it('lists expiring equipment warranties with their end dates', async () => {
    const { w } = await show(routes({
      assets: [
        asset('a1', { name: 'Telewizor', warrantyUntil: '2026-11-20', warrantyStatus: 'expiring' }),
        asset('a2', { name: 'Zmywarka', warrantyUntil: '2026-11-14', warrantyStatus: 'active' }),
        asset('a3', { name: 'Kosiarka', warrantyUntil: null, warrantyStatus: 'none' }),
      ],
    }))
    const card = w.find('.dash-card--warranties')
    const titles = card.findAll('.dash-title').map((x) => x.text())
    expect(titles).toEqual(['Zmywarka', 'Telewizor']) // the sooner end date first; no warranty stays out
    // The chips carry the same wording and colours as the inventory view.
    const chips = card.findAll('.v-chip')
    expect(chips[0].classes().some((c) => c.startsWith('bg-') || c.startsWith('text-'))).toBe(false) // active: neutral
    expect(chips[1].classes()).toContain('bg-warning') // expiring: warning chip
    expect(card.text()).toContain(shortDate('2026-11-20'))
    expect(card.text()).toContain(t.assetWarrantyExpiringShort)
  })

  it('shows the quiet warranties text when nothing ends within 30 days', async () => {
    const { w } = await show(routes())
    expect(w.find('.dash-card--warranties').text()).toContain(t.dashWarrantiesEmpty)
  })

  it('links every warranty row to the assets module', async () => {
    const { w } = await show(routes({ assets: [asset('a1')] }))
    const rowHrefs = w.findAll('.dash-card--warranties .note-row a').map((a) => a.attributes('href'))
    expect(rowHrefs).toEqual(['/assets'])
    expect([...document.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toContain('/assets')
  })

  it('colors the balance by its sign', async () => {
    const plus = await show(routes({ summary: { inCents: 500000, outCents: 320000, byCategory: {} } }))
    const balance = plus.w.find('[data-test="dash-balance"]')
    expect(balance.text()).toContain(formatPln(180000))
    expect(balance.classes()).toContain('text-success')
    expect(plus.w.find('.dash-card--balance').text()).toContain(formatPln(500000))
    expect(plus.w.find('.dash-card--balance').text()).toContain(formatPln(320000))
    plus.w.unmount()

    const minus = await show(routes({ summary: { inCents: 500000, outCents: 600000, byCategory: {} } }))
    const below = minus.w.find('[data-test="dash-balance"]')
    expect(below.classes()).toContain('text-error')
  })

  it('keeps the rest of the dashboard working when one fetch fails', async () => {
    const { w } = await show(routes({ failDashOnce: true, payments: [payment('p1', { amountCents: 25000 })] }))
    const tasks = w.find('.dash-card--tasks')
    expect(tasks.text()).toContain(t.genericError) // the failure stays inside its block
    expect(w.find('.dash-card--payments').text()).toContain(formatPln(25000))
    expect(w.find('.dash-card--documents').text()).toContain(t.dashDocumentsEmpty)
    expect(w.find('.dash-card--warranties').text()).toContain(t.dashWarrantiesEmpty)
    expect(w.find('[data-test="dash-balance"]').exists()).toBe(true)
    // the failed section recovers on retry without touching the others
    clickable(t.retry).click()
    for (let i = 0; i < 5; i++) await flush()
    expect(w.find('.dash-card--tasks').text()).toContain(t.dashTasksEmpty)
    expect(w.find('.dash-card--warranties').text()).toContain(t.dashWarrantiesEmpty)
  })

  it('links every section to its module', async () => {
    const { w } = await show(routes({ tasks: [task('t1')] }))
    const hrefs = [...document.querySelectorAll('a')].map((a) => a.getAttribute('href'))
    expect(hrefs).toContain('/tasks')
    expect(hrefs).toContain('/payments')
    expect(hrefs).toContain('/documents')
    expect(hrefs).toContain('/assets')
    // every task row leads to the tasks module
    const rowHrefs = w.findAll('.dash-card--tasks .note-row a').map((a) => a.attributes('href'))
    expect(rowHrefs).toEqual(['/tasks'])
  })
})

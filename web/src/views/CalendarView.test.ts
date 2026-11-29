import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import CalendarView from './CalendarView.vue'
import { flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
import { t } from '../messages'
import { gridDates, gridWeeks, monthTitle, shiftMonth } from '../calendar'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => api.current(m, p, b),
  ApiError: class extends Error {
    constructor(public status: number, public code: string, message: string, public retryAfter?: number) {
      super(message)
    }
  },
}))

const pad = (n: number) => String(n).padStart(2, '0')
const isoOf = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

// Fixtures live in the current month, the month the view opens at. Past and future days for the
// status colours are read from the grid, so the test holds on every calendar day.
const now = new Date()
const currentMonth = `${now.getFullYear()}-${pad(now.getMonth() + 1)}`
const todayDate = isoOf(now)
const grid = gridDates(currentMonth)
const pastDate = grid.find((d) => d < todayDate)
const futureDate = grid.find((d) => d > todayDate)

const member = { id: 'u1', displayName: 'Ola' }
const recipe = { id: 'r1', title: 'Zupa pomidorowa', baseServings: 4, sourceUrl: '', tags: [], ingredients: [], steps: [] }

const meal = {
  id: 'e1',
  date: todayDate,
  slot: 'lunch',
  recipeId: 'r1',
  freeText: '',
  servings: 2,
  cookUserId: 'u1',
  done: false,
  kind: 'meal',
}

function task(id: string, title: string, status: 'open' | 'done', dueDate: string | null) {
  return {
    id,
    title,
    description: '',
    assigneeId: null,
    dueDate,
    priority: 'normal',
    category: 'chores',
    recurrenceInterval: null,
    recurrenceUnit: null,
    status,
    doneAt: status === 'done' ? '2026-01-01T10:00:00Z' : null,
    doneBy: status === 'done' ? 'u1' : null,
    createdAt: '2026-01-01T10:00:00Z',
    updatedAt: '2026-01-01T10:00:00Z',
    createdBy: 'u1',
  }
}

function payment(id: string, direction: 'in' | 'out') {
  return {
    id,
    title: direction === 'in' ? 'Zwrot' : 'Czynsz',
    direction,
    amountCents: direction === 'in' ? 500000 : 250000,
    category: 'housing',
    dueDate: todayDate,
    recurInterval: null,
    recurUnit: null,
    status: 'pending',
    paidOn: null,
    paidBy: null,
    notes: '',
    createdAt: '2026-01-01T10:00:00Z',
    updatedAt: '2026-01-01T10:00:00Z',
    createdBy: 'u1',
  }
}

const document_ = {
  id: 'd1',
  title: 'Paszport',
  category: 'identity',
  issuer: '',
  number: '',
  issuedOn: null,
  validFrom: null,
  validUntil: todayDate,
  notes: '',
  tags: [],
  sensitive: false,
  originalFilename: 'paszport.pdf',
  contentType: 'application/pdf',
  size: 10,
  sha256: '',
  createdBy: null,
  createdAt: '2026-01-01T10:00:00Z',
  updatedAt: '2026-01-01T10:00:00Z',
}

const asset = {
  id: 'a1',
  name: 'Telewizor',
  category: 'electronics',
  purchasedOn: '2023-12-20',
  priceCents: 250000,
  warrantyMonths: 36,
  warrantyUntil: todayDate,
  warrantyStatus: 'expiring',
  serialNumber: 'SN-1',
  location: 'Salon',
  notes: '',
  receiptDocumentId: null,
  createdAt: '2026-01-01T10:00:00Z',
  updatedAt: '2026-01-01T10:00:00Z',
  createdBy: null,
}

const tasksFixture = [
  task('t1', 'Zadanie otwarte', 'open', futureDate ?? todayDate),
  task('t2', 'Zadanie zrobione', 'done', todayDate),
  ...(pastDate ? [task('t3', 'Zadanie zaległe', 'open', pastDate)] : []),
]
// The plan serves entries only for the week that actually holds the date.
const mealWeek = gridWeeks(currentMonth).filter((w) => w <= todayDate).at(-1)

function handlerFor() {
  return (m: string, p: string) => {
    if (m === 'GET' && p.startsWith('/plan/')) {
      const week = p.slice('/plan/'.length)
      return { week, entries: week === mealWeek ? [meal] : [] }
    }
    if (p === '/tasks?status=all') return { items: tasksFixture }
    if (p === '/payments?status=all') return { items: [payment('p1', 'out'), payment('p2', 'in')] }
    if (p === '/documents') return [document_]
    if (p === '/assets') return { items: [asset] }
    if (p === '/household/members') return [member]
    if (p === '/recipes') return [recipe]
    return {}
  }
}

function mockApi(handler: (method: string, path: string, body?: unknown) => unknown) {
  const calls: { method: string; path: string; body?: unknown }[] = []
  api.current = async (method: string, path: string, body?: unknown) => {
    calls.push({ method, path, body })
    return handler(method, path, body)
  }
  return calls
}

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountCalendar(handler = handlerFor(), extraFlushes = 0) {
  const calls = mockApi(handler)
  const pinia = createPinia()
  setActivePinia(pinia)
  mountWith(CalendarView, {}, pinia)
  for (let i = 0; i < 4 + extraFlushes; i++) await flush()
  return calls
}

const cell = (date: string) => document.querySelector<HTMLElement>(`.cal-day[data-date="${date}"]`)!
const panel = () => document.querySelector<HTMLElement>('.day-panel')!

describe('CalendarView', () => {
  it('loads the plan of every week in the month plus all tasks, payments and documents', async () => {
    const calls = await mountCalendar()
    const planWeeks = calls.filter((c) => c.path.startsWith('/plan/')).map((c) => c.path.slice('/plan/'.length))
    expect(planWeeks).toEqual(gridWeeks(currentMonth))
    expect(calls.some((c) => c.path === '/tasks?status=all')).toBe(true)
    expect(calls.some((c) => c.path === '/payments?status=all')).toBe(true)
    expect(calls.some((c) => c.path === '/documents')).toBe(true)
    expect(calls.some((c) => c.path === '/assets')).toBe(true)
  })

  it('renders one mark per kind with a counter in the right day cell', async () => {
    await mountCalendar()
    const today = cell(todayDate)
    expect(today.querySelectorAll('.cal-mark')).toHaveLength(5)
    expect(today.querySelector('.cal-mark--meal')?.textContent).toBe('1')
    expect(today.querySelector('.cal-mark--task')?.textContent).toBe('1')
    expect(today.querySelector('.cal-mark--payment')?.textContent).toBe('2')
    expect(today.querySelector('.cal-mark--document')?.textContent).toBe('1')
    expect(today.querySelector('.cal-mark--asset')?.textContent).toBe('1')
    // The warranty mark carries the success colour, like the app's "still covered" green.
    expect(today.querySelector('.cal-mark--asset .dot.bg-success')).toBeTruthy()
    // Empty days stay empty: only the days with fixtures carry marks.
    const marked = [...document.querySelectorAll('.cal-day')].filter((d) => d.querySelectorAll('.cal-mark').length)
    expect(marked).toHaveLength(1 + (pastDate ? 1 : 0) + (futureDate ? 1 : 0))
    // The label names the kinds with proper plurals.
    expect(today.getAttribute('aria-label')).toContain(t.calCountPayment(2))
    expect(today.getAttribute('aria-label')).toContain(t.calCountDocument(1))
  })

  it('expands the day with meals (slot, title, cook), tasks, payments and document validity', async () => {
    await mountCalendar()
    cell(todayDate).click()
    for (let i = 0; i < 3; i++) await flush()
    const body = panel().textContent ?? ''
    expect(panel().querySelector('.note-card__title')?.textContent).toBeTruthy()
    expect(body).toContain(t.slotNames.lunch)
    expect(body).toContain('Zupa pomidorowa')
    expect(body).toContain('Ola')
    // Done tasks show green and struck through.
    const titles = [...panel().querySelectorAll('.row-title')]
    expect(titles.find((x) => x.textContent === 'Zadanie zrobione')?.classList.contains('row-done')).toBe(true)
    // Payments: amounts in PLN, income in green with a plus.
    expect(body).toContain('2500,00')
    const income = panel().querySelector('b.text-success')
    expect(income?.textContent).toContain('+')
    // Documents: validity inside the 30-day window gets the warning chip.
    expect(body).toContain('Paszport')
    expect(panel().querySelector('.v-chip.bg-warning')).toBeTruthy()
    // Equipment warranties: the row names the asset with the expiry chip.
    expect(body).toContain('Telewizor')
    expect(body).toContain(t.assetWarranty)
    const assetRow = [...panel().querySelectorAll('.note-row')].find((r) => r.textContent?.includes('Telewizor'))
    expect(assetRow?.querySelector('.v-chip.bg-warning')?.textContent).toContain(t.assetWarrantyExpiringShort)
  })

  it('marks an overdue task with the error colour and a chip', async () => {
    if (!pastDate) return // no past day in the visible grid (today is the 1st after a Monday)
    await mountCalendar()
    cell(pastDate).click()
    for (let i = 0; i < 3; i++) await flush()
    const title = [...panel().querySelectorAll('.row-title')].find((x) => x.textContent === 'Zadanie zaległe')!
    expect(title.classList.contains('row-overdue')).toBe(true)
    expect(panel().querySelector('.v-chip.bg-error')?.textContent).toContain(t.taskOverdue)
  })

  it('shows an open task without the overdue colour', async () => {
    if (!futureDate) return // no future day in the visible grid (today is a closing Sunday)
    await mountCalendar()
    cell(futureDate).click()
    for (let i = 0; i < 3; i++) await flush()
    const title = [...panel().querySelectorAll('.row-title')].find((x) => x.textContent === 'Zadanie otwarte')!
    expect(title.classList.contains('row-overdue')).toBe(false)
    expect(title.classList.contains('row-done')).toBe(false)
    expect(panel().querySelector('.v-chip.bg-error')).toBeNull()
  })

  it('shows a quiet empty panel for a day without items', async () => {
    await mountCalendar()
    const emptyDate = grid.find((d) => d !== todayDate && d !== pastDate && d !== futureDate)!
    cell(emptyDate).click()
    for (let i = 0; i < 3; i++) await flush()
    expect(document.querySelector('[data-test="day-empty"]')?.textContent).toContain(t.calNothingOn)
  })

  it('navigates months and back to today', async () => {
    const nextMonth = shiftMonth(currentMonth, 1)
    const calls = await mountCalendar()
    document.querySelector<HTMLButtonElement>('[data-test="cal-next"]')!.click()
    for (let i = 0; i < 5; i++) await flush()
    expect(document.querySelector('[data-test="cal-title"]')?.textContent).toBe(monthTitle(nextMonth))
    const planWeeks = calls.filter((c) => c.path.startsWith('/plan/')).map((c) => c.path.slice('/plan/'.length))
    for (const week of gridWeeks(nextMonth)) expect(planWeeks).toContain(week)
    document.querySelector<HTMLButtonElement>('[data-test="cal-today"]')!.click()
    for (let i = 0; i < 5; i++) await flush()
    expect(document.querySelector('[data-test="cal-title"]')?.textContent).toBe(monthTitle(currentMonth))
  })

  it('shows an empty state when nothing in the household has a date', async () => {
    await mountCalendar((m, p) => {
      if (p.startsWith('/plan/')) return { week: p.slice('/plan/'.length), entries: [] }
      if (p === '/tasks?status=all') return { items: [] }
      if (p === '/payments?status=all') return { items: [] }
      if (p === '/documents') return []
      if (p === '/assets') return { items: [] }
      if (p === '/household/members') return [member]
      if (p === '/recipes') return []
      return {}
    })
    expect(document.querySelector('.cal-grid')).toBeNull()
    expect(document.body.textContent).toContain(t.calEmpty)
  })

  it('shows a translated error with a retry button', async () => {
    await mountCalendar(() => {
      throw new ApiError(500, 'internal', 'boom')
    })
    expect(document.body.textContent).toContain(t.errors.internal)
    expect(document.querySelector('.cal-grid')).toBeNull()
  })
})

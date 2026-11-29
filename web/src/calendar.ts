// Calendar month math shared by the calendar view: full weeks (Mon-Sun) covering a month,
// and the item kinds a day can hold. Dates are local calendar dates (yyyy-mm-dd), like
// everywhere else: compared as plain strings.
import type { Asset, Document, Payment, PlanEntry, Task } from './api/types'
import { intl } from './i18n'
import { isoDate, mondayOf } from './weeks'

// Chip colours come from the theme palette by KIND (never by priority): meals primary, tasks
// info, payments warning, document validity error and equipment warranties success — success
// ("still covered") is the one status hue no other kind claims, the same green the app uses
// for paid/income amounts.
export const CAL_KINDS = ['meal', 'task', 'payment', 'document', 'asset'] as const

export type CalKind = (typeof CAL_KINDS)[number]

export const CAL_KIND_COLOR: Record<CalKind, string> = {
  meal: 'primary',
  task: 'info',
  payment: 'warning',
  document: 'error',
  asset: 'success',
}

// Everything one calendar day holds; keys match the CalKind names so the UI can index by kind.
export interface CalendarDay {
  date: string
  meal: PlanEntry[]
  task: Task[]
  payment: Payment[]
  document: Document[]
  asset: Asset[]
}

function parseMonth(month: string): { y: number; m: number } {
  const [y, m] = month.split('-').map(Number)
  return { y: y || 2000, m: (m || 1) - 1 }
}

function addDays(iso: string, n: number): string {
  const [y, m, d] = iso.split('-').map(Number)
  return isoDate(new Date(y, m - 1, d + n))
}

// "2026-11" shifted by n months, keeping the "YYYY-MM" shape.
export function shiftMonth(month: string, n: number): string {
  const { y, m } = parseMonth(month)
  const total = y * 12 + m + n
  return `${Math.floor(total / 12)}-${String((total % 12) + 1).padStart(2, '0')}`
}

// "Listopad 2026" / "November 2026", capitalised for the page heading.
export function monthTitle(month: string): string {
  const { y, m } = parseMonth(month)
  const s = new Date(y, m, 1).toLocaleDateString(intl, { month: 'long', year: 'numeric' })
  return s.charAt(0).toUpperCase() + s.slice(1)
}

// First and last day of the month, for greying days that belong to the neighbours.
export function monthBounds(month: string): { first: string; last: string } {
  const { y, m } = parseMonth(month)
  return { first: isoDate(new Date(y, m, 1)), last: isoDate(new Date(y, m + 1, 0)) }
}

// All Mondays of the full weeks (Mon-Sun) that overlap the month — 5 or 6 of them. These are
// exactly the weeks whose plan feeds the grid.
export function gridWeeks(month: string): string[] {
  const { y, m } = parseMonth(month)
  const end = mondayOf(new Date(y, m + 1, 0))
  const weeks: string[] = []
  for (let w = mondayOf(new Date(y, m, 1)); w <= end; w = addDays(w, 7)) weeks.push(w)
  return weeks
}

// All days of those weeks, Mondays first: 7 × gridWeeks, in grid order.
export function gridDates(month: string): string[] {
  return gridWeeks(month).flatMap((w) => Array.from({ length: 7 }, (_, i) => addDays(w, i)))
}

// An empty day never renders noise: marks only appear for kinds that have items.
export function countOf(day: CalendarDay, kind: CalKind): number {
  return day[kind].length
}

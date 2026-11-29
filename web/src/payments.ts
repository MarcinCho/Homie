import type { Payment, PaymentCategory, PaymentDirection, PaymentRecurUnit } from './api/types'
import { intl, locale } from './i18n'
import { t } from './messages'
import { isoDate } from './weeks'

export const PAYMENT_CATEGORIES: PaymentCategory[] = [
  'housing', 'utilities', 'subscriptions', 'transport', 'health', 'insurance', 'other',
]

export const PAYMENT_DIRECTIONS: PaymentDirection[] = ['out', 'in']

export const PAYMENT_RECUR_UNITS: PaymentRecurUnit[] = ['month', 'year']

const MONEY_RE = /^\d+(?:[.,]\d{1,2})?$/

// Parses "12,50" or "12.50" (ignoring spaces) into integer grosze/cents; returns null on invalid input.
export function parseCents(raw: string): number | null {
  const clean = raw.replace(/\s+/g, '')
  if (!MONEY_RE.test(clean)) return null
  const normalized = clean.replace(',', '.')
  const [whole, frac = ''] = normalized.split('.')
  const cents = Number(whole) * 100 + Number(frac.padEnd(2, '0'))
  return Number.isSafeInteger(cents) ? cents : null
}

export function centsToInput(cents: number): string {
  const fixed = (cents / 100).toFixed(2)
  return locale === 'en' ? fixed : fixed.replace('.', ',')
}

export function formatPln(cents: number): string {
  return new Intl.NumberFormat(intl, { style: 'currency', currency: 'PLN' }).format(cents / 100)
}

export function isPaymentOverdue(p: Pick<Payment, 'dueDate' | 'status'>, now: Date = new Date()): boolean {
  if (p.status !== 'pending' || !p.dueDate) return false
  return p.dueDate < isoDate(now)
}

export function paymentRecurrenceLabel(interval: number | null, unit: PaymentRecurUnit | null): string {
  if (!interval || !unit) return ''
  if (interval === 1) return t.paymentRecurShort[unit] ?? ''
  return t.paymentRecurEveryN(interval, unit)
}

export function currentMonth(now: Date = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

export function daysFromNowIso(days: number, now: Date = new Date()): string {
  return isoDate(new Date(now.getFullYear(), now.getMonth(), now.getDate() + days))
}

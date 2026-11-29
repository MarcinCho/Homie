import { describe, expect, it } from 'vitest'
import { centsToInput, formatPln, isPaymentOverdue, parseCents, paymentRecurrenceLabel } from './payments'

describe('payments helpers', () => {
  it('parses PLN strings with comma or dot into cents and converts back', () => {
    expect(parseCents('12,50')).toBe(1250)
    expect(parseCents('12.50')).toBe(1250)
    expect(parseCents('1 234,5')).toBe(123450)
    expect(parseCents('100')).toBe(10000)
    expect(parseCents('0')).toBe(0)
    expect(parseCents('-5')).toBeNull()
    expect(parseCents('12,345')).toBeNull()
    expect(parseCents('abc')).toBeNull()
    expect(centsToInput(1250)).toBe('12,50')
  })

  it('formats cents as PLN via Intl', () => {
    const formatted = formatPln(1250)
    expect(formatted).toContain('12,50')
    expect(formatted).toContain('zł')
  })

  it('detects overdue pending payments and formats recurrence', () => {
    const now = new Date(2026, 10, 15)
    expect(isPaymentOverdue({ status: 'pending', dueDate: '2026-11-14' }, now)).toBe(true)
    expect(isPaymentOverdue({ status: 'paid', dueDate: '2026-11-14' }, now)).toBe(false)
    expect(paymentRecurrenceLabel(1, 'month')).toBe('co miesiąc')
    expect(paymentRecurrenceLabel(3, 'month')).toBe('co 3 miesiące')
  })
})

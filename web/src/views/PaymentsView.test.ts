import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import PaymentsView from './PaymentsView.vue'
import { buttonByText, flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
import { t } from '../messages'
import { useNotice } from '../stores/notice'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => api.current(m, p, b),
  ApiError: class extends Error {
    constructor(public status: number, public code: string, message: string, public retryAfter?: number) {
      super(message)
    }
  },
}))

const pendingPayment = {
  id: 'p1',
  title: 'Czynsz',
  direction: 'out',
  amountCents: 245000,
  category: 'housing',
  dueDate: '2020-01-10',
  recurInterval: 1,
  recurUnit: 'month',
  status: 'pending',
  paidOn: null,
  paidBy: null,
  notes: '',
  createdAt: '2026-11-01T10:00:00Z',
  updatedAt: '2026-11-01T10:00:00Z',
  createdBy: 'u1',
}

const summary = {
  inCents: 500000,
  outCents: 245000,
  byCategory: { housing: 245000 },
}

function mockApi(handler: (method: string, path: string, body?: unknown) => unknown) {
  const calls: { method: string; path: string; body?: unknown }[] = []
  api.current = async (method: string, path: string, body?: unknown) => {
    calls.push({ method, path, body })
    return handler(method, path, body)
  }
  return { calls }
}

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountPayments(handler: (method: string, path: string, body?: unknown) => unknown) {
  const rec = mockApi(handler)
  const pinia = createPinia()
  setActivePinia(pinia)
  const w = mountWith(PaymentsView, {}, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return { w, calls: rec.calls, notice: useNotice(pinia) }
}

describe('PaymentsView', () => {
  it('renders summary balance, category breakdown and pending payments', async () => {
    await mountPayments((_m, p) => {
      if (p.startsWith('/payments/summary')) return summary
      if (p.startsWith('/payments')) return { items: [pendingPayment] }
      return {}
    })
    const text = document.body.textContent ?? ''
    expect(text).toContain('5000,00')
    expect(text).toContain('2450,00')
    // Balance: 5000 - 2450 = 2550
    expect(text).toContain('2550,00')
    expect(text).toContain(t.paymentCategories.housing)
    expect(text).toContain('Czynsz')
    expect(text).toContain('co miesiąc')
  })

  it('marks recurring payment as paid and shows notice with next occurrence', async () => {
    let paid = false
    const nextPayment = { ...pendingPayment, id: 'p2', dueDate: '2027-02-10' }
    const { notice } = await mountPayments((m, p) => {
      if (p.startsWith('/payments/summary')) return summary
      if (m === 'GET' && p.startsWith('/payments')) return { items: paid ? [nextPayment] : [pendingPayment] }
      if (m === 'PATCH' && p === '/payments/p1') {
        paid = true
        return { ...pendingPayment, status: 'paid', paidOn: '2026-11-29', next: nextPayment }
      }
      return {}
    })
    buttonByText(t.paymentMarkPaid).click()
    for (let i = 0; i < 6; i++) await flush()

    expect(paid).toBe(true)
    expect(notice.text).toContain('2450,00')
    expect(notice.text).toContain('2027')
  })

  it('filters upcoming 7 days and overdue payments', async () => {
    const { calls } = await mountPayments((_m, p) => {
      if (p.startsWith('/payments/summary')) return summary
      if (p.startsWith('/payments')) return { items: [pendingPayment] }
      return {}
    })
    const switches = [...document.querySelectorAll<HTMLInputElement>('.payment-filters input[type="checkbox"]')]
    expect(switches).toHaveLength(2)
    switches[0].click()
    for (let i = 0; i < 4; i++) await flush()
    expect(calls.some((c) => c.path.includes('due_before='))).toBe(true)

    switches[1].click()
    for (let i = 0; i < 4; i++) await flush()
    expect(calls.some((c) => c.path.includes('overdue=true'))).toBe(true)
  })

  it('shows translated API error', async () => {
    await mountPayments((_m, p) => {
      if (p.startsWith('/payments/summary')) return summary
      throw new ApiError(500, 'internal', 'boom')
    })
    expect(document.body.textContent).toContain(t.errors.internal)
  })
})

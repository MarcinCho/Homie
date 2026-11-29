import { defineStore } from 'pinia'
import { api } from '../api/client'
import type {
  Payment,
  PaymentCategory,
  PaymentDirection,
  PaymentRecurUnit,
  PaymentStatus,
  PaymentSummary,
} from '../api/types'

export interface PaymentFilters {
  status?: PaymentStatus | 'all'
  direction?: PaymentDirection | ''
  category?: PaymentCategory | ''
  dueBefore?: string
  overdue?: boolean
}

export interface PaymentInput {
  title: string
  direction: PaymentDirection
  amountCents: number
  category?: PaymentCategory
  dueDate?: string | null
  recurInterval?: number | null
  recurUnit?: PaymentRecurUnit | null
  notes?: string
}

function query(f: PaymentFilters): string {
  const parts: string[] = []
  if (f.status) parts.push(`status=${encodeURIComponent(f.status)}`)
  if (f.direction) parts.push(`direction=${encodeURIComponent(f.direction)}`)
  if (f.category) parts.push(`category=${encodeURIComponent(f.category)}`)
  if (f.dueBefore) parts.push(`due_before=${encodeURIComponent(f.dueBefore)}`)
  if (f.overdue) parts.push('overdue=true')
  return parts.length ? `?${parts.join('&')}` : ''
}

export const usePayments = defineStore('payments', {
  state: () => ({
    items: [] as Payment[],
    loaded: false,
    summary: null as PaymentSummary | null,
  }),
  actions: {
    async load(filters: PaymentFilters = { status: 'pending' }) {
      const res = await api<{ items: Payment[] }>('GET', `/payments${query(filters)}`)
      this.items = res.items ?? []
      this.loaded = true
    },
    async loadSummary(month: string) {
      this.summary = await api<PaymentSummary>('GET', `/payments/summary?month=${encodeURIComponent(month)}`)
    },
    async create(input: PaymentInput): Promise<Payment> {
      return api<Payment>('POST', '/payments', input)
    },
    async update(id: string, patch: Partial<PaymentInput> & { status?: PaymentStatus; paidOn?: string }): Promise<Payment> {
      return api<Payment>('PATCH', `/payments/${encodeURIComponent(id)}`, patch)
    },
    async markPaid(id: string, paidOn?: string): Promise<Payment> {
      return this.update(id, paidOn ? { status: 'paid', paidOn } : { status: 'paid' })
    },
    async markSkipped(id: string): Promise<Payment> {
      return this.update(id, { status: 'skipped' })
    },
    async markPending(id: string): Promise<Payment> {
      return this.update(id, { status: 'pending' })
    },
    async remove(id: string) {
      await api('DELETE', `/payments/${encodeURIComponent(id)}`)
      this.items = this.items.filter((item) => item.id !== id)
    },
  },
})

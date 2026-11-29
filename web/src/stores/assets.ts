import { defineStore } from 'pinia'
import { api } from '../api/client'
import type { Asset, AssetCategory } from '../api/types'

export interface AssetFilters {
  q?: string
  category?: AssetCategory | ''
  warrantyExpiringWithin?: number
}

// What the add/edit form holds. The two warranty modes are mutually exclusive by
// construction: months and until never arrive together (the server would 422 them).
export interface AssetInput {
  name: string
  category?: AssetCategory
  purchasedOn?: string | null
  priceCents?: number | null
  warrantyMonths?: number | null
  warrantyUntil?: string | null
  serialNumber?: string | null
  location?: string | null
  notes?: string
  receiptDocumentId?: string | null
}

function query(f: AssetFilters): string {
  const parts: string[] = []
  const q = f.q?.trim()
  if (q) parts.push(`q=${encodeURIComponent(q)}`)
  if (f.category) parts.push(`category=${encodeURIComponent(f.category)}`)
  if (f.warrantyExpiringWithin !== undefined) parts.push(`warranty_expiring_within=${f.warrantyExpiringWithin}`)
  return parts.length ? `?${parts.join('&')}` : ''
}

export const useAssets = defineStore('assets', {
  state: () => ({ items: [] as Asset[], loaded: false }),
  actions: {
    async load(filters: AssetFilters = {}) {
      const res = await api<{ items: Asset[] }>('GET', `/assets${query(filters)}`)
      this.items = res.items ?? []
      this.loaded = true
    },
    async create(input: AssetInput): Promise<Asset> {
      return api<Asset>('POST', '/assets', input)
    },
    // The patch is partial by contract: warranty clearing and recomputation (e.g. after a
    // purchasedOn change) happen server-side.
    async update(id: string, patch: Partial<AssetInput>): Promise<Asset> {
      return api<Asset>('PATCH', `/assets/${encodeURIComponent(id)}`, patch)
    },
    async remove(id: string) {
      await api('DELETE', `/assets/${encodeURIComponent(id)}`)
      this.items = this.items.filter((item) => item.id !== id)
    },
  },
})

// Labels and warranty chips for the household inventory (module "Sprzęty"). The warranty
// status itself is computed by the server; the helpers only translate it into wording and
// theme colours, the same way documents.ts handles validity.
import type { Asset, AssetCategory, WarrantyStatus } from './api/types'
import { t } from './messages'
import { shortDate } from './polish'

export const ASSET_CATEGORIES: AssetCategory[] = [
  'electronics', 'appliance', 'furniture', 'garden', 'vehicle', 'hobby', 'other',
]

// The window the server counts "expiring" in; the list filter and the dashboard ask for it.
export const WARRANTY_EXPIRING_DAYS = 30

// One chip per warranty status: "gwarancja do 20.12.2029" neutral, "kończy się <data>"
// warning, "po gwarancji" error — and no chip at all without a warranty.
export function warrantyChip(
  asset: Pick<Asset, 'warrantyStatus' | 'warrantyUntil'>,
  now: Date = new Date(),
): { text: string; color: string | undefined } {
  const status: WarrantyStatus = asset.warrantyStatus
  if (status === 'none' || !asset.warrantyUntil) return { text: '', color: undefined }
  if (status === 'expired') return { text: t.assetWarrantyExpired, color: 'error' }
  const date = shortDate(asset.warrantyUntil, now)
  if (status === 'expiring') return { text: `${t.assetWarrantyExpiringShort} ${date}`, color: 'warning' }
  return { text: `${t.assetWarrantyTo} ${date}`, color: undefined }
}

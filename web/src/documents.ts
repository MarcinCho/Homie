// Validity windows and category codes for documents, shared by the list and the detail view.
// Dates are local calendar dates (yyyy-mm-dd), like in the pantry: compare as plain strings.
import type { Document, DocumentCategory } from './api/types'
import { intl } from './i18n'
import { t } from './messages'
import { shortDate } from './polish'
import { isoDate } from './weeks'

// Codes of the API contract (docs/api.md), labels come from the dictionaries.
export const DOCUMENT_CATEGORIES: DocumentCategory[] = [
  'identity', 'property', 'vehicle', 'insurance', 'warranty', 'health', 'contract', 'other',
]

export const EXPIRING_DAYS = 30

export type Validity = 'expired' | 'soon' | 'ok'

// validUntil is a local calendar date; expired means strictly before today, soon means within
// the next 30 days (the reminder window of the vault). No date means "no validity".
export function validityOf(doc: Pick<Document, 'validUntil'>, now: Date = new Date()): Validity | null {
  if (!doc.validUntil) return null
  const today = isoDate(now)
  const limit = isoDate(new Date(now.getFullYear(), now.getMonth(), now.getDate() + EXPIRING_DAYS))
  if (doc.validUntil < today) return 'expired'
  if (doc.validUntil <= limit) return 'soon'
  return 'ok'
}

// Chip daty ważności: „do 12 gru" albo „po terminie 12 gru" plus kolor okna
// (error po terminie, warning w ciągu 30 dni). Jedna wersja dla listy, widoku
// i pulpitu — wcześniej trzy widoki trzymały własne kopie tego formatowania.
export function validityChip(
  doc: Pick<Document, 'validUntil'>,
  now: Date = new Date(),
): { text: string; color: string | undefined } {
  if (!doc.validUntil) return { text: '', color: undefined }
  const v = validityOf(doc, now)
  const prefix = v === 'expired' ? t.documentExpired : t.documentValidToShort
  return {
    text: `${prefix} ${shortDate(doc.validUntil, now)}`,
    color: v === 'expired' ? 'error' : v === 'soon' ? 'warning' : undefined,
  }
}

// 12345 → "12 kB", 5 000 000 → "4,8 MB" (or "4.8 MB" in English, via Intl).
export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const units = ['kB', 'MB', 'GB']
  let value = bytes / 1024
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return `${value.toLocaleString(intl, { maximumFractionDigits: 1 })} ${units[unit]}`
}

// Pobranie: link z blobem uruchamia pobieranie pod oryginalną nazwą pliku.
export function saveDownload({ blob, filename }: { blob: Blob; filename: string }): void {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

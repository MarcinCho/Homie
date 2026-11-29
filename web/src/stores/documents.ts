import { defineStore } from 'pinia'
import { api, downloadFile, upload } from '../api/client'
import type { Document, DocumentCategory } from '../api/types'

// List filters straight from the API contract (docs/api.md, "Dokumenty (Sejf)").
export interface DocumentFilters {
  q?: string
  category?: DocumentCategory | ''
  expiring?: boolean
}

// What the add/edit form holds. In edit mode the file stays as it is (the API has no replacement),
// so file is set only for a new document.
export interface DocumentDraft {
  file: File | null
  title: string
  category: DocumentCategory | ''
  issuer: string
  number: string
  issuedOn: string
  validFrom: string
  validUntil: string
  notes: string
  tags: string[]
  sensitive: boolean
}

export function emptyDraft(): DocumentDraft {
  return {
    file: null,
    title: '',
    category: '',
    issuer: '',
    number: '',
    issuedOn: '',
    validFrom: '',
    validUntil: '',
    notes: '',
    tags: [],
    sensitive: false,
  }
}

// multipart form values: present fields only; booleans as "true"/"false", tags comma-separated.
export function draftToForm(d: DocumentDraft): FormData {
  const form = new FormData()
  if (d.file) form.append('file', d.file)
  const set = (name: string, value: string) => {
    if (value.trim() !== '') form.append(name, value.trim())
  }
  set('title', d.title)
  if (d.category) form.append('category', d.category)
  set('issuer', d.issuer)
  set('number', d.number)
  set('issuedOn', d.issuedOn)
  set('validFrom', d.validFrom)
  set('validUntil', d.validUntil)
  set('notes', d.notes)
  if (d.tags.length) form.append('tags', d.tags.join(','))
  form.append('sensitive', d.sensitive ? 'true' : 'false')
  return form
}

// PATCH body: only the fields the edit view manages; an empty date clears it (API contract).
export function draftToPatch(d: DocumentDraft): Record<string, unknown> {
  return {
    title: d.title,
    category: d.category,
    issuer: d.issuer,
    number: d.number,
    issuedOn: d.issuedOn,
    validFrom: d.validFrom,
    validUntil: d.validUntil,
    notes: d.notes,
    tags: d.tags,
  }
}

function query(filters: DocumentFilters): string {
  const parts: string[] = []
  const q = filters.q?.trim()
  if (q) parts.push(`q=${encodeURIComponent(q)}`)
  if (filters.category) parts.push(`category=${encodeURIComponent(filters.category)}`)
  if (filters.expiring) parts.push('expiring_within=30')
  return parts.length ? `?${parts.join('&')}` : ''
}

export const useDocuments = defineStore('documents', {
  state: () => ({ items: [] as Document[], loaded: false, error: '' }),
  actions: {
    async load(filters: DocumentFilters = {}) {
      this.items = await api<Document[]>('GET', `/documents${query(filters)}`)
      this.loaded = true
    },
    // Sejf disk usage against the household quota; quotaBytes is null when no quota is set.
    async usage(): Promise<{ filesBytes: number; quotaBytes: number | null }> {
      return api('GET', '/household/usage')
    },
    async get(id: string): Promise<Document> {
      return api<Document>('GET', `/documents/${encodeURIComponent(id)}`)
    },
    async save(draft: DocumentDraft): Promise<Document> {
      const doc = await upload<Document>('/documents', draftToForm(draft))
      this.loaded = false // the list must include the new document next time
      return doc
    },
    // sensitive goes only when the caller passes it (admins): a member never touches the flag.
    async update(id: string, draft: DocumentDraft, sensitive?: boolean): Promise<Document> {
      const patch = draftToPatch(draft)
      if (sensitive !== undefined) patch.sensitive = sensitive
      return api<Document>('PATCH', `/documents/${encodeURIComponent(id)}`, patch)
    },
    async remove(id: string) {
      await api('DELETE', `/documents/${encodeURIComponent(id)}`)
      this.items = this.items.filter((d) => d.id !== id)
    },
    async file(id: string) {
      return downloadFile(`/documents/${encodeURIComponent(id)}/file`)
    },
  },
})

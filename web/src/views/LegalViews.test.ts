import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h, type Component } from 'vue'
import { VApp } from 'vuetify/components'
import TermsView from './TermsView.vue'
import PrivacyView from './PrivacyView.vue'
import { flush, mountWith } from '../test/mount'
import { t } from '../messages'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => api.current(m, p, b),
  upload: vi.fn(async () => ({})),
  setCsrfToken: vi.fn(),
  downloadFile: vi.fn(async () => ({ blob: new Blob(), filename: 'x' })),
  ApiError: class extends Error {},
}))

afterEach(() => {
  document.body.innerHTML = ''
})

// Vuetify layout components need a v-app around them.
function mount(comp: Component) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const Shell = defineComponent({ render: () => h(VApp, () => h(comp)) })
  mountWith(Shell, {}, pinia)
  return flush()
}

describe('Static legal pages', () => {
  it('renders the terms with all its points', async () => {
    await mount(TermsView)
    const text = document.body.textContent ?? ''
    expect(text).toContain(t.termsTitle)
    for (const p of t.termsPoints) {
      expect(text).toContain(p.title)
      expect(text).toContain(p.text)
    }
  })

  it('renders the privacy policy with all its points', async () => {
    await mount(PrivacyView)
    const text = document.body.textContent ?? ''
    expect(text).toContain(t.privacyTitle)
    for (const p of t.privacyPoints) {
      expect(text).toContain(p.title)
      expect(text).toContain(p.text)
    }
  })
})

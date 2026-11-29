import { afterEach } from 'vitest'
import { enableAutoUnmount } from '@vue/test-utils'

enableAutoUnmount(afterEach)

// jsdom lacks a few browser APIs Vuetify uses while mounting.
class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= ResizeObserverStub as unknown as typeof ResizeObserver
if (!window.matchMedia)
  window.matchMedia = (q: string) =>
    ({ matches: false, media: q, onchange: null, addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {}, dispatchEvent: () => false }) as MediaQueryList
if (!('visualViewport' in globalThis)) {
  const vv = { width: 1024, height: 768, offsetLeft: 0, offsetTop: 0, pageLeft: 0, pageTop: 0, scale: 1, addEventListener() {}, removeEventListener() {} }
  Object.defineProperty(globalThis, 'visualViewport', { value: vv, configurable: true })
}

// Node 25 exposes a stub globalThis.localStorage whose methods throw/are missing without --localstorage-file.
if (typeof globalThis.localStorage?.getItem !== 'function') {
  const mem = new Map<string, string>()
  const storage: Storage = {
    get length() { return mem.size },
    clear() { mem.clear() },
    getItem(k: string) { return mem.get(String(k)) ?? null },
    key(i: number) { return Array.from(mem.keys())[i] ?? null },
    removeItem(k: string) { mem.delete(String(k)) },
    setItem(k: string, v: string) { mem.set(String(k), String(v)) },
  }
  Object.defineProperty(globalThis, 'localStorage', { value: storage, configurable: true })
}

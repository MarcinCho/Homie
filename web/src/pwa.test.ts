import { describe, expect, it } from 'vitest'
import html from '../index.html?raw'
import manifestText from '../public/manifest.webmanifest?raw'
import sw from '../public/sw.js?raw'
import main from './main.ts?raw'
import { PALETTES } from './theme'

const manifest = JSON.parse(manifestText)

// Served paths ("/icon-192.png") of the files in public/; only the names are needed, nothing is loaded.
const served = new Set(Object.keys(import.meta.glob('../public/*')).map((p) => p.replace('../public', '')))

describe('installable app (PWA)', () => {
  it('links the manifest and the iOS home screen tags', () => {
    expect(html).toContain('<link rel="manifest" href="/manifest.webmanifest" />')
    expect(html).toContain('<link rel="apple-touch-icon" href="/apple-touch-icon.png" />')
    expect(html).toContain('name="apple-mobile-web-app-capable" content="yes"')
    expect(html).toContain('name="apple-mobile-web-app-title" content="Homie"')
  })

  it('lets the page reach under the iPhone home bar, which the shell pads with safe-area insets', () => {
    expect(html).toMatch(/name="viewport" content="[^"]*viewport-fit=cover/)
  })

  it('opens standalone at the app root', () => {
    expect(manifest.name).toBe('Homie')
    expect(manifest.display).toBe('standalone')
    expect(manifest.start_url).toBe('/')
    expect(manifest.scope).toBe('/')
  })

  it('starts on the default palette background, so the splash matches the first screen', () => {
    const light = PALETTES.find((p) => p.id === 'homie')!.light.colors as Record<string, string>
    expect(manifest.background_color.toUpperCase()).toBe(light.background.toUpperCase())
  })

  it('ships every icon it lists, a maskable one and the iOS touch icon', () => {
    // sizes are fixed by the Inkscape commands in web/icons/README.md
    for (const icon of manifest.icons as { src: string }[]) expect(served.has(icon.src), icon.src).toBe(true)
    expect(manifest.icons.some((i: { purpose: string }) => i.purpose === 'maskable')).toBe(true)
    expect(served.has('/apple-touch-icon.png')).toBe(true)
  })

  it('ships a service worker that shows push notifications and opens the app on click', () => {
    expect(served.has('/sw.js')).toBe(true)
    // Push payloads arrive as JSON (title + body) and use the existing icon.
    expect(sw).toContain("addEventListener('push'")
    expect(sw).toContain('showNotification')
    expect(sw).toContain("'/icon-192.png'")
    // A click brings the app up: focus an open window or open the root.
    expect(sw).toContain("addEventListener('notificationclick'")
    expect(sw).toContain("openWindow('/')")
  })

  it('registers the worker only where service workers exist, so tests and old browsers stay quiet', () => {
    expect(main).toContain("'serviceWorker' in navigator")
    expect(main).toContain("register('/sw.js')")
  })
})

// Homie service worker: only push notifications — the app always needs fresh data, so nothing
// is cached. Registered from main.ts when the browser supports service workers at all.
self.addEventListener('push', (event) => {
  let title = 'Homie'
  let body = ''
  try {
    const data = event.data ? event.data.json() : {}
    if (data.title) title = data.title
    if (data.body) body = data.body
  } catch {
    // a plain-text or broken payload still deserves a notification
  }
  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      icon: '/icon-192.png',
      badge: '/icon-192.png',
      tag: 'homie-reminder',
    }),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  event.waitUntil(
    (async () => {
      const all = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
      for (const client of all) {
        if ('focus' in client) return client.focus()
      }
      return self.clients.openWindow('/')
    })(),
  )
})

// Reminders and push notifications (calendar reminders): the frozen API contract lives here so
// the account view and tests share one shape.
import { api } from './api/client'

// Shape of GET /me/reminders and of the PUT response.
export interface ReminderSettings {
  enabled: boolean
  hour: number // 0-23
  // base64url public key from the server; empty when push is not configured.
  vapidPublicKey: string
  pushActive: boolean
}

export function loadReminderSettings(): Promise<ReminderSettings> {
  return api<ReminderSettings>('GET', '/me/reminders')
}

export function saveReminderSettings(enabled: boolean, hour: number): Promise<ReminderSettings> {
  return api<ReminderSettings>('PUT', '/me/reminders', { enabled, hour })
}

// VAPID keys travel as base64url (RFC 4648 §5) without padding; pushManager.subscribe wants the
// raw bytes, so rebuild them (missing padding included).
export function vapidKeyToBytes(key: string): Uint8Array {
  const padded = key + '='.repeat((4 - (key.length % 4)) % 4)
  const raw = atob(padded.replace(/-/g, '+').replace(/_/g, '/'))
  const out = new Uint8Array(raw.length)
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}

// "18:00" for the hour picker.
export function hourLabel(h: number): string {
  return `${String(h).padStart(2, '0')}:00`
}

// A subscription is exactly what pushManager.subscribe(...).toJSON() returns; the POST body.
export interface PushSubscriptionJson {
  endpoint: string
  keys: { p256dh: string; auth: string }
}

export function postPushSubscription(sub: PushSubscriptionJson): Promise<void> {
  return api<void>('POST', '/me/push-subscription', sub)
}

// Idempotent: the server ignores an endpoint it does not know.
export function deletePushSubscription(endpoint: string): Promise<void> {
  return api<void>('DELETE', `/me/push-subscription?endpoint=${encodeURIComponent(endpoint)}`)
}

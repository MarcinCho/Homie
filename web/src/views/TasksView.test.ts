import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import TasksView from './TasksView.vue'
import { flush, mountWith } from '../test/mount'
import { ApiError } from '../api/client'
import { t } from '../messages'
import { useNotice } from '../stores/notice'

const api = vi.hoisted(() => ({ current: (async () => ({})) as (m: string, p: string, b?: unknown) => Promise<unknown> }))
vi.mock('../api/client', () => ({
  api: (m: string, p: string, b?: unknown) => api.current(m, p, b),
  ApiError: class extends Error {
    constructor(public status: number, public code: string, message: string, public retryAfter?: number) {
      super(message)
    }
  },
}))

const members = [
  { id: 'u1', displayName: 'Ola' },
  { id: 'u2', displayName: 'Jan' },
]

const openTask = {
  id: 't1',
  title: 'Wynieść śmieci',
  description: 'Segregowane',
  assigneeId: 'u1',
  dueDate: '2020-01-01',
  priority: 'high',
  category: 'chores',
  recurrenceInterval: 1,
  recurrenceUnit: 'week',
  status: 'open',
  doneAt: null,
  doneBy: null,
  createdAt: '2026-11-01T10:00:00Z',
  updatedAt: '2026-11-01T10:00:00Z',
  createdBy: 'u1',
}

function mockApi(handler: (method: string, path: string, body?: unknown) => unknown) {
  const calls: { method: string; path: string; body?: unknown }[] = []
  api.current = async (method: string, path: string, body?: unknown) => {
    calls.push({ method, path, body })
    return handler(method, path, body)
  }
  return { calls }
}

afterEach(() => {
  document.body.innerHTML = ''
})

async function mountTasks(handler: (method: string, path: string, body?: unknown) => unknown) {
  const rec = mockApi(handler)
  const pinia = createPinia()
  setActivePinia(pinia)
  const w = mountWith(TasksView, {}, pinia)
  for (let i = 0; i < 4; i++) await flush()
  return { w, calls: rec.calls, notice: useNotice(pinia) }
}

describe('TasksView', () => {
  it('renders task list with assignee, overdue highlight, category and recurrence', async () => {
    await mountTasks((_m, p) => {
      if (p.startsWith('/tasks')) return { items: [openTask] }
      if (p === '/household/members') return members
      return {}
    })
    const row = document.querySelector('.note-row')!
    expect(row.textContent).toContain('Wynieść śmieci')
    expect(row.textContent).toContain(t.taskCategories.chores)
    expect(row.textContent).toContain('Ola')
    expect(row.textContent).toContain('co tydzień')
    expect(row.querySelector('.v-chip.bg-error, .v-chip.text-error')).toBeTruthy()
  })

  it('completes a recurring task and shows the next instance after refresh', async () => {
    let completed = false
    const nextTask = { ...openTask, id: 't2', dueDate: '2027-02-01' }
    const { notice } = await mountTasks((m, p) => {
      if (m === 'GET' && p.startsWith('/tasks')) return { items: completed ? [nextTask] : [openTask] }
      if (p === '/household/members') return members
      if (m === 'PATCH' && p === '/tasks/t1') {
        completed = true
        return { ...openTask, status: 'done', doneAt: '2026-11-29T12:00:00Z' }
      }
      return {}
    })
    const doneBtn = document.querySelector<HTMLButtonElement>(`button[aria-label="${t.taskMarkDone}: ${openTask.title}"]`)!
    doneBtn.click()
    for (let i = 0; i < 6; i++) await flush()

    expect(completed).toBe(true)
    expect(document.body.textContent).toContain('2027')
    expect(notice.text).toContain('2027')
  })

  it('filters by status done and shows completion details', async () => {
    const doneTask = { ...openTask, id: 't3', status: 'done', doneAt: '2026-11-20T10:00:00Z', doneBy: 'u2' }
    const { calls } = await mountTasks((_m, p) => {
      if (p === '/household/members') return members
      if (p.includes('status=done')) return { items: [doneTask] }
      return { items: [openTask] }
    })
    const doneChip = [...document.querySelectorAll<HTMLElement>('.task-status .v-chip')].find(
      (c) => c.textContent?.trim() === t.taskStatuses.done,
    )!
    doneChip.click()
    for (let i = 0; i < 4; i++) await flush()

    expect(calls.some((c) => c.path === '/tasks?status=done')).toBe(true)
    expect(document.body.textContent).toContain(t.taskDoneOn)
    expect(document.body.textContent).toContain('Jan')
  })

  it('shows translated API error', async () => {
    await mountTasks((_m, p) => {
      if (p === '/household/members') return members
      throw new ApiError(403, 'forbidden', 'nope')
    })
    expect(document.body.textContent).toContain(t.errors.forbidden)
  })
})

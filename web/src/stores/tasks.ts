import { defineStore } from 'pinia'
import { api } from '../api/client'
import type { Task, TaskCategory, TaskPriority, TaskRecurrenceUnit, TaskStatus } from '../api/types'

export interface TaskFilters {
  status?: TaskStatus | 'all'
  assigneeId?: string
  category?: TaskCategory | ''
  dueBefore?: string
  overdue?: boolean
}

export interface TaskInput {
  title: string
  description?: string
  assigneeId?: string | null
  dueDate?: string | null
  priority?: TaskPriority
  category?: TaskCategory
  recurrenceInterval?: number | null
  recurrenceUnit?: TaskRecurrenceUnit | null
}

function query(f: TaskFilters): string {
  const parts: string[] = []
  if (f.status) parts.push(`status=${encodeURIComponent(f.status)}`)
  if (f.assigneeId) parts.push(`assignee_id=${encodeURIComponent(f.assigneeId)}`)
  if (f.category) parts.push(`category=${encodeURIComponent(f.category)}`)
  if (f.dueBefore) parts.push(`due_before=${encodeURIComponent(f.dueBefore)}`)
  if (f.overdue) parts.push('overdue=true')
  return parts.length ? `?${parts.join('&')}` : ''
}

export const useTasks = defineStore('tasks', {
  state: () => ({ items: [] as Task[], loaded: false }),
  actions: {
    async load(filters: TaskFilters = { status: 'open' }) {
      const res = await api<{ items: Task[] }>('GET', `/tasks${query(filters)}`)
      this.items = res.items ?? []
      this.loaded = true
    },
    async create(input: TaskInput): Promise<Task> {
      return api<Task>('POST', '/tasks', input)
    },
    async update(id: string, patch: Partial<TaskInput> & { status?: TaskStatus }): Promise<Task> {
      return api<Task>('PATCH', `/tasks/${encodeURIComponent(id)}`, patch)
    },
    async complete(id: string): Promise<Task> {
      return this.update(id, { status: 'done' })
    },
    async reopen(id: string): Promise<Task> {
      return this.update(id, { status: 'open' })
    },
    async remove(id: string) {
      await api('DELETE', `/tasks/${encodeURIComponent(id)}`)
      this.items = this.items.filter((item) => item.id !== id)
    },
  },
})

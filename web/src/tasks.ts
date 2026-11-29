import type { Task, TaskCategory, TaskPriority, TaskRecurrenceUnit } from './api/types'
import { t } from './messages'
import { isoDate } from './weeks'

export const TASK_CATEGORIES: TaskCategory[] = ['chores', 'paperwork', 'maintenance', 'shopping', 'other']

export const TASK_PRIORITIES: TaskPriority[] = ['low', 'normal', 'high']

export const TASK_RECURRENCE_UNITS: TaskRecurrenceUnit[] = ['day', 'week', 'month']

export function isTaskOverdue(task: Pick<Task, 'dueDate' | 'status'>, now: Date = new Date()): boolean {
  if (task.status !== 'open' || !task.dueDate) return false
  return task.dueDate < isoDate(now)
}

export function taskRecurrenceLabel(interval: number | null, unit: TaskRecurrenceUnit | null): string {
  if (!interval || !unit) return ''
  if (interval === 1) return t.taskRecurrenceShort[unit] ?? ''
  return t.taskRecurrenceEveryN(interval, unit)
}

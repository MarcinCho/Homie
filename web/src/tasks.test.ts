import { describe, expect, it } from 'vitest'
import { isTaskOverdue, taskRecurrenceLabel } from './tasks'

describe('tasks helpers', () => {
  it('marks open tasks with past due dates as overdue', () => {
    const now = new Date(2026, 10, 15) // 2026-11-15
    expect(isTaskOverdue({ status: 'open', dueDate: '2026-11-14' }, now)).toBe(true)
    expect(isTaskOverdue({ status: 'open', dueDate: '2026-11-15' }, now)).toBe(false)
    expect(isTaskOverdue({ status: 'done', dueDate: '2026-11-10' }, now)).toBe(false)
    expect(isTaskOverdue({ status: 'open', dueDate: null }, now)).toBe(false)
  })

  it('formats recurrence labels', () => {
    expect(taskRecurrenceLabel(1, 'week')).toBe('co tydzień')
    expect(taskRecurrenceLabel(2, 'week')).toBe('co 2 tygodnie')
    expect(taskRecurrenceLabel(null, null)).toBe('')
  })
})

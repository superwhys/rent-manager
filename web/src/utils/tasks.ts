import type { Task } from '@/types/home'

export function taskRoute(t: Task) {
  const query = { unit_id: t.unit_id, tenant_id: t.tenant_id, room_id: t.room_id }
  if (t.kind === 'checkout' || t.kind === 'expiry' || t.kind === 'deposit')
    return { path: '/tenants', query }
  if (t.kind === 'read')
    return {
      path: '/utilities',
      query: { ...query, date: t.date, month: t.date.slice(0, 7), missing: '1' },
    }
  if (t.kind === 'issue')
    return {
      path: '/bills',
      query: { ...query, date: t.date, month: t.date.slice(0, 7), generate: '1' },
    }
  if (t.bill_id) return { path: '/bills', query: { ...query, all: '1', bill_id: t.bill_id } }
  return { path: '/bills', query: { ...query, account: '1', all: '1' } }
}

export function groupedTasks(rows: Task[]) {
  const households = new Map<number, { first: Task; rows: Task[] }>()
  for (const task of rows) {
    const group = households.get(task.tenant_id) ?? { first: task, rows: [] as Task[] }
    group.rows.push(task)
    households.set(task.tenant_id, group)
  }
  return Array.from(households.values())
}

export function dueByUnit(rows: Task[]) {
  const result = new Map<number, { read: number; rent: number }>()
  for (const { first, rows: list } of groupedTasks(rows)) {
    const value = result.get(first.unit_id) ?? { read: 0, rent: 0 }
    if (list.some((t) => t.kind === 'read' && t.missing)) value.read++
    if (list.some((t) => t.fees?.includes('RENT') && ['issue', 'read', 'collect'].includes(t.kind)))
      value.rent++
    result.set(first.unit_id, value)
  }
  return result
}

export function debtByRoom(rows: Task[]) {
  const result = new Map<number, number>()
  for (const row of rows) {
    if (row.kind === 'collect' && !row.archived && row.amount)
      result.set(row.room_id, (result.get(row.room_id) ?? 0) + row.amount)
  }
  return result
}

import { request } from '@/api/request'
import type { HomeSummary, Report } from '@/types/home'

export const getHomeSummary = () => request<HomeSummary>('/home')

export const getReport = (period_month: string, unit_id?: number, signal?: AbortSignal) =>
  request<Report>('/home/report', { query: { period_month, unit_id }, signal })

export const getTasks = (
  query: {
    kind?: string
    fee_kind?: string
    group_by_lease?: boolean
    unit_id?: number
    from_date?: string
    to_date?: string
    limit?: number
    offset?: number
  },
  signal?: AbortSignal,
) => request<import('@/types/home').TaskPage>('/home/tasks', { query, signal })

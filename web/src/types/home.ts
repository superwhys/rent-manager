export interface MonthlyTotals {
  income: number
  refunded: number
  net_income: number
  deposit_in: number
  deposit_out: number
  credit: number
  overdue: number
  unissued: number
  expected: number
  period_month: string
  base_rent: number
  meter_fee: number
  fixed_fee: number
  received: number
  unpaid: number
  paid_count: number
  unpaid_count: number
}

export interface Report {
  deposit_units: number
  cash?: CashEntry[]
  unit_count: number
  months: MonthlyTotals[]
}

export interface HomeSummary {
  tasks: TaskPage
  report: Report
  lease_alerts: { unit_id: number; unit_name: string; count: number }[]
  room_unit_count: number
  building_room_summary: {
    building_count: number
    room_count: number
    rented_room_count: number
    vacant_room_count: number
  }
  income_amount: string
  income_decimal: string
  monthly_growth: string
  current_month: string
  stats: { value: string; label: string; tone: string }[]
  todos: {
    unit_id: number
    period_month: string
    title: string
    description: string
    tag: string
  }[]
}

export interface CashEntry {
  id: number
  tenant_id: number
  unit_id: number
  unit_name: string
  room_id: number
  room_no?: string
  date: string
  channel: string
  income: number
  deposit: number
  actor_id: string
}
export interface Task {
  fees?: string[]
  missing?: number
  settled?: number
  floor?: number
  unit_id: number
  unit_name: string
  tenant_id: number
  room_id: number
  room_no?: string
  name?: string
  phone?: string
  date: string
  kind: string
  description: string
  amount?: number
  bill_id?: number
  overdue_days?: number
  follow_up_date?: string
  archived: boolean
}
export interface TaskPage {
  lease_count: number
  overdue_count: number
  reading_units: number
  today_missing: number
  rows: Task[]
  total: number
  today_count: number
  missing: number
  unissued: number
  overdue: number
  overdue_leases: number
  longest: number
  deposits: number
  credit: number
  pending_count: number
  pending_refund: number
}

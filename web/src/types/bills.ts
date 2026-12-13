import type { MeterReadingLine } from '@/types/readings'
import type { Charge } from '@/types/tenants'

export type BillStatus = 'UNPAID' | 'PAID' | 'CANCELLED'
export type BillFilter = 'UNPAID' | 'PAID' | ''

export interface RentBill {
  id: number
  tenant_id: number
  version: number
  room_no?: string
  room_id: number
  period_month: string
  scheduled_date: string
  replaces_id?: number
  base_rent: number
  meter_fee: number
  fixed_fee: number
  total_amount: number
  settled_amount: number
  balance: number
  credit: number
  status: BillStatus
  paid_at?: string
  remark?: string
  created_at: string
  updated_at: string
}

export interface BillLine extends Charge {
  reading?: MeterReadingLine
}
export interface BillItem {
  id: number
  original: BillLine
  amount: number
  settled: number
  waived: boolean
  adjustments: { at: string; reason: string; delta: number; basis?: BillLine }[]
}
export interface RentBillDetail extends RentBill {
  unit_id?: number
  rent_payment_months?: number
  deposit_months?: number
  regeneration?: { amount: number; preview_hash: string }
  review_required?: boolean
  items?: BillItem[]
  meter_readings: MeterReadingLine[] | null
  fixed_items: { meter_item_id: number; code: string; amount: number }[] | null
}

export interface BillQuery {
  period_month?: string
  from_date?: string
  to_date?: string
  tenant_id?: number
  room_id?: number
  status?: BillFilter
  fee_kind?: string
  limit?: number
  offset?: number
}

export interface BillPage {
  bills: RentBill[]
  amount: number
  settled: number
  outstanding: number
  credit: number
  total: number
}
export interface Due {
  fee_kind?: string
  floor?: number
  deposit_months?: number
  previous_balance: number
  room_id: number
  room_no?: string
  tenant_id: number
  scheduled_date: string
  rent_payment_months: number
  lines: BillLine[]
  amount: number
  missing: number
  missing_items?: string[]
  review: boolean
  preview_hash: string
}

export interface IssueResult {
  room_id: number
  tenant_id: number
  bill_ids: number[]
  scheduled_date: string
  error?: string
}

export interface Allocation {
  bill_id: number
  version?: number
  item_id?: number
  amount: number
}

export interface Payment {
  id: number
  kind: string
  amount: number
  occurred_at: string
  created_at: string
  reason?: string
  original_id?: number
  allocations: Allocation[]
}

export interface BillChange {
  bill_id: number
  item_id: number
  before: BillLine
  after: BillLine
  delta: number
}
export interface Settlement {
  version: number
  room_no: string
  checkout_date: string
  last_rent_date: string
  deferred: boolean
  created_at: string
  reason: string
  follow_up_date: string
  outstanding: number
  credit: number
  deposit_balance: number
  deposit_before: number
  transferred: number
  offset: number
  deducted: number
  deduction_reason: string
  received: number
  deposit_refund: number
  rent_refund: number
  missing_count: number
  missing_items?: string[]
  lines?: {
    bill_id: number
    label: string
    start_date: string
    end_date: string
    amount: number
    settled: number
  }[]
  payment_ids?: number[]
}

export interface LeaseAccount {
  tenant_id: number
  room_id: number
  revision: string
  bills: RentBillDetail[]
  payments: Payment[]
  deposit_balance?: number
  deposit_amount?: number
  deposit_received?: number
  review_required: boolean
  settlements?: Settlement[]
  outstanding: number
  credit: number
  changes: BillChange[] | null
  reviews?: {
    id: number
    points: { scheduled_date: string; current_reading: number; meter_item_id: number }[]
  }[]
}

export type BillAction = 'regenerate' | 'adjustments'

export interface MoneyInput {
  amount: number
  reason?: string
  allocations: Allocation[]
}

import type { BillChange, BillItem } from '@/types/bills'
import type { MeterReadingInput, MeterReadingLine } from '@/types/readings'
import type { MeterItem } from '@/types/meterItems'

export interface TenantDetails {
  name: string
  phone: string
  monthly_rent: number
  rent_payment_months: number
  deposit_amount: number
  deposit_months: number | null
  start_date: string
  end_date: string
  remark: string
}

export interface LeaseTerm {
  effective_from: string
  monthly_rent: number
  rent_payment_months: number
  payment_from: number
  items: Pick<MeterItem, 'id' | 'code' | 'unit' | 'calc_type' | 'unit_price'>[]
  reason?: string
}

export interface Renewal {
  date: string
  effective_from: string
  previous_end_date: string
  end_date: string
  previous_rent: number
  monthly_rent: number
}

export interface Tenant extends TenantDetails {
  id: number
  unit_id: number
  room_id: number
  room_no: string
  version: number
  renewals: Renewal[]
  terms: LeaseTerm[]
  next_rent_date: string
  next_reading_date: string
  checkout_date: string | null
  last_rent_date: string
  refund: number | null
  checkout_remark: string
}

export interface LeaseInput {
  room_id: number
  tenant_id?: number
  version?: number
  start_date?: string
  end_date: string
  monthly_rent: number
  rent_payment_months: number
  deposit_months?: number
  deposit_amount?: number
  name?: string
  phone?: string
  remark?: string
  openings?: { meter_item_id: number; reading: number }[]
  effective_from?: string
  refresh_items?: boolean
  request_id?: string
  collect_on_check_in?: boolean
  payment_remark?: string
  adjust_terms?: boolean
  reason?: string
  preview_hash?: string
}

export interface Charge {
  source_key: string
  kind: 'RENT' | 'FIXED' | 'METER'
  label: string
  start_date: string
  end_date: string
  due_date: string
  amount: number
  rates?: {
    from: string
    to: string
    days: number
    full_days: number
    monthly: number
    amount: number
  }[]
}

export interface LeasePreview {
  payment_change_date?: string
  handover?: {
    id: number
    tenant_id: number
    meter_item_id: number
    current_reading: number
    checkout_date: string
  }[]
  changes?: BillChange[]
  review_required: boolean
  term: LeaseTerm
  preview_hash: string
  deposit_amount: number
  first_total: number
  next_rent_date: string
  next_reading_date: string
  months: { index: number; start_date: string; end_date: string; charges: Charge[] }[]
}

export type TenantAction =
  | { type: 'create' | 'renew' | 'terms'; body: LeaseInput }
  | { type: 'edit'; body: Pick<Tenant, 'name' | 'phone' | 'remark' | 'version'> }

export interface CheckoutInput {
  version: number
  checkout_date: string
  last_rent_date: string
  readings: MeterReadingInput[]
  transfer_credit: boolean
  offsets: { bill_id: number; amount: number }[]
  deduction: number
  deduction_reason: string
  deposit_refund: number
  rent_refund: number
  received: number
  checkout_remark: string
  follow_up_date: string
  deferred: boolean
  preview_hash?: string
  request_id?: string
}

export interface CheckoutPreview {
  closing?: MeterReadingLine[]
  rent_days: number
  billed_through?: string
  prepaid_through?: string
  preview_hash: string
  checkout_date: string
  last_rent_date: string
  missing_count: number
  missing_items: string[]
  bills: {
    bill_id: number
    scheduled_date: string
    amount: number
    settled: number
    outstanding: number
    credit: number
    offset: number
    items: BillItem[]
  }[]
  changes: BillChange[]
  deposit_before: number
  deposit_balance: number
  credit: number
  outstanding: number
  transferred: number
  pending: boolean
}

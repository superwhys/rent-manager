import type { MeterItem } from '@/types/meterItems'
import type { BillChange, BillLine } from '@/types/bills'

export interface MeterReadingLine {
  id?: number
  room_id: number
  period_month: string
  meter_item: Pick<MeterItem, 'id' | 'code' | 'unit' | 'unit_price' | 'calc_type'>
  covered?: boolean
  combine_gap?: boolean
  gap?: boolean
  previous_date?: string
  vacant_usage?: number
  shared_point_id?: number
  segments?: {
    from: string
    to: string
    previous_reading: number
    current_reading: number
    usage_amount: number
    unit_price: number
    amount: number
  }[]
  previous_reading?: number
  previous_period_month?: string
  can_edit_baseline?: boolean
  current_reading?: number
  usage_amount?: number
  reading_time?: string
  reader_id?: string
  source?: string
  remark?: string
  fee: number
  is_recorded: boolean
}

export interface RoomMonthReadings {
  tenant_id: number
  scheduled_date: string
  kind: 'OPEN' | 'MONTHLY' | 'CLOSE' | 'RATE'
  revision: string
  pending_review: boolean
  rent_due: boolean
  room_id: number
  room_no: string
  unit_id: number
  period_month: string
  is_active: boolean
  readings: MeterReadingLine[]
  total_fee: number
  missing_count: number
}

export interface MeterItemSummary {
  meter_item_id: number
  code: string
  unit: string
  calc_type: string
  unit_price: number
  usage_amount: number
  fee: number
  recorded: number
  missing: number
}

export interface UnitMonthReadings {
  unit_id: number
  period_month: string
  rooms: RoomMonthReadings[]
  summaries: MeterItemSummary[]
  total_fee: number
  missing_count: number
}

export interface MeterReadingInput {
  combine_gap?: boolean
  new_baseline?: number
  meter_item_id: number
  previous_reading?: number
  current_reading: number
  reading_time?: string
  remark?: string
}

export interface SaveReadingsInput {
  defer_review?: boolean
  tenant_id: number
  revision: string
  scheduled_date: string
  kind: string
  preview_hash?: string
  request_id?: string
  confirm_changes?: boolean
  confirm_handover?: boolean
  transfer_credit?: boolean
  period_month: string
  readings: MeterReadingInput[]
}

export interface ReviewInput {
  tenant_id: number
  revision: string
  review_id: number
  preview_hash?: string
  request_id?: string
  confirm_changes?: boolean
  confirm_handover?: boolean
  transfer_credit?: boolean
  reject?: boolean
}

export interface ReadingPreview {
  handover?: {
    tenant_id: number
    openings: { meter_item_id: number; current_reading: number; scheduled_date: string }[]
    changes: BillChange[]
  }
  transferable: number
  preview_hash: string
  requires_review: boolean
  changes: BillChange[] | null
  extra: BillLine[]
  points: { meter_item_id: number; current_reading: number; scheduled_date: string }[]
}

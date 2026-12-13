import type { MeterItem } from '@/types/meterItems'

export interface Room {
  id: number
  room_no: string
  floor: number
  price: number
  size: number
  unit_id: number
  room_type_id: number
  is_active: boolean
  has_tenant: boolean
  current_rent?: number
  deposit_months?: number
  deposit_amount?: number
  future_rent?: number
  future_rent_date?: string
  next_rent_date?: string
  next_reading_date?: string
  rent_payment_months?: number
  meter_items: MeterItem[]
}

export interface RoomInput {
  room_no: string
  floor: number
  price: number
  size: number
  room_type_id: number
  meter_item_ids: number[]
}

export interface RoomUpdateInput extends RoomInput {
  unit_id: number
}

export interface RoomQuery {
  room_no?: string
  limit?: number
  offset?: number
  room_type_id?: number
  is_active?: boolean
}

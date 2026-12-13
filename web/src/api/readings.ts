import { request } from '@/api/request'
import type {
  RoomMonthReadings,
  SaveReadingsInput,
  UnitMonthReadings,
  ReviewInput,
  ReadingPreview,
} from '@/types/readings'

export function getUnitReadings(
  unitId: number,
  periodMonth: string,
  includeVacantRecords = false,
  range?: { from_date?: string; to_date: string },
) {
  return request<UnitMonthReadings>(`/units/${unitId}/meter-readings`, {
    query: {
      period_month: range ? undefined : periodMonth,
      include_vacant_records: includeVacantRecords,
      ...range,
    },
  })
}

export function getRoomReadings(roomId: number, room: RoomMonthReadings) {
  return request<RoomMonthReadings>(`/rooms/${roomId}/meter-readings`, {
    query: { tenant_id: room.tenant_id, scheduled_date: room.scheduled_date, kind: room.kind },
  })
}

export function previewReading(roomId: number, body: SaveReadingsInput | ReviewInput) {
  return request<ReadingPreview>(`/rooms/${roomId}/meter-readings/preview`, {
    method: 'POST',
    body,
  })
}

export function saveRoomReadings(roomId: number, body: SaveReadingsInput | ReviewInput) {
  return request(`/rooms/${roomId}/meter-readings`, { method: 'PUT', body })
}

import Decimal from 'decimal.js-light'
import type { RoomMonthReadings, MeterItemSummary } from '@/types/readings'
import type { CalculationType } from '@/types/meterItems'

export function formatReadingPrice(cents: number): string {
  return new Intl.NumberFormat('zh-CN', {
    style: 'currency',
    currency: 'CNY',
    minimumFractionDigits: 2,
    maximumFractionDigits: 6,
  }).format(cents / 100)
}

export function readingError(
  calcType: CalculationType,
  current: number | null | undefined,
  previous: number | null | undefined,
): string {
  if (current === undefined || current === null) return ''
  if (!Number.isFinite(current) || current < 0) return '读数必须为大于或等于 0 的数字'
  if (calcType === 'DIFFERENCE') {
    if (previous === undefined || previous === null) return '首次抄表需要填写起始读数'
    if (!Number.isFinite(previous) || previous < 0) return '上次读数必须为大于或等于 0 的数字'
    if (current < previous) return '本次读数不能小于上次读数'
  }
  return ''
}

export function readingUsage(
  calcType: CalculationType,
  current: number | null | undefined,
  previous: number | null | undefined,
): number | undefined {
  if (current === undefined || current === null || readingError(calcType, current, previous))
    return undefined
  return calcType === 'DIRECT' ? current : new Decimal(current).minus(previous ?? 0).toNumber()
}

export function readingFee(usage: number, unitPrice: number) {
  return new Decimal(usage).times(unitPrice).toDecimalPlaces(0, Decimal.ROUND_HALF_UP).toNumber()
}

// Use server-calculated fees, including split rates and meter replacements.
export function readingTotals(slots: RoomMonthReadings[]) {
  const byItem = new Map<string, MeterItemSummary>()
  let total = 0
  let missing = 0
  let recorded = 0
  for (const room of slots) {
    total += room.total_fee
    missing += room.missing_count
    for (const line of room.readings) {
      const { id, code, unit, calc_type, unit_price } = line.meter_item
      const key = `${id}/${unit}/${calc_type}`
      const row = byItem.get(key) ?? {
        meter_item_id: id,
        code,
        unit,
        calc_type,
        unit_price,
        recorded: 0,
        missing: 0,
        usage_amount: 0,
        fee: 0,
      }
      if (line.is_recorded) {
        row.recorded++
        recorded++
      } else if (!line.covered) row.missing++
      row.usage_amount += line.usage_amount ?? 0
      row.fee += line.fee
      byItem.set(key, row)
    }
  }
  return {
    total_fee: total,
    missing_count: missing,
    recorded,
    summaries: Array.from(byItem.values()),
  }
}

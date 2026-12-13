import Decimal from 'decimal.js-light'
import type { CalculationType } from '@/types/meterItems'

export function yuanToUnitPrice(value: number, calcType?: CalculationType): number | undefined {
  if (!Number.isFinite(value) || value < 0 || value > Number.MAX_SAFE_INTEGER / 100)
    return undefined
  // Preserve fractional cents while removing ordinary binary multiplication noise.
  const price = new Decimal(value).times(100).toNumber()
  if (calcType === 'FIXED' && !Number.isSafeInteger(price)) return undefined
  return price
}

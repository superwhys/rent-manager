import type { CalculationType } from '@/types/meterItems'

export function yuanToUnitPrice(value: number, calcType?: CalculationType): number | undefined {
  if (
    !Number.isFinite(value) ||
    value < 0 ||
    value > Number.MAX_SAFE_INTEGER / 100
  )
    return undefined
  // Preserve fractional cents while removing ordinary binary multiplication noise.
  const price = Number((value * 100).toPrecision(15))
  if (calcType === 'FIXED' && !Number.isSafeInteger(price)) return undefined
  return price
}

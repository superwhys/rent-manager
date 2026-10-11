export function yuanToUnitPrice(value: number): number | undefined {
  if (
    !Number.isFinite(value) ||
    value < 0 ||
    value > Number.MAX_SAFE_INTEGER / 100
  )
    return undefined
  // Preserve fractional cents while removing ordinary binary multiplication noise.
  return Number((value * 100).toPrecision(15))
}

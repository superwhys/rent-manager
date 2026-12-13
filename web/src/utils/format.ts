export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : '操作未完成，请稍后重试'
}

export function formatMoney(cents: number): string {
  return new Intl.NumberFormat('zh-CN', {
    style: 'currency',
    currency: 'CNY',
    minimumFractionDigits: 2,
  }).format(cents / 100)
}

export function currentMonth(): string {
  return shanghaiDate().slice(0, 7)
}

export function formatDate(value: string): string {
  return new Date(value).toLocaleString('zh-CN', { hour12: false, timeZone: 'Asia/Shanghai' })
}

export function shanghaiDate(now = new Date()): string {
  return new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(now)
}

export function monthLabel(value: string): string {
  return `${Number(value.slice(5))}月`
}

export function validMonth(month?: string): month is string {
  return !!month && /^\d{4}-(0[1-9]|1[0-2])$/.test(month)
}

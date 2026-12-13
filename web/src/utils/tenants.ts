import type { Tenant } from '@/types/tenants'

export function daysTo(end: string, today: string) {
  return Math.round((Date.parse(end) - Date.parse(today)) / 86400000)
}

export function rentStatus(tenant: Tenant, today: string) {
  if (tenant.checkout_date) return { label: '已退租', tone: 'neutral', expiring: false }
  const days = daysTo(tenant.end_date, today)
  if (days < 0) return { label: `已到期 ${-days} 天`, tone: 'red', expiring: true }
  if (days <= 30)
    return {
      label: days === 0 ? '今天到期' : `${days} 天后到期`,
      tone: 'orange',
      expiring: true,
    }
  return { label: '在住', tone: 'green', expiring: false }
}

export function parseCents(yuan: string) {
  if (!/^\d+(?:\.\d{1,2})?$/.test(yuan.trim())) return undefined
  const [whole, decimal = ''] = yuan.trim().split('.')
  const cents = Number(whole + decimal.padEnd(2, '0'))
  return Number.isSafeInteger(cents) ? cents : undefined
}

export function validPhone(value: string) {
  const phone = value.trim()
  return !phone || (/^\+?[0-9() -]{6,31}$/.test(phone) && phone.replace(/\D/g, '').length >= 6)
}

export function leaseTitle(tenant: Tenant) {
  return tenant.name ? `${tenant.name} · ${tenant.room_no}` : `房间 ${tenant.room_no}`
}

export function leaseDate(date: string, addMonths: number, minusDays = 0) {
  const [year, month, day] = date.split('-').map(Number)
  if (!year || !month || !day) return ''
  const next = new Date(Date.UTC(year, month - 1 + addMonths, 1))
  const last = new Date(Date.UTC(next.getUTCFullYear(), next.getUTCMonth() + 1, 0))
  next.setUTCDate(Math.min(last.getUTCDate(), day) - minusDays)
  return next.toISOString().slice(0, 10)
}

export function paymentLabel(months: number) {
  return (
    ({ 1: '月付', 3: '季付', 6: '半年付', 12: '年付' } as Record<number, string>)[months] ??
    `每 ${months} 月付`
  )
}

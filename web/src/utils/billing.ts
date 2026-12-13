import type { Allocation, BillItem, Payment, RentBill, RentBillDetail } from '@/types/bills'

export function operationID() {
  const random = crypto.getRandomValues(new Uint8Array(16))
  return Array.from(random, (n) => n.toString(16).padStart(2, '0')).join('')
}

// Retrying an unchanged form after a lost response must reuse the same operation.
export function requestKey() {
  let previous = ''
  let id = ''
  return (input: unknown) => {
    const serialized = JSON.stringify(input)
    if (!id || serialized !== previous) {
      id = operationID()
      previous = serialized
    }
    return id
  }
}

export function billStatus(b: RentBill) {
  if (b.status === 'CANCELLED') return '已取消'
  if (b.credit > 0) return '多收待退'
  if (b.status === 'PAID') return '已结清'
  if (b.settled_amount > 0) return '部分结清'
  return '待收款'
}

export function orderItems(items: BillItem[]) {
  return items.slice().sort(({ original: a }, { original: b }) => {
    if (a.kind !== b.kind && (a.kind === 'METER' || b.kind === 'METER'))
      return a.kind === 'METER' ? -1 : 1
    return (
      a.start_date.localeCompare(b.start_date) ||
      Number(b.kind === 'RENT') - Number(a.kind === 'RENT')
    )
  })
}

export function distribute(bills: RentBillDetail[], amount: number) {
  const rows: Allocation[] = []
  for (const b of bills) {
    let available = Math.min(b.balance, amount)
    for (const item of orderItems(b.items ?? [])) {
      const part = Math.min(available, item.amount - item.settled)
      if (part <= 0) continue
      rows.push({ bill_id: b.id, item_id: item.id, amount: part, version: b.version })
      available -= part
      amount -= part
    }
  }
  return rows
}

export const channels: Record<string, string> = {
  WECHAT: '微信',
  ALIPAY: '支付宝',
  BANK: '银行',
  CASH: '现金',
  OTHER: '其他',
}
export const paymentTypes: Record<string, string> = {
  RECEIPT: '到账',
  REFUND: '退款',
  REVERSAL: '冲正',
  DEPOSIT_RETURN: '退押',
  DEDUCTION: '押金扣款',
  OFFSET: '押金抵账',
  TRANSFER: '转抵',
  RESTORE: '撤回抵扣',
}

export function currentLine(row: BillItem) {
  for (let i = row.adjustments.length - 1; i >= 0; i--) {
    const basis = row.adjustments[i]?.basis
    if (basis) return basis
  }
  return row.original
}

export function refundable(payment: Payment, all: Payment[]) {
  const reversed = new Set(all.filter((p) => p.kind === 'REVERSAL').map((p) => p.original_id))
  if (payment.kind !== 'RECEIPT' || reversed.has(payment.id)) return 0
  const paid = payment.allocations.filter((a) => a.bill_id > 0).reduce((n, a) => n + a.amount, 0)
  const refunded = all
    .filter((p) => p.kind === 'REFUND' && p.original_id === payment.id && !reversed.has(p.id))
    .reduce((n, p) => n + p.amount, 0)
  return Math.max(0, paid - refunded)
}

import type { BillItem, Payment, RentBill, LeaseAccount, MoneyInput } from '@/types/bills'
import type { Tenant } from '@/types/tenants'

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
  return '待收款'
}

export function firstBill(bills: RentBill[], tenant: Tenant) {
  return bills.find(
    (b) =>
      b.tenant_id === tenant.id &&
      b.scheduled_date === tenant.start_date &&
      b.status !== 'CANCELLED',
  )
}

export function depositDue(account: LeaseAccount) {
  return Math.max(0, (account.deposit_amount ?? 0) - (account.deposit_received ?? 0))
}

export function receipt(amount: number, reason: string, bill?: RentBill): MoneyInput {
  const allocation = bill
    ? { bill_id: bill.id, version: bill.version, amount }
    : { bill_id: 0, amount }
  return { amount, reason: reason.trim(), allocations: [allocation] }
}

export function currentLine(row: BillItem) {
  for (let i = row.adjustments.length - 1; i >= 0; i--) {
    const basis = row.adjustments[i]?.basis
    if (basis) return basis
  }
  return row.original
}

export function refundable(payment: Payment, all: Payment[], billId?: number) {
  const reversed = new Set(all.filter((p) => p.kind === 'REVERSAL').map((p) => p.original_id))
  if (payment.kind !== 'RECEIPT' || reversed.has(payment.id) || billId === 0) return 0
  const paid = payment.allocations
    .filter((a) => (billId ? a.bill_id === billId : a.bill_id > 0))
    .reduce((n, a) => n + a.amount, 0)
  const refunded = all
    .filter((p) => p.kind === 'REFUND' && p.original_id === payment.id && !reversed.has(p.id))
    .reduce((n, p) => n + (billId ? -allocationTotal(p, billId) : p.amount), 0)
  return Math.max(0, paid - refunded)
}

export function allocationTotal(payment: Payment, billId: number) {
  return payment.allocations.reduce((n, a) => (a.bill_id === billId ? n + a.amount : n), 0)
}

export function correctionChoices(
  payments: Payment[],
  billId: number,
  action: 'refund' | 'reverse',
) {
  const reversed = new Set(payments.filter((p) => p.kind === 'REVERSAL').map((p) => p.original_id))
  const refunded = new Set(
    payments.filter((p) => p.kind === 'REFUND' && !reversed.has(p.id)).map((p) => p.original_id),
  )
  return payments
    .filter((p) => {
      if (
        !['RECEIPT', 'REFUND'].includes(p.kind) ||
        reversed.has(p.id) ||
        !allocationTotal(p, billId)
      )
        return false
      return action === 'refund' ? refundable(p, payments, billId) > 0 : !refunded.has(p.id)
    })
    .reverse()
}

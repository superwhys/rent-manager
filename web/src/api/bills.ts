import { request } from '@/api/request'
import type {
  BillAction,
  BillPage,
  BillQuery,
  Due,
  IssueResult,
  LeaseAccount,
  MoneyInput,
  RentBill,
  RentBillDetail,
} from '@/types/bills'

export function listUnitBills(unitId: number, query: BillQuery = {}) {
  return request<BillPage>(`/units/${unitId}/rent-bills/summary`, { query: { ...query } })
}

export function getBill(id: number) {
  return request<RentBillDetail>(`/rent-bills/${id}`)
}

export function previewBills(unitId: number, body: BillQuery, signal?: AbortSignal) {
  return request<Due[]>(`/units/${unitId}/rent-bills/preview`, { method: 'POST', body, signal })
}

export function generateBills(unitId: number, requestID: string, rows: Due[], remark: string) {
  const selections = rows.map(
    ({ tenant_id, room_id, scheduled_date, preview_hash, missing, fee_kind }) => ({
      tenant_id,
      room_id,
      scheduled_date,
      preview_hash,
      allow_missing: missing > 0,
      fee_kind,
    }),
  )
  return request<IssueResult[]>(`/units/${unitId}/rent-bills/generate`, {
    method: 'POST',
    body: { request_id: requestID, remark, selections },
  })
}

export function getLeaseAccount(unitId: number, tenantID: number, signal?: AbortSignal) {
  return request<LeaseAccount>(`/units/${unitId}/tenants/${tenantID}/account`, { signal })
}

export function updateBill(
  bill: RentBill,
  action: BillAction,
  requestID: string,
  fields: Record<string, unknown>,
) {
  return request(`/rent-bills/${bill.id}/${action}`, {
    method: 'POST',
    body: { ...fields, request_id: requestID, version: bill.version },
  })
}

export function registerPayment(
  unitId: number,
  account: LeaseAccount,
  requestID: string,
  fields: MoneyInput,
) {
  return request(`/units/${unitId}/payments`, {
    method: 'POST',
    body: {
      ...fields,
      tenant_id: account.tenant_id,
      request_id: requestID,
      revision: account.revision,
    },
  })
}

export function correctPayment(
  id: number,
  action: 'refund' | 'reverse',
  requestID: string,
  revision: string,
  reason: string,
  amount?: number,
  billID?: number,
) {
  return request(`/payments/${id}/${action}`, {
    method: 'POST',
    body: { request_id: requestID, revision, reason, amount, bill_id: billID },
  })
}

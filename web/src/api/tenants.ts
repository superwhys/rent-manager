import { request } from '@/api/request'
import type {
  CheckoutInput,
  CheckoutPreview,
  LeaseInput,
  LeasePreview,
  Tenant,
  TenantAction,
} from '@/types/tenants'

export function listTenants(unitID: number, signal?: AbortSignal) {
  return request<Tenant[]>(`/units/${unitID}/tenants`, { signal })
}

export function saveTenant(unitID: number, tenantID: number | undefined, action: TenantAction) {
  const path = `/units/${unitID}/tenants`
  if (action.type === 'create') return request<Tenant>(path, { method: 'POST', body: action.body })
  if (!tenantID) throw new Error('请重新选择租约')
  const suffix = action.type === 'edit' ? '' : '/' + action.type
  return request<Tenant>(`${path}/${tenantID}${suffix}`, {
    method: action.type === 'edit' ? 'PUT' : 'POST',
    body: action.body,
  })
}

export function previewTenant(unitID: number, body: LeaseInput) {
  return request<LeasePreview>(`/units/${unitID}/tenants/preview`, {
    method: 'POST',
    body,
  })
}

export function checkout(unitID: number, tenantID: number, body: CheckoutInput) {
  const path = `/units/${unitID}/tenants/${tenantID}/checkout`
  return request<CheckoutPreview>(body.preview_hash ? path : path + '/preview', {
    method: 'POST',
    body,
  })
}

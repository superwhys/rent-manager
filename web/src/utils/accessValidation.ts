import type { PermissionGroup, Role } from '@/types/access'

export function isAccountId(value: string): boolean {
  return /^[0-9a-f]{64}$/.test(value)
}

const requiredViews: Record<string, string[]> = {
  'unit.update': ['unit.view', 'meter_item.view'],
  'room.manage': ['room.view', 'room_type.view', 'meter_item.view'],
  'meter_reading.manage': ['meter_reading.view'],
  'rent_bill.manage': ['rent_bill.view'],
  'rent_bill.collect': ['rent_bill.view'],
  'tenant.manage': ['tenant.view', 'room.view'],
}

export function togglePermission(selected: string[], code: string) {
  const next = new Set(selected)
  if (next.has(code)) {
    next.delete(code)
    for (const [action, required] of Object.entries(requiredViews)) {
      if (required.includes(code)) next.delete(action)
    }
  } else {
    next.add(code)
    for (const view of requiredViews[code] ?? []) next.add(view)
  }
  return [...next]
}

export function effectiveCodes(groups: PermissionGroup[], groupIDs: number[]) {
  return [
    ...new Set(
      groups
        .filter((g) => g.is_active && groupIDs.includes(g.id))
        .flatMap((g) => g.permission_codes),
    ),
  ]
}

export function rolePermissions(roles: Role[], groups: PermissionGroup[]) {
  const codes = effectiveCodes(
    groups,
    roles.filter((r) => r.is_active).flatMap((r) => r.permission_group_ids),
  )
  return groups
    .filter((group) => group.builtin && codes.includes(group.permission_codes[0]))
    .map((group) => group.name)
}

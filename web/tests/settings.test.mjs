import assert from 'node:assert/strict'
import test from 'node:test'
import { yuanToUnitPrice } from '../src/utils/meterItemValidation.ts'
import { isAccountId } from '../src/utils/accessValidation.ts'

test('计费单价从元换算为分，保留零值与小数分', () => {
  assert.equal(yuanToUnitPrice(2), 200)
  assert.equal(yuanToUnitPrice(0), 0)
  assert.equal(yuanToUnitPrice(0.29), 29)
  assert.equal(yuanToUnitPrice(0.005), 0.5)
  for (const value of [-1, NaN, Infinity, -Infinity, Number.MAX_VALUE]) {
    assert.equal(yuanToUnitPrice(value), undefined)
  }
})

test('固定费用精确到分，允许零金额但拒绝小数分和无效金额', () => {
  assert.equal(yuanToUnitPrice(50, 'FIXED'), 5000)
  assert.equal(yuanToUnitPrice(0, 'FIXED'), 0)
  assert.equal(yuanToUnitPrice(0.29, 'FIXED'), 29)
  assert.equal(yuanToUnitPrice(12.34, 'FIXED'), 1234)
  for (const value of [0.005, 50.001, -1, NaN, Infinity, Number.MAX_VALUE]) {
    assert.equal(yuanToUnitPrice(value, 'FIXED'), undefined)
  }
  assert.equal(yuanToUnitPrice(0.005, 'DIRECT'), 0.5)
})

test('授权账号必须是完整的 64 位小写十六进制 ID', () => {
  assert.equal(isAccountId('a'.repeat(64)), true)
  for (const value of [
    '',
    'a'.repeat(63),
    'a'.repeat(65),
    'A'.repeat(64),
    'g'.repeat(64),
    ` ${'a'.repeat(64)}`,
  ]) {
    assert.equal(isAccountId(value), false)
  }
})

test('权限选择自动勾选关联的查看权限，取消查看时同步移除相应管理权限', async () => {
  const { togglePermission, rolePermissions } = await import('../src/utils/accessValidation.ts')
  const reading = togglePermission([], 'meter_reading.manage')
  assert.deepEqual(reading.sort(), ['meter_reading.manage', 'meter_reading.view'])
  assert.deepEqual(togglePermission(reading, 'meter_reading.view'), [])
  assert.deepEqual(togglePermission([], 'tenant.manage').sort(), [
    'room.view',
    'tenant.manage',
    'tenant.view',
  ])
  const groups = [
    {
      id: 1,
      name: '账单权限',
      is_active: true,
      builtin: false,
      permission_codes: ['rent_bill.view'],
    },
    {
      id: 2,
      name: '查看账单',
      is_active: true,
      builtin: true,
      permission_codes: ['rent_bill.view'],
    },
    {
      id: 3,
      name: '管理房间',
      is_active: true,
      builtin: true,
      permission_codes: ['room.manage'],
    },
  ]
  assert.deepEqual(
    rolePermissions(
      [
        { is_active: true, permission_group_ids: [1, 2] },
        { is_active: false, permission_group_ids: [3] },
      ],
      groups,
    ),
    ['查看账单'],
  )
})

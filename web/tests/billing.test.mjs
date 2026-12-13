import test from 'node:test'
import assert from 'node:assert/strict'
import {
  billStatus,
  currentLine,
  distribute,
  refundable,
  requestKey,
} from '../src/utils/billing.ts'
import { debtByRoom, dueByUnit, groupedTasks, taskRoute } from '../src/utils/tasks.ts'
import { togglePermission } from '../src/utils/accessValidation.ts'

test('重复提交复用请求号，参数或预览版本变更后另用新号', () => {
  const key = requestKey()
  const first = key({ amount: 0, revision: 'a' })
  assert.match(first, /^[a-f0-9]{32}$/)
  assert.equal(key({ amount: 0, revision: 'a' }), first)
  const changed = key({ amount: 2000, revision: 'a' })
  assert.notEqual(first, changed)
  assert.notEqual(key({ amount: 2000, revision: 'b' }), changed)
})

test('季付合单部分收款，水电先结，房租从首月分配', () => {
  const lines = [
    ['RENT', '2026-04-15', 200000],
    ['RENT', '2026-05-15', 200000],
    ['RENT', '2026-06-15', 200000],
    ['METER', '2026-03-15', 8000],
  ]
  const bill = {
    id: 19,
    version: 3,
    balance: 608000,
    items: lines.map(([kind, start_date, amount], index) => ({
      id: index + 1,
      settled: 0,
      amount,
      original: { kind, start_date },
    })),
  }
  assert.deepEqual(distribute([bill], 208000), [
    { bill_id: 19, item_id: 4, amount: 8000, version: 3 },
    { bill_id: 19, item_id: 1, amount: 200000, version: 3 },
  ])
  assert.equal(bill.items[0].id, 1)
  assert.equal(
    billStatus({ ...bill, balance: 400000, settled_amount: 208000, status: 'UNPAID' }),
    '部分结清',
  )
  assert.equal(billStatus({ credit: 300, status: 'PAID' }), '多收待退')
})

test('按最近一次重算后的期间展示，退款上限排除押金及有效退款', () => {
  const original = { amount: 2000 }
  const revised = { amount: 1000 }
  assert.equal(currentLine({ original, adjustments: [{ basis: revised }, { delta: 50 }] }), revised)
  const p = {
    id: 7,
    kind: 'RECEIPT',
    amount: 400000,
    allocations: [
      { bill_id: 1, amount: 200000 },
      { bill_id: 0, amount: 200000 },
    ],
  }
  const refund = { kind: 'REFUND', amount: 20000, original_id: 7, id: 8 }
  assert.equal(refundable(p, [p, refund]), 180000)
  assert.equal(refundable(p, [p, refund, { kind: 'REVERSAL', original_id: 8 }]), 200000)
})

test('同房换租后，旧欠款只进入原租约，今日按住户去重', () => {
  const t = {
    kind: 'read',
    unit_id: 4,
    tenant_id: 7,
    room_id: 12,
    date: '2026-12-15',
    fees: ['RENT', 'METER'],
    missing: 2,
  }
  const rows = [
    t,
    { ...t, kind: 'collect', amount: 5000 },
    { ...t, kind: 'collect', amount: 10000, archived: true, tenant_id: 6 },
  ]
  assert.equal(groupedTasks(rows).length, 2)
  assert.equal(debtByRoom(rows).get(12), 5000)
  assert.deepEqual(dueByUnit(rows.slice(0, 2)).get(4), { read: 1, rent: 1 })
  assert.equal(taskRoute(t).query.date, t.date)
  assert.equal(taskRoute(rows[2]).query.tenant_id, 6)
  assert.equal(taskRoute({ ...t, kind: 'checkout' }).path, '/tenants')
})

test('代收权限只依赖账单查看，撤销查看同步移除代收', () => {
  const codes = togglePermission([], 'rent_bill.collect')
  assert.deepEqual(codes.sort(), ['rent_bill.collect', 'rent_bill.view'])
  assert.deepEqual(togglePermission(codes, 'rent_bill.view'), [])
})

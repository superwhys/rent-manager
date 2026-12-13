import test from 'node:test'
import assert from 'node:assert/strict'
import {
  billStatus,
  currentLine,
  firstBill,
  depositDue,
  correctionChoices,
  receipt,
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

test('部分收款保持待收，整单请求不带渠道、时间或费用项，押金单独提交', () => {
  const bill = { id: 19, version: 3, balance: 400000, settled_amount: 208000, status: 'UNPAID' }
  assert.equal(billStatus(bill), '待收款')
  assert.equal(billStatus({ credit: 300, status: 'PAID' }), '多收待退')
  assert.equal(billStatus({ status: 'CANCELLED' }), '已取消')
  assert.deepEqual(receipt(500, ' 备注 ', bill), {
    amount: 500,
    reason: '备注',
    allocations: [{ bill_id: 19, amount: 500, version: 3 }],
  })
  assert.deepEqual(receipt(300, ''), {
    amount: 300,
    reason: '',
    allocations: [{ bill_id: 0, amount: 300 }],
  })
})

test('首单仅定位同租约起租日的有效账单，押金退扣不增加待补额', () => {
  const tenant = { id: 3, start_date: '2026-04-15' }
  const first = { id: 5, tenant_id: 3, scheduled_date: tenant.start_date, status: 'PAID' }
  const others = [
    { ...first, id: 6, tenant_id: 4 },
    { ...first, scheduled_date: '2026-05-15' },
    { ...first, status: 'CANCELLED' },
  ]
  assert.equal(firstBill(others, tenant), undefined)
  assert.equal(firstBill([...others, first], tenant), first)
  assert.equal(
    depositDue({ deposit_amount: 150000, deposit_received: 150000, deposit_balance: 10000 }),
    0,
  )
  assert.equal(depositDue({ deposit_amount: 150000, deposit_received: 50000 }), 100000)
  assert.equal(depositDue({}), 0)
})

test('一笔合收按当张账单限制可退额，已退款时不能整笔冲正', () => {
  const p = {
    id: 1,
    kind: 'RECEIPT',
    amount: 400,
    allocations: [
      { bill_id: 1, amount: 200 },
      { bill_id: 2, amount: 100 },
      { bill_id: 0, amount: 100 },
    ],
  }
  const refund = {
    id: 2,
    original_id: 1,
    kind: 'REFUND',
    amount: 80,
    allocations: [{ bill_id: 1, amount: -80 }],
  }
  assert.equal(refundable(p, [p, refund], 1), 120)
  assert.equal(refundable(p, [p, refund], 2), 100)
  assert.deepEqual(correctionChoices([p, refund], 1, 'reverse'), [refund])
  assert.deepEqual(correctionChoices([p, refund], 1, 'refund'), [p])
  assert.deepEqual(correctionChoices([p, refund], 0, 'refund'), [])
  assert.deepEqual(correctionChoices([p, refund], 3, 'reverse'), [])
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
  assert.equal(taskRoute({ ...t, kind: 'deposit' }).path, '/tenants')
  assert.equal(taskRoute({ ...t, kind: 'review' }).query.account, '1')
  const target = taskRoute({ ...t, kind: 'collect', bill_id: 35 })
  assert.equal(target.query.bill_id, 35)
  assert.equal(target.query.account, undefined)
})

test('代收权限只依赖账单查看，撤销查看同步移除代收', () => {
  const codes = togglePermission([], 'rent_bill.collect')
  assert.deepEqual(codes.sort(), ['rent_bill.collect', 'rent_bill.view'])
  assert.deepEqual(togglePermission(codes, 'rent_bill.view'), [])
})

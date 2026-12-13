import assert from 'node:assert/strict'
import test from 'node:test'
import { totals, reportCSV, cashCSV, cashEntries, settlementCSV } from '../src/utils/reports.ts'

test('月度报表合计以分相加，CSV 按元输出并保留两位小数', () => {
  const months = [
    {
      period_month: '2026-11',
      base_rent: 100000,
      meter_fee: 223,
      fixed_fee: 0,
      received: 100223,
      unpaid: 0,
      paid_count: 1,
      unpaid_count: 0,
    },
    {
      period_month: '2026-12',
      base_rent: 100000,
      meter_fee: 0,
      fixed_fee: 100,
      received: 0,
      unpaid: 100100,
      paid_count: 0,
      unpaid_count: 1,
    },
  ]
  const sum = totals(months)
  assert.equal(sum.received + sum.unpaid, sum.base_rent + sum.meter_fee + sum.fixed_fee)
  assert.equal(sum.paid_count, 1)
  const csv = reportCSV(months)
  assert.equal(csv[0], '\uFEFF')
  assert.equal(
    csv.split('\r\n')[1],
    '2026-11,1000.00,2.23,0.00,1002.23,1002.23,0.00,1,0,0.00,0.00,0,0.00',
  )
})

test('到账导出保留筛选、负数和含押金净变动，保护表格文本', () => {
  const rows = [
    {
      id: 5,
      actor_id: 'operator',
      channel: 'BANK',
      date: '2026-12-01',
      unit_name: '=SUM(1,1)',
      room_no: '101',
      tenant_id: 123,
      income: 50000,
      deposit: -120000,
    },
    { id: 6, actor_id: 'someone', channel: 'CASH', date: '2026-11-01' },
  ]
  const result = cashEntries(rows, '2026-12', 'BANK', 'operator')
  assert.equal(result.length, 1)
  assert.ok(cashCSV(result).includes(`"'=SUM(1,1)"`))
  assert.ok(cashCSV(result).includes('500.00,-1200.00,-700.00'))
  assert.doesNotMatch(cashCSV(result, false), /押金|1200.00|700.00/)
})

test('结算凭据保留当时金额和编号，不导出内部备注', () => {
  const csv = settlementCSV(3, {
    room_no: '101',
    version: 2,
    reason: '内部备注',
    deduction_reason: '内部原因',
    received: 0,
    deposit_before: 200000,
    deposit_balance: 0,
    deposit_refund: 120000,
    rent_refund: 0,
    offset: 70000,
    deducted: 10000,
    lines: [
      {
        bill_id: 17,
        label: '房租',
        start_date: '2026-11-15',
        end_date: '2026-12-14',
        amount: 220000,
        settled: 220000,
      },
    ],
    payment_ids: [18, 19],
  })
  assert.ok(csv.startsWith('\uFEFF'))
  assert.match(csv, /17,"房租",2026-11-15,2026-12-14,2200.00,2200.00/)
  assert.match(csv, /1200.00,0.00,700.00,100.00/)
  assert.match(csv, /本次流水编号,18,19/)
  assert.doesNotMatch(csv, /内部/)
})

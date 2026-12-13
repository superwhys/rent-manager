import assert from 'node:assert/strict'
import test from 'node:test'
import { totals, reportCSV, settlementCSV } from '../src/utils/reports.ts'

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
    '2026-11,1000.00,2.23,0.00,1002.23,1002.23,0.00,1,0,0.00,0,0.00,0.00,0.00,0.00',
  )
})

test('汇总仅含月度收入，有权限时附押金收退', () => {
  const months = [
    {
      period_month: '2026-12',
      base_rent: 0,
      meter_fee: 0,
      fixed_fee: 0,
      received: 0,
      unpaid: 0,
      paid_count: 0,
      unpaid_count: 0,
      income: 55000,
      refunded: 5000,
      net_income: 50000,
      deposit_in: 20000,
      deposit_out: 120000,
    },
  ]
  assert.doesNotMatch(reportCSV(months), /押金|收押|退押|1200.00|逾期|渠道|流水|登记人/)
  assert.match(reportCSV(months, true), /550.00,50.00,500.00,200.00,1200.00$/)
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
  assert.doesNotMatch(csv, /流水编号/)
  assert.doesNotMatch(csv, /内部/)
})

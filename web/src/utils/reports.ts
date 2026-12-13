import type { Settlement } from '@/types/bills'
import type { MonthlyTotals, CashEntry } from '@/types/home'

export function totals(months: MonthlyTotals[]) {
  return months.reduce(
    (sum, row) => ({
      received: sum.received + row.received,
      unpaid: sum.unpaid + row.unpaid,
      base_rent: sum.base_rent + row.base_rent,
      meter_fee: sum.meter_fee + row.meter_fee,
      fixed_fee: sum.fixed_fee + row.fixed_fee,
      paid_count: sum.paid_count + row.paid_count,
      unpaid_count: sum.unpaid_count + row.unpaid_count,
    }),
    {
      received: 0,
      unpaid: 0,
      base_rent: 0,
      meter_fee: 0,
      fixed_fee: 0,
      paid_count: 0,
      unpaid_count: 0,
    },
  )
}

export function reportCSV(months: MonthlyTotals[]) {
  const header =
    '账单月份,基础租金（元）,抄表费（元）,固定费（元）,应收（元）,已结算（元）,待收（元）,结清笔数,待收笔数,逾期（元）,多收待处理（元）,未出户数,可计未出金额（元，不含缺读数项）'
  const rows = months.map((m) => {
    const amounts = [
      m.base_rent,
      m.meter_fee,
      m.fixed_fee,
      m.received + m.unpaid,
      m.received,
      m.unpaid,
    ]
    return [
      m.period_month,
      ...amounts.map((value) => (value / 100).toFixed(2)),
      m.paid_count,
      m.unpaid_count,
      decimal(m.overdue),
      decimal(m.credit),
      m.unissued ?? 0,
      decimal(m.expected),
    ].join(',')
  })
  return '\uFEFF' + [header, ...rows].join('\r\n')
}

function csvText(raw: string) {
  const value = /^[\s]*[=+@-]/.test(raw) ? "'" + raw : raw
  return '"' + value.replace(/"/g, '""') + '"'
}

export function cashCSV(rows: CashEntry[], showDeposit = true) {
  const header =
    '流水号,发生时间,房源,房间,租约,渠道,经营净到账（元）' +
    (showDeposit ? ',押金收退（元）,合计（元）' : '') +
    ',登记人'
  return (
    '\uFEFF' +
    [
      header,
      ...rows.map((r) =>
        [
          r.id,
          r.date,
          csvText(r.unit_name),
          csvText(r.room_no ?? '#' + r.room_id),
          r.tenant_id,
          r.channel,
          decimal(r.income),
          ...(showDeposit ? [decimal(r.deposit), decimal(r.income + r.deposit)] : []),
          csvText(r.actor_id),
        ].join(','),
      ),
    ].join('\r\n')
  )
}

function decimal(value = 0) {
  return (value / 100).toFixed(2)
}

export function cashEntries(rows: CashEntry[], period: string, channel: string, operator: string) {
  return rows.filter(
    (r) =>
      (!period || r.date.startsWith(period)) &&
      (!channel || r.channel === channel) &&
      (!operator || operator === r.actor_id),
  )
}

export function settlementCSV(tenantId: number, s: Settlement) {
  const lines = [
    ['租约编号', '房间', '结算版本', '交房日', '最后计租日', '登记时间', '处理方式'],
    [
      tenantId,
      csvText(s.room_no),
      s.version,
      s.checkout_date,
      s.last_rent_date,
      s.created_at,
      s.deferred ? '先交房后结算' : '结算',
    ],
    [
      '实际补交（元）',
      '实际退租金（元）',
      '实际退押金（元）',
      '多收转抵（元）',
      '押金抵账（元）',
      '其他押金扣款（元）',
    ],
    [s.received, s.rent_refund, s.deposit_refund, s.transferred, s.offset, s.deducted].map(decimal),
    [
      '结算前押金（元）',
      '结算后押金（元）',
      '待补交（元）',
      '多收待退（元）',
      '待补项目数',
      '跟进日期',
    ],
    [
      decimal(s.deposit_before),
      decimal(s.deposit_balance),
      decimal(s.outstanding),
      decimal(s.credit),
      s.missing_count,
      s.follow_up_date,
    ],
    ['账单编号', '费用项目', '起始日', '结束日', '应收（元）', '已结（元）'],
    ...(s.lines ?? []).map((row) => [
      row.bill_id,
      csvText(row.label),
      row.start_date,
      row.end_date,
      decimal(row.amount),
      decimal(row.settled),
    ]),
    ['本次流水编号', ...(s.payment_ids ?? [])],
  ]
  return '\uFEFF' + lines.map((row) => row.join(',')).join('\r\n')
}

export function downloadCSV(name: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1500)
}

// 在已导入 seed_demo.sql 的独立本地测试库补充真实读数、快照和收款。
import assert from 'node:assert/strict'
import { login, logout, monthDay, today, requestID, read, selection } from './demo_client.mjs'

async function populate(name) {
  const { request } = await login(name)
  const units = (await request('/units')).filter((u) => u.is_owner && u.name.startsWith('演示·'))
  for (const unit of units) {
    const base = '/units/' + unit.id
    const leases = (await request(base + '/tenants')).filter(
      (t) => t.remark === '演示租约' && !t.checkout_date,
    )
    let issued = 0
    for (const lease of leases) {
      const accountPath = base + '/tenants/' + lease.id + '/account'
      const account = () => request(accountPath)
      const dates = await request(
        base + '/meter-readings?from_date=' + monthDay(-3) + '&to_date=' + today,
      )
      const slots = dates.rooms.filter(
        (row) => row.tenant_id === lease.id && row.kind === 'MONTHLY',
      )
      for (const [index, row] of slots.entries()) {
        if (row.missing_count === 0 || (row.scheduled_date === today && lease.room_no === '102'))
          continue
        const path = '/rooms/' + lease.room_id + '/meter-readings'
        const latest = await request(
          path + '?tenant_id=' + lease.id + '&scheduled_date=' + row.scheduled_date,
        )
        const readings = latest.readings
          .filter((l) => !l.is_recorded && !l.covered)
          .map((l) => ({
            meter_item_id: l.meter_item.id,
            current_reading:
              l.previous_reading + (l.meter_item.unit === '吨' ? 6 + index : 55 + index * 4),
          }))
        if (readings.length) await read(request, latest, readings)
      }
      const due = await request(base + '/rent-bills/preview', 'POST', { tenant_id: lease.id })
      const ready = due.filter(
        (g) =>
          g.lines.length &&
          !g.missing &&
          !(lease.room_no === '201' && g.scheduled_date >= monthDay(0)),
      )
      if (ready.length) {
        const results = await request(base + '/rent-bills/generate', 'POST', {
          request_id: requestID(),
          selections: ready.map(selection),
        })
        assert.equal(results.filter((r) => r.error).length, 0)
        issued += results.length
      }
      let journal = await account()
      for (const bill of journal.bills) {
        if (bill.status === 'CANCELLED' || bill.settled_amount || !bill.balance) continue
        if (bill.scheduled_date >= monthDay(0) && lease.room_no === '101') continue
        journal = await account()
        const amount =
          bill.scheduled_date >= monthDay(-1) && lease.room_no === '202'
            ? Math.floor(bill.balance / 2)
            : bill.balance
        const allocations = [{ bill_id: bill.id, version: bill.version, amount }]
        await request(base + '/payments', 'POST', {
          request_id: requestID(),
          tenant_id: lease.id,
          amount,
          revision: journal.revision,
          allocations,
        })
      }
      journal = await account()
      const deposit = journal.deposit_amount - journal.deposit_received
      if (deposit > 0) {
        await request(base + '/payments', 'POST', {
          request_id: requestID(),
          tenant_id: lease.id,
          amount: deposit,
          revision: journal.revision,
          allocations: [{ bill_id: 0, amount: deposit }],
        })
      }
    }
    console.log(unit.name, '在住演示租约', leases.length, '本次开单', issued)
  }
}
try {
  await populate('owner')
  await populate('other-owner')
} finally {
  await logout()
}

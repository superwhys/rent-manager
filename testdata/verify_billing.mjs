// V2 independent local API scenarios. Creates uniquely named demo data, never resets a database.
import assert from 'node:assert/strict'
import { login, logout, monthDay, later, read, requestID, selection } from './demo_client.mjs'

const suffix = requestID().slice(0, 6)
const day = (offset) => monthDay(offset, 15)
const dates = Array.from({ length: 7 }, (_, i) => day(i - 8))
const end = new Date(Date.parse(dates[6]) - 86400000).toISOString().slice(0, 10)

try {
  const { request: call } = await login('other-owner')
  const { request: agent, id: agentID } = await login('finance')
  const unit = await call('/units', 'POST', {
    name: '对月验收' + suffix,
    province: '广东',
    city: '深圳',
    address: '演示路',
  })
  const base = '/units/' + unit.id
  const type = await call('/room-types', 'POST', { name: '合同' + suffix })
  const power = await call('/meter-items', 'POST', {
    code: '分段用电' + suffix,
    unit: '度',
    unit_price: 100,
    calc_type: 'DIFFERENCE',
  })
  const reading = (n) => ({ meter_item_id: power.id, current_reading: n })
  const room = (room_no, meter = true) =>
    call(base + '/rooms', 'POST', {
      room_no,
      floor: 1,
      price: 200000,
      size: 30,
      room_type_id: type.id,
      meter_item_ids: meter ? [power.id] : [],
    })
  const plan = (tenant_id) => call(base + '/rent-bills/preview', 'POST', { tenant_id })
  const enterRoom = async (r, months, more = {}) => {
    const lease = {
      room_id: r.id,
      start_date: dates[0],
      end_date: end,
      deposit_months: 1,
      rent_payment_months: months,
      name: '住户' + r.room_no,
      openings: r.meter_items.length ? [{ meter_item_id: power.id, reading: 100 }] : [],
      ...more,
    }
    const quote = await call(base + '/tenants/preview', 'POST', lease)
    return call(base + '/tenants', 'POST', {
      ...lease,
      request_id: requestID(),
      preview_hash: quote.preview_hash,
    })
  }
  const account = (t, client = call) => client(base + '/tenants/' + t.id + '/account')
  const slot = (t, scheduled_date, kind = 'MONTHLY') =>
    call(
      `/rooms/${t.room_id}/meter-readings?tenant_id=${t.id}&scheduled_date=${scheduled_date}&kind=${kind}`,
    )
  const issue = (rows, expected = 0) =>
    call(
      base + '/rent-bills/generate',
      'POST',
      { request_id: requestID(), selections: rows.map(selection) },
      expected,
    )
  const pay = async (t, journal, allocations, client = call, code = 0) =>
    client(
      base + '/payments',
      'POST',
      {
        tenant_id: t.id,
        revision: journal.revision,
        allocations,
        amount: allocations.reduce((a, b) => a + b.amount, 0),
        request_id: requestID(),
      },
      code,
    )
  const part = (b, amount = b.balance) => ({ bill_id: b.id, amount, version: b.version })
  const act = (b, action, data = {}, code = 0, client = call) =>
    client(
      '/rent-bills/' + b.id + '/' + action,
      'POST',
      { version: b.version, request_id: requestID(), ...data },
      code,
    )
  const tenantA = await enterRoom(await room('101'), 1)
  const tenantB = await enterRoom(await room('102'), 3)
  const using = async (t, i, n, opts = {}) =>
    read(call, await slot(t, dates[i]), [reading(n)], opts)
  for (const t of [tenantA, tenantB]) {
    let n = 100
    for (const [i, delta] of [60, 40, 80, 50, 70, 60].entries()) {
      n += delta
      await using(t, i + 1, n)
    }
  }
  const a = await plan(tenantA.id)
  const b = await plan(tenantB.id)
  const initialA = await account(tenantA)
  const initialB = await account(tenantB)
  for (const [journal, total] of [
    [initialA, 200000],
    [initialB, 600000],
  ]) {
    assert.equal(journal.bills.length, 1)
    assert.equal(journal.bills[0].scheduled_date, dates[0])
    assert.equal(journal.outstanding, total)
    assert.equal(journal.deposit_received, 0)
    assert.equal(journal.payments.length, 0)
  }
  assert.deepEqual(
    a.map((g) => g.amount),
    [206000, 204000, 208000, 205000, 207000, 6000],
  )
  assert.deepEqual(
    b.map((g) => g.amount),
    [6000, 4000, 608000, 5000, 7000, 6000],
  )
  assert.equal(b[2].lines.filter((line) => line.kind === 'RENT').length, 3)
  const results = await issue([...a, ...b])
  for (const item of results)
    assert.ok(!item.error && item.bill_ids.length === 1, JSON.stringify(item))
  const totals = await call(base + '/rent-bills/summary')
  assert.equal(totals.amount, 2472000)
  assert.equal(totals.total, 14)
  assert.equal((await plan(tenantB.id)).length, 0)
  console.log('月付和季付各收 12360 元，7 个结算日逐笔核对通过')
  const groups = await call('/admin/permission-groups')
  const ids = groups
    .filter(
      (g) => g.builtin && ['rent_bill.view', 'rent_bill.collect'].includes(g.permission_codes[0]),
    )
    .map((g) => g.id)
  assert.equal(ids.length, 2)
  const [role] = await call('/roles/batch', 'POST', {
    roles: [{ name: '代收' + suffix, permission_group_ids: ids }],
  })
  const grant = base + '/accounts/' + agentID + '/roles'
  let priorRequest
  await call(grant, 'POST', { role_ids: [role.id] })
  try {
    const j = await account(tenantB)
    await pay(tenantB, j, [part(j.bills[0]), { bill_id: 0, amount: 200000 }])
    const restricted = await account(tenantB, agent)
    assert.equal('deposit_balance' in restricted, false)
    const unitBills = await agent(base + '/rent-bills?tenant_id=' + tenantB.id)
    const roomBills = await agent(
      '/rooms/' + tenantB.room_id + '/rent-bills?from_date=' + dates[2] + '&to_date=' + dates[2],
    )
    assert.equal(unitBills.length, 7)
    assert.equal(roomBills.length, 1)
    assert.equal(roomBills[0].scheduled_date, dates[2])
    assert(unitBills.every((b) => b.tenant_id === tenantB.id && !b.room_no))
    assert(!roomBills[0].room_no)
    assert.equal(restricted.payments[0].amount, 600000)
    assert(!restricted.payments[0].allocations.some((a) => !a.bill_id))
    await pay(tenantB, restricted, [{ bill_id: 0, amount: 100 }], agent, 207022)
    const target = restricted.bills[3]
    await act(target, 'cancel', { reason: '测试拒绝' }, 207022, agent)
    await act(target, 'regenerate', { preview_hash: 'x' }, 207022, agent)
    await agent(base + '/rent-bills/preview', 'POST', { tenant_id: tenantB.id }, 207022)
    priorRequest = {
      tenant_id: tenantB.id,
      amount: 208000,
      request_id: requestID(),
      revision: restricted.revision,
      allocations: [part(target, 208000)],
    }
    const received = await agent(base + '/payments', 'POST', priorRequest)
    assert.deepEqual(await agent(base + '/payments', 'POST', priorRequest), received)
    const limitedDetail = await agent('/rent-bills/' + target.id)
    assert(!limitedDetail.room_no && !('deposit_months' in limitedDetail))
    assert.equal(limitedDetail.history.length, 1)
    assert.equal(limitedDetail.meter_readings.length, 1)
    const limitedReport = await agent('/home/report?unit_id=' + unit.id)
    assert.equal(limitedReport.deposit_units, 0)
    assert(!('cash' in limitedReport))
    assert(limitedReport.months.every((e) => !e.deposit_in && !e.deposit_out))
    await agent('/units/' + unit.id + '/tenants', 'GET', undefined, 207022)
    await agent(base + '/meter-readings', 'GET', undefined, 207022)
    const afterPay = await account(tenantB)
    const paid = afterPay.bills[3]
    assert.equal(paid.balance, 400000)
    assert.equal(paid.items.find((i) => i.original.kind === 'METER').settled, 8000)
    assert.equal(paid.items.find((i) => i.original.kind === 'RENT').settled, 200000)
    await agent(
      '/payments/' + received.payment_ids[0] + '/reverse',
      'POST',
      { request_id: requestID(), reason: '权限测试', revision: afterPay.revision },
      207022,
    )
    const pending = await call('/home/tasks?unit_id=' + unit.id + '&kind=collect')
    assert.equal(pending.outstanding, 2472000 - 600000 - 208000)
    assert.equal(pending.rows.find((t) => t.bill_id === paid.id).amount, 400000)
    assert.equal(pending.outstanding_count, 13)
    assert.equal(pending.outstanding_leases, 2)
    assert(pending.rows.every((t) => t.description === '待收款' && !t.follow_up_date))
    console.log('代收权限、合并到账分配和往月待收通过')
  } finally {
    await call(grant, 'DELETE', { role_ids: [role.id] })
  }
  await agent(base + '/rent-bills/summary', 'GET', undefined, 207022)
  await agent(base + '/payments', 'POST', priorRequest, 207022)
  await agent('/rent-bills/' + priorRequest.allocations[0].bill_id, 'GET', undefined, 207022)
  await agent('/home/report?unit_id=' + unit.id, 'GET', undefined, 207022)
  const firstBill = (await account(tenantA)).bills[0]
  const preview = await call('/rent-bills/' + firstBill.id)
  assert.equal(preview.regeneration.amount, firstBill.total_amount)
  await act(firstBill, 'regenerate', { preview_hash: '已失效' }, 206017)
  await act(firstBill, 'regenerate', { preview_hash: preview.regeneration.preview_hash })
  const journal = await account(tenantA)
  assert.equal(journal.bills[0].status, 'CANCELLED')
  const replacement = journal.bills.at(-1)
  assert.equal(replacement.replaces_id, firstBill.id)
  await act(replacement, 'adjustments', {
    item_id: replacement.items[0].id,
    waive: true,
    reason: '定向免租',
  })
  assert.equal((await plan(tenantA.id)).length, 0)
  console.log('原子重新生成和单项免收通过')
  const c = await enterRoom(await room('103'), 3)
  await read(call, await slot(c, dates[2]), [{ ...reading(160), combine_gap: true }])
  const combined = (await plan(c.id)).find((g) => g.scheduled_date === dates[2])
  assert.equal(combined.amount, 6000)
  await issue([combined])
  const prev = await account(c)
  await pay(c, prev, [part(prev.bills[0]), part(prev.bills[1])])
  const adjusted = await using(c, 1, 130, { confirm_changes: true, transfer_credit: true })
  assert.equal(adjusted.preview.changes[0].delta, -3000)
  assert.equal(adjusted.preview.extra[0].amount, 3000)
  assert.equal(adjusted.preview.transferable, 3000)
  const updated = await account(c)
  assert.equal(updated.outstanding, 0)
  assert.equal(updated.credit, 0)
  assert.equal(
    updated.bills.reduce((sum, b) => sum + b.meter_fee, 0),
    6000,
  )
  assert.equal(updated.bills[1].meter_readings[0].usage_amount, 60)
  const adjustedAgain = await using(c, 1, 135, { confirm_changes: true, transfer_credit: true })
  assert.deepEqual(adjustedAgain.preview.changes.map((row) => row.delta).sort(), [-500, 500])
  assert.equal(adjustedAgain.preview.transferable, 500)
  const twice = await account(c)
  assert.equal(
    twice.bills.reduce((sum, b) => sum + b.meter_fee, 0),
    6000,
  )
  assert.equal(twice.changes.length, 0)
  assert.equal(twice.outstanding, 0, '再次调增的 5 元水电应从原单转入')
  assert.equal(twice.credit, 0)
  assert.equal(twice.payments.filter((p) => p.kind === 'RECEIPT').length, 1)
  await using(c, 1, 136, { defer_review: true })
  const draftReview = await account(c)
  assert.equal(draftReview.review_required, true)
  assert.equal((await slot(c, dates[1])).readings[0].current_reading, 135)
  await call('/rooms/' + c.room_id + '/meter-readings', 'PUT', {
    request_id: requestID(),
    tenant_id: c.id,
    revision: draftReview.revision,
    review_id: draftReview.reviews[0].id,
    reject: true,
  })
  assert.equal((await account(c)).review_required, false)
  assert.equal((await slot(c, dates[1])).readings[0].current_reading, 135)
  console.log('跨月补抄原始快照不变，暂存与驳回不改已确认的 60 度')
  const split = await enterRoom(await room('106'), 1)
  await using(split, 1, 110)
  const dayPlan = (fee_kind) =>
    call(base + '/rent-bills/preview', 'POST', {
      tenant_id: split.id,
      from_date: dates[1],
      to_date: dates[1],
      fee_kind,
    })
  const all = await dayPlan()
  assert.equal(all[0].amount, 201000)
  const meters = await dayPlan('METER')
  assert.equal(meters[0].amount, 1000)
  assert.equal(meters[0].lines.length, 1)
  const lateRoom = await enterRoom(await room('107'), 1)
  const unready = (await plan(lateRoom.id)).find((g) => g.scheduled_date === dates[1])
  const mixed = await call(base + '/rent-bills/generate', 'POST', {
    request_id: requestID(),
    selections: [selection(meters[0]), { ...selection(unready), allow_missing: false }],
  })
  assert.equal(mixed[0].bill_ids.length, 1)
  assert.match(mixed[1].error, /抄表/)
  await issue(all, 206017)
  const rentOnly = await dayPlan()
  assert.equal(rentOnly[0].amount, 200000)
  assert.equal(rentOnly[0].lines[0].kind, 'RENT')
  const missing = await call('/home/tasks?kind=unissued&unit_id=' + unit.id + '&fee_kind=RENT')
  assert(missing.rows.some((t) => t.tenant_id === split.id && t.date === dates[1]))
  await issue(rentOnly)
  assert.equal((await dayPlan()).length, 0)
  const prior = await call(base + '/rent-bills/summary?tenant_id=' + split.id + '&limit=1')
  assert.equal(prior.amount, 401000)
  assert.equal(prior.total, 3)
  assert.equal(prior.bills.length, 1)
  const meterRows = await call(base + '/rent-bills?fee_kind=METER&tenant_id=' + split.id)
  assert.equal(meterRows.length, 1)
  assert.equal(meterRows[0].total_amount, 1000)
  await call(base + '/rent-bills/generate', 'POST', {
    request_id: requestID(),
    selections: [{ ...selection(unready), allow_missing: true }],
  })
  await using(lateRoom, 1, 100)
  const extra = (await plan(lateRoom.id)).find((g) => g.scheduled_date === dates[1])
  assert.equal(extra.lines.length, 1)
  assert.equal(extra.lines[0].kind, 'METER')
  assert.equal(extra.amount, 0)
  await issue([extra])
  const finalMeter = (await account(lateRoom)).bills.at(-1)
  assert.equal(finalMeter.status, 'PAID')
  assert.equal(finalMeter.total_amount, 0)
  console.log('一户缺表不阻断其他户，先开水电仍可查漏租金，后补零用量不催收')
  const priced = await enterRoom(await room('105', false), 3)
  const planned = await plan(priced.id)
  const priceBody = {
    tenant_id: priced.id,
    room_id: priced.room_id,
    adjust_terms: true,
    monthly_rent: 220000,
    rent_payment_months: 2,
    reason: '双方确认调价',
    effective_from: dates[1],
    end_date: priced.end_date,
    version: priced.version,
  }
  const priceApi = base + '/tenants/' + priced.id + '/terms'
  const quoteChange = () => call(base + '/tenants/preview', 'POST', priceBody)
  const priceDraft = await quoteChange()
  assert.deepEqual(
    priceDraft.changes.map((row) => row.delta),
    [20000, 20000],
  )
  const pricedAccount = await account(priced)
  await pay(priced, pricedAccount, [part(pricedAccount.bills[0])])
  await call(
    priceApi,
    'POST',
    { ...priceBody, request_id: requestID(), preview_hash: priceDraft.preview_hash },
    208009,
  )
  const ready = await quoteChange()
  const change = { ...priceBody, request_id: requestID(), preview_hash: ready.preview_hash }
  const changed = await call(priceApi, 'POST', change)
  assert.deepEqual(await call(priceApi, 'POST', change), changed)
  assert.equal(changed.end_date, priced.end_date)
  assert.equal(changed.renewals.length, 0)
  assert.equal(changed.deposit_amount, 200000)
  assert.equal(changed.terms[1].payment_from, 3)
  await issue([planned[0]], 206018)
  const pending = await account(priced)
  assert.equal(pending.bills[0].total_amount, 600000)
  await act(pending.bills[0], 'adjustments', {
    reason: '确认调价差额',
    preview_hash: pending.revision,
  })
  const applied = await account(priced)
  assert.equal(applied.outstanding, 40000)
  assert.equal(applied.bills[0].items[1].original.amount, 200000)
  assert.equal(applied.bills[0].items[1].amount, 220000)
  assert.equal(applied.changes.length, 0)
  await issue([planned[0]], 206017)
  assert.deepEqual(
    (await plan(priced.id)).map((row) => row.amount),
    [440000, 220000],
  )
  console.log('独立调价、原单保留、付款间隔变更及过期预览保护通过')
  const d = await enterRoom(await room('104', false), 1, {
    start_date: day(-1),
    end_date: later(365),
    monthly_rent: 203000,
    deposit_months: undefined,
    deposit_amount: 200000,
  })
  const beforeCheckout = await account(d)
  await pay(d, beforeCheckout, [{ bill_id: 0, amount: 200000 }])
  const out = base + '/tenants/' + d.id + '/checkout'
  const checkoutDate = new Date(Date.parse(d.start_date) + 86400_000 * 14)
    .toISOString()
    .slice(0, 10)
  const inProgress = {
    version: d.version,
    checkout_date: checkoutDate,
    last_rent_date: new Date(Date.parse(checkoutDate) - 86400_000).toISOString().slice(0, 10),
  }
  const managerGroupIDs = groups
    .filter(
      (g) =>
        g.builtin && ['room.view', 'tenant.view', 'tenant.manage'].includes(g.permission_codes[0]),
    )
    .map((g) => g.id)
  assert.equal(managerGroupIDs.length, 3)
  const [manager] = await call('/roles/batch', 'POST', {
    roles: [{ name: '交房管家' + suffix, permission_group_ids: managerGroupIDs }],
  })
  await call(grant, 'POST', { role_ids: [manager.id] })
  try {
    await agent(out + '/preview', 'POST', inProgress, 207022)
    const delegated = await agent(out + '/preview', 'POST', { ...inProgress, deferred: true })
    assert(delegated.pending && delegated.bills.length === 0)
    await agent(
      out + '/preview',
      'POST',
      { ...inProgress, deferred: true, deposit_refund: 100 },
      209009,
    )
    await agent(
      out + '/preview',
      'POST',
      { ...inProgress, deferred: true, readings: [reading(0)] },
      207022,
    )
    await agent(base + '/payments', 'POST', priorRequest, 207022)
  } finally {
    await call(grant, 'DELETE', { role_ids: [manager.id] })
  }
  const initial = await call(out + '/preview', 'POST', inProgress)
  assert(initial.outstanding > 0 && initial.outstanding < 200000)
  const body = {
    ...inProgress,
    offsets: [{ bill_id: beforeCheckout.bills[0].id, amount: initial.outstanding }],
    deposit_refund: 200000 - initial.outstanding,
  }
  const finalQuote = await call(out + '/preview', 'POST', body)
  assert.equal(finalQuote.pending, false)
  const confirm = { ...body, preview_hash: finalQuote.preview_hash, request_id: requestID() }
  const archive = await call(out, 'POST', confirm)
  assert.deepEqual(await call(out, 'POST', confirm), archive)
  const check = await account(d)
  assert.equal(check.deposit_balance, 0)
  assert.equal(check.outstanding, 0)
  assert.equal(check.settlements.length, 1)
  assert.equal(check.settlements[0].lines[0].settled, initial.outstanding)
  assert.equal(check.settlements[0].offset, initial.outstanding)
  assert.equal(check.settlements[0].deposit_refund, 200000 - initial.outstanding)
  const depositReturn = check.payments.find((p) => p.kind === 'DEPOSIT_RETURN')
  await call('/payments/' + depositReturn.id + '/reverse', 'POST', {
    revision: check.revision,
    request_id: requestID(),
    reason: '实退登记修正',
  })
  const changedReturn = await account(d)
  assert.equal(changedReturn.deposit_balance, body.deposit_refund)
  assert.equal(changedReturn.settlements[0].deposit_balance, 0)
  assert.equal((await call(base + '/tenants/' + d.id)).refund, 0)
  const tasks = await call('/home/tasks?unit_id=' + unit.id + '&kind=checkout')
  assert(tasks.rows.some((x) => x.tenant_id === d.id))
  const reminder = {
    ...inProgress,
    version: (await call(base + '/tenants/' + d.id)).version,
    deposit_refund: body.deposit_refund,
  }
  const secondQuote = await call(out + '/preview', 'POST', reminder)
  const done = await call(out, 'POST', {
    ...reminder,
    preview_hash: secondQuote.preview_hash,
    request_id: requestID(),
  })
  assert.equal(done.settlement_version, 2)
  assert.equal((await account(d)).deposit_balance, 0)
  console.log('退租逐笔抵扣、实退押金与防止重复结算通过', unit.name)
} finally {
  await logout()
}

import assert from 'node:assert/strict'
import { login, logout, monthDay, later, requestID, read, selection } from './demo_client.mjs'

const suffix = requestID().slice(0, 6)
const day = (d) => monthDay(-3, d)
try {
  const { request: call } = await login('other-owner')
  const unit = await call('/units', 'POST', {
    name: '交接验收' + suffix,
    province: '广东',
    city: '深圳',
    address: '演示路',
  })
  const base = '/units/' + unit.id
  const tenants = base + '/tenants'
  const type = await call('/room-types', 'POST', { name: '交接' + suffix })
  const power = await call('/meter-items', 'POST', {
    code: '交接电' + suffix,
    unit: '度',
    unit_price: 80,
    calc_type: 'DIFFERENCE',
  })
  const meter = (n) => ({ meter_item_id: power.id, current_reading: n })
  const room = (room_no) =>
    call(base + '/rooms', 'POST', {
      room_no,
      price: 310000,
      size: 28,
      floor: 1,
      room_type_id: type.id,
      meter_item_ids: [power.id],
    })
  const create = (r, start, n) => ({
    room_id: r.id,
    start_date: start,
    end_date: later(365),
    monthly_rent: 310000,
    rent_payment_months: 3,
    deposit_months: 0,
    openings: n == null ? [] : [{ meter_item_id: power.id, reading: n }],
  })
  const enter = async (r, start, n, expected = 0) => {
    const input = create(r, start, n)
    const quote = await call(tenants + '/preview', 'POST', input)
    return call(
      tenants,
      'POST',
      { ...input, preview_hash: quote.preview_hash, request_id: requestID() },
      expected,
    )
  }
  const journal = (t) => call(tenants + '/' + t.id + '/account')
  const leave = async (t, date, n, additional = {}) => {
    const url = tenants + '/' + t.id + '/checkout'
    const params = {
      version: t.version,
      checkout_date: date,
      readings: n == null ? [] : [meter(n)],
      checkout_remark: '测试交接',
      follow_up_date: later(1),
      ...additional,
    }
    const quote = await call(url + '/preview', 'POST', params)
    const body = { ...params, request_id: requestID(), preview_hash: quote.preview_hash }
    const res = await call(url, 'POST', body)
    assert.deepEqual(await call(url, 'POST', body), res)
    return quote
  }
  const slot = (t, day, kind = 'MONTHLY') =>
    call(
      '/rooms/' +
        t.room_id +
        '/meter-readings?tenant_id=' +
        t.id +
        '&scheduled_date=' +
        day +
        '&kind=' +
        kind,
    )
  const r = await room('101')
  const first = await enter(r, day(1), 100)
  const checkIn = await journal(first)
  assert.equal(checkIn.bills.length, 1)
  assert.equal(checkIn.outstanding, 930000)
  assert.equal(checkIn.deposit_amount, 0)
  await leave(first, day(8), 140)
  await call(tenants + '/preview', 'POST', create(r, day(8), 137), 205029)
  const second = await enter(r, day(8))
  const secondStart = await slot(second, day(8), 'OPEN')
  assert.equal(secondStart.readings[0].current_reading, 140)
  assert.equal(
    secondStart.readings[0].shared_point_id,
    (await slot(first, day(8), 'CLOSE')).readings[0].id,
  )
  await leave(second, day(17), 175)
  const third = await enter(r, day(17), 175)
  await leave(third, day(27), 220, { last_rent_date: day(27) })
  await enter(r, day(27), 220, 208013)
  const totals = []
  for (const t of [first, second, third]) {
    const account = await journal(t)
    totals.push(account.bills.reduce((sum, b) => sum + b.meter_fee, 0))
    const rows = await call(base + '/rent-bills?tenant_id=' + t.id)
    assert(rows.length === account.bills.length && rows.every((b) => b.tenant_id === t.id))
  }
  assert.deepEqual(totals, [3200, 2800, 3600])
  assert.equal(
    totals.reduce((a, b) => a + b, 0),
    9600,
  )
  console.log('同一房间同月三次交接按 40、35、45 度独立结算，共 96 元')
  for (const t of [first, second]) {
    const a = await journal(t)
    await call(base + '/payments', 'POST', {
      tenant_id: t.id,
      revision: a.revision,
      request_id: requestID(),
      amount: a.outstanding,
      allocations: a.bills
        .map((b) => ({ bill_id: b.id, amount: b.balance, version: b.version }))
        .filter((row) => row.amount > 0),
    })
  }
  const closing = await slot(first, day(8), 'CLOSE')
  const api = '/rooms/' + r.id + '/meter-readings'
  const adjust = {
    tenant_id: first.id,
    kind: 'CLOSE',
    scheduled_date: day(8),
    revision: closing.revision,
    readings: [meter(145)],
  }
  const proposal = await call(api + '/preview', 'POST', adjust)
  assert.equal(proposal.handover?.tenant_id, second.id)
  assert.equal(proposal.handover.changes[0].delta, -400)
  assert.equal(proposal.changes[0].delta, 400)
  const updateBoth = {
    ...adjust,
    preview_hash: proposal.preview_hash,
    request_id: requestID(),
    confirm_changes: true,
  }
  await call(api, 'PUT', updateBoth, 205029)
  const confirmed = { ...updateBoth, request_id: requestID(), confirm_handover: true }
  const changeResult = await call(api, 'PUT', confirmed)
  assert.deepEqual(await call(api, 'PUT', confirmed), changeResult)
  assert.equal((await journal(first)).outstanding, 400)
  assert.equal((await journal(second)).credit, 400)
  assert.equal((await journal(first)).payments.length, 1)
  assert.equal((await journal(second)).payments.length, 1)
  const afterFirst = await slot(first, day(8), 'CLOSE')
  const afterSecond = await slot(second, day(8), 'OPEN')
  assert.equal(afterFirst.readings[0].id, afterSecond.readings[0].shared_point_id)
  assert.equal(afterSecond.readings[0].current_reading, 145)
  assert.equal((await journal(second)).changes.length, 0)
  assert.equal((await slot(third, day(17), 'OPEN')).readings[0].current_reading, 175)
  console.log('共用交接点更正后前户待收 4 元、后户多收 4 元，不跨租客抵消')
  const other = await room('102')
  const out = await enter(other, day(1), 80)
  await leave(out, day(3), 100)
  const active = await enter(other, day(6))
  const open = await slot(active, day(6), 'OPEN')
  await read(call, open, [meter(110)])
  assert.equal((await slot(active, day(6), 'OPEN')).readings[0].vacant_usage, 10)
  const regular = monthDay(-2, 6)
  const at = monthDay(-2, 8) + 'T09:45:00+08:00'
  await read(call, await slot(active, regular), [{ ...meter(140), reading_time: at }])
  const reading = await slot(active, regular)
  assert.equal(reading.total_fee, 2400)
  assert.equal(reading.readings[0].usage_amount, 30)
  const due = monthDay(-1, 6)
  const next = await slot(active, due)
  assert.equal(next.readings[0].previous_reading, 140)
  assert.equal(next.scheduled_date, due)
  await read(call, next, [{ ...meter(160), new_baseline: 5 }], {
    kind: 'REPLACE',
    scheduled_date: monthDay(-2, 19),
  })
  await read(call, await slot(active, due), [meter(15)])
  const afterSwap = await slot(active, due)
  assert.equal(afterSwap.total_fee, 2400)
  assert.equal(afterSwap.readings[0].segments.length, 2)
  assert.equal(afterSwap.readings[0].segments[0].previous_reading, 140)
  assert.equal(afterSwap.readings[0].segments[1].previous_reading, 5)
  const groups = await call(base + '/rent-bills/preview', 'POST', { tenant_id: active.id })
  const selected = groups.filter(
    (row) => row.scheduled_date === regular || row.scheduled_date === due,
  )
  const issued = await call(base + '/rent-bills/generate', 'POST', {
    selections: selected.map(selection),
    request_id: requestID(),
  })
  assert.equal(issued.length, 2)
  assert(issued.every((i) => !i.error))
  console.log('空置 10 度归房东，租客仅 30 度，迟抄不动日程，换表前后分段计量')
  const delayed = await room('103')
  const former = await enter(delayed, day(3), 0)
  await leave(former, day(8), undefined, { deferred: true })
  const current = await enter(delayed, day(8))
  const delayedEnd = await slot(former, day(8), 'CLOSE')
  assert.equal(delayedEnd.missing_count, 1)
  await read(call, delayedEnd, [meter(15)])
  const linked = await slot(current, day(8), 'OPEN')
  assert.equal(linked.readings[0].current_reading, 15)
  assert(linked.readings[0].shared_point_id)
  const tooLate = await slot(former, day(8), 'CLOSE')
  const body = {
    tenant_id: former.id,
    revision: tooLate.revision,
    scheduled_date: day(8),
    kind: 'CLOSE',
    readings: [meter(16)],
  }
  const path = '/rooms/' + delayed.id + '/meter-readings'
  const update = await call(path + '/preview', 'POST', body)
  await call(
    path,
    'PUT',
    { ...body, preview_hash: update.preview_hash, request_id: requestID() },
    205029,
  )
  assert.equal((await slot(former, day(8), 'CLOSE')).readings[0].current_reading, 15)
  const settled = await leave({ ...former, version: former.version + 1 }, day(8))
  assert.equal(settled.missing_count, 0)
  assert.equal((await call('/rooms/' + delayed.id)).has_tenant, true)
  console.log('交房后补抄自动衔接新租客，拒绝单边改表，结清旧约不改变新房态')
} finally {
  await logout()
}

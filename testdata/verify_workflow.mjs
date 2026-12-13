// 只对已导入 seed_demo.sql 的本地测试库运行。每次追加独立房源并保留结果供检查。
import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'

import {
  login,
  logout,
  month,
  today,
  monthDay,
  later,
  requestID,
  read,
  selection,
} from './demo_client.mjs'

const suffix = randomBytes(3).toString('hex')
try {
  const { request: owner, id: ownerID } = await login('other-owner')
  const { request: reader, id } = await login('reader')
  const { request: outsider, id: outsiderID } = await login('manager')
  const roomType = await owner('/room-types', 'POST', { name: 'T' + suffix })
  const water = await owner('/meter-items', 'POST', {
    code: '水费' + suffix,
    unit: '吨',
    unit_price: 450,
    calc_type: 'DIFFERENCE',
  })
  const service = await owner('/meter-items', 'POST', {
    code: '服务费' + suffix,
    unit_price: 3500,
    calc_type: 'FIXED',
  })
  const power = await owner('/meter-items', 'POST', {
    code: '电费' + suffix,
    unit: '度',
    unit_price: 85.5,
    calc_type: 'DIRECT',
  })
  const unit = await owner('/units', 'POST', {
    name: '验收公寓' + suffix,
    province: '广东省',
    city: '深圳市',
    address: '测试路 1 号',
    default_meter_item_ids: [water.id, service.id],
  })
  const base = '/units/' + unit.id
  const newRoom = {
    room_no: '301',
    floor: 3,
    price: 250000,
    size: 36,
    room_type_id: roomType.id,
    meter_item_ids: [power.id],
  }
  const room = await owner(base + '/rooms', 'POST', newRoom)
  const roomPath = '/rooms/' + room.id
  assert.equal(room.is_active, true)
  assert.equal(room.meter_items.length, 3)
  await owner(base + '/rooms', 'POST', newRoom, 202012)
  await owner('/meter-items/' + water.id, 'DELETE', undefined, 204009)
  const vacancy = await owner(base + '/rooms', 'POST', { ...newRoom, room_no: '302' })
  const tenants = base + '/tenants'
  const lease = {
    room_id: room.id,
    start_date: monthDay(-3),
    end_date: later(20),
    deposit_months: 1,
    rent_payment_months: 3,
    openings: [{ meter_item_id: water.id, reading: 10 }],
  }
  const quote = await owner(tenants + '/preview', 'POST', lease)
  assert.equal(quote.first_total, 1003500)
  assert.equal(quote.months[2].charges[0].due_date, lease.start_date)
  await owner(tenants + '/preview', 'POST', { ...lease, deposit_amount: 0 }, 208005)
  await owner(tenants + '/preview', 'POST', { ...lease, rent_payment_months: 0 }, 208014)
  const confirmation = {
    ...lease,
    preview_hash: quote.preview_hash,
    request_id: requestID(),
    collect_on_check_in: true,
    payment_remark: '确认入住实收',
  }
  const tenant = await owner(tenants, 'POST', confirmation)
  assert.deepEqual(await owner(tenants, 'POST', confirmation), tenant)
  await owner(tenants, 'POST', { ...confirmation, name: '改一个字段' }, 206023)
  await owner(tenants, 'POST', { ...confirmation, collect_on_check_in: false }, 206023)
  assert.equal(tenant.name, '')
  assert.equal(tenant.phone, '')
  assert.equal(tenant.monthly_rent, 250000)
  assert.equal((await owner(roomPath)).has_tenant, true)
  assert.equal((await owner(base)).monthly_rent_amount, '2,500.00')
  assert((await owner('/home')).lease_alerts.some((a) => a.unit_id === unit.id && a.count === 1))
  await owner(tenants, 'POST', { ...confirmation, request_id: requestID() }, 208007)
  await owner(roomPath, 'PUT', { is_active: true }, 202010)
  await outsider(tenants, 'GET', undefined, 207022)
  console.log('房源、房间、入住和到期提醒通过', unit.id, room.id)
  const groups = await owner('/admin/permission-groups')
  const ids = groups
    .filter(
      (g) =>
        g.builtin && ['meter_reading.view', 'meter_reading.manage'].includes(g.permission_codes[0]),
    )
    .map((g) => g.id)
  assert.equal(ids.length, 2)
  const [role] = await owner('/roles/batch', 'POST', {
    roles: [{ name: '测试抄表' + suffix, permission_group_ids: ids }],
  })
  const grant = base + '/accounts/' + id + '/roles'
  await owner(base + '/accounts/' + ownerID + '/roles', 'POST', { role_ids: [role.id] }, 207020)
  await owner(grant, 'POST', { role_ids: [role.id] })
  await reader(base + '/accounts/' + outsiderID + '/roles', 'POST', { role_ids: [role.id] }, 207012)
  const list = await reader('/units')
  assert.deepEqual(Object.keys(list.find((u) => u.id === unit.id)).sort(), [
    'access_type',
    'id',
    'is_owner',
    'name',
  ])
  const readings = base + '/meter-readings?period_month=' + monthDay(-2).slice(0, 7)
  const input = roomPath + '/meter-readings'
  const state = await reader(readings)
  assert.equal(state.rooms.length, 1)
  assert.equal(state.missing_count, 2)
  for (const path of [
    tenants,
    base + '/rent-bills',
    '/home/report?unit_id=' + unit.id,
    base + '/rooms',
  ])
    await reader(path, 'GET', undefined, 207022)
  const tenantGroup = groups.find((g) => g.builtin && g.permission_codes[0] === 'tenant.view')
  assert(tenantGroup)
  const [viewer] = await owner('/roles/batch', 'POST', {
    roles: [{ name: '租约查看' + suffix, permission_group_ids: [tenantGroup.id] }],
  })
  await owner(grant, 'POST', { role_ids: [viewer.id] })
  assert.equal((await reader(tenants))[0].id, tenant.id)
  await reader(tenants, 'POST', lease, 207022)
  assert.equal((await reader(readings)).rooms.length, 1)
  await owner(grant, 'DELETE', { role_ids: [viewer.id] })
  await reader(tenants, 'GET', undefined, 207022)
  assert.equal((await reader(readings)).rooms.length, 1)
  console.log('禁止自我授权、禁止转授权、多角色叠加与单独撤销通过')
  const current = tenants + '/' + tenant.id
  const account = () => owner(current + '/account')
  await reader(current + '/account', 'GET', undefined, 207022)
  const scheduled = monthDay(-2)
  const row = state.rooms[0]
  await reader(
    input + '/preview',
    'POST',
    {
      tenant_id: tenant.id,
      revision: row.revision,
      scheduled_date: scheduled,
      kind: 'MONTHLY',
      readings: [{ meter_item_id: service.id, current_reading: 0 }],
    },
    205021,
  )
  const preview = () => owner(base + '/rent-bills/preview', 'POST', { tenant_id: tenant.id })
  const issue = (choices, id = requestID(), code = 0) =>
    owner(
      base + '/rent-bills/generate',
      'POST',
      { request_id: id, selections: choices.map(selection) },
      code,
    )
  const before = await preview()
  const checkedIn = await account()
  assert.equal(checkedIn.bills.length, 1)
  const first = checkedIn.bills[0].id
  assert.equal(checkedIn.bills[0].total_amount, 753500)
  assert.equal(checkedIn.bills[0].balance, 0)
  assert.equal(checkedIn.deposit_received, 250000)
  assert.equal(checkedIn.payments.length, 1)
  assert.equal(checkedIn.payments[0].amount, 1003500)
  assert.equal(checkedIn.payments[0].reason, '确认入住实收')
  assert.equal(before[0].scheduled_date, scheduled)
  assert.equal(before[0].missing, 2)
  await issue([before[0]], requestID(), 206015)
  const waterReading = (n) => ({ meter_item_id: water.id, current_reading: n })
  await read(reader, row, [waterReading(13), { meter_item_id: power.id, current_reading: 7 }])
  const after = await preview()
  assert.equal(after[0].amount, 5449)
  const rid = requestID()
  const created = await issue([after[0]], rid)
  assert.deepEqual(await issue([after[0]], rid), created)
  const second = created[0].bill_ids[0]
  assert.ok(first && second)
  const path = '/rent-bills/' + second
  const original = await owner(path)
  assert.equal(original.meter_readings.length, 2)
  assert.equal(original.fixed_items.length, 1)
  const transaction = (data, code = 0) =>
    owner(base + '/payments', 'POST', { tenant_id: tenant.id, ...data }, code)
  let journal = await account()
  assert.equal(journal.deposit_balance, 250000)
  assert.equal(journal.outstanding, 5449)
  const cash = (amount, id = requestID()) => ({
    request_id: id,
    amount,
    revision: journal.revision,
    allocations: [
      { bill_id: second, amount, version: journal.bills.find((b) => b.id === second).version },
    ],
  })
  const now = Date.now()
  const forged = {
    ...cash(5000),
    channel: 'WECHAT',
    occurred_at: new Date(now + 86400_000).toISOString(),
  }
  const partial = await transaction(forged)
  const saved = (await account()).payments.find((p) => p.id === partial.payment_ids[0])
  assert.equal(saved.channel, '')
  assert.ok(
    Date.parse(saved.occurred_at) >= now - 1000 &&
      Date.parse(saved.occurred_at) <= Date.now() + 1000,
  )
  assert.deepEqual(await transaction(forged), partial)
  await transaction({ ...forged, amount: 2000 }, 206023)
  assert.equal(
    (await account()).payments.find((p) => p.id === saved.id).occurred_at,
    saved.occurred_at,
  )
  assert.equal((await account()).outstanding, 449)
  await transaction(cash(5000), 206017)
  journal = await account()
  await owner('/payments/' + partial.payment_ids[0] + '/reverse', 'POST', {
    request_id: requestID(),
    reason: '演示冲正',
    revision: journal.revision,
  })
  journal = await account()
  assert.equal(journal.outstanding, 5449)
  await transaction(cash(5449))
  const stored = await owner(path)
  assert.equal(stored.status, 'PAID')
  await owner(
    path + '/cancel',
    'POST',
    { request_id: requestID(), version: stored.version, reason: '测试已收保护' },
    206021,
  )
  assert.equal((await owner(base)).current_month_received_amount, 758949)
  const report = await owner('/home/report?unit_id=' + unit.id + '&period_month=' + month)
  assert.equal(report.months.at(-1).net_income, 758949)
  assert.equal(report.months.at(-1).deposit_in, 250000)
  assert.equal(report.months.at(-3).received, 5449)
  const proposed = await read(reader, (await reader(readings)).rooms[0], [waterReading(14)])
  assert.equal(proposed.preview.requires_review, true)
  assert.equal(proposed.preview.changes, null)
  journal = await account()
  assert.equal(journal.reviews.length, 1)
  assert.equal((await owner(path)).review_required, true)
  await transaction(cash(1), 206018)
  assert.equal((await reader(readings)).rooms[0].pending_review, true)
  const review = { room_id: room.id, tenant_id: tenant.id, revision: journal.revision }
  const approved = await read(owner, review, [], {
    review_id: journal.reviews[0].id,
    confirm_changes: true,
  })
  assert.equal(approved.preview.changes[0].delta, 450)
  assert.equal((await owner(path)).total_amount, 5899)
  assert.deepEqual((await owner(path)).meter_readings, original.meter_readings)
  journal = await account()
  assert.equal(journal.outstanding, 450)
  console.log('合单防重、分次收款、冲正、到账报表、抄表员更正和原始快照通过')
  await owner(grant, 'DELETE', { role_ids: [role.id] })
  await reader(readings, 'GET', undefined, 207022)
  assert(!(await reader('/units')).some((u) => u.id === unit.id))
  const edit = await owner(current, 'PUT', {
    name: '测试租客',
    phone: '13800000000',
    version: tenant.version,
    remark: '修改测试',
  })
  assert.equal(edit.name, '测试租客')
  const cleared = await owner(current, 'PUT', { name: ' ', phone: '', version: edit.version })
  assert.equal(cleared.name, '')
  const renewal = {
    version: cleared.version,
    end_date: later(380),
    monthly_rent: 268000,
    rent_payment_months: 3,
  }
  const renewPreview = await owner(tenants + '/preview', 'POST', {
    ...renewal,
    tenant_id: tenant.id,
    room_id: room.id,
  })
  const renewed = await owner(current + '/renew', 'POST', {
    ...renewal,
    request_id: requestID(),
    preview_hash: renewPreview.preview_hash,
  })
  assert.equal(renewed.renewals.length, 1)
  assert.equal(renewed.monthly_rent, 250000)
  assert.equal((await owner(roomPath)).price, 250000)
  assert.equal((await owner(roomPath)).current_rent, 250000)
  const end = {
    version: renewed.version,
    checkout_date: today,
    checkout_remark: '退租待抄',
    deferred: true,
    follow_up_date: later(1),
  }
  await owner(current + '/checkout/preview', 'POST', { ...end, version: edit.version }, 208009)
  const check = await owner(current + '/checkout/preview', 'POST', end)
  assert.ok(check.missing_count > 0)
  await owner(current + '/checkout', 'POST', {
    ...end,
    request_id: requestID(),
    preview_hash: check.preview_hash,
  })
  assert.equal((await owner(roomPath)).is_active, true)
  await owner(roomPath, 'DELETE', undefined, 202011)
  await owner('/rooms/' + vacancy.id, 'DELETE')
  const next = { ...lease, start_date: today, end_date: later(380), monthly_rent: 230000 }
  const nextQuote = await owner(tenants + '/preview', 'POST', next)
  const replacement = await owner(tenants, 'POST', {
    ...next,
    request_id: requestID(),
    preview_hash: nextQuote.preview_hash,
  })
  assert.notEqual(replacement.id, tenant.id)
  const tasks = await owner('/home/tasks?unit_id=' + unit.id)
  assert(tasks.rows.some((t) => t.kind === 'checkout' && t.tenant_id === tenant.id))
  assert(tasks.rows.some((t) => t.kind === 'collect' && t.tenant_id === replacement.id))
  assert(tasks.rows.some((t) => t.kind === 'deposit' && t.tenant_id === replacement.id))
  assert(!tasks.rows.some((t) => t.kind === 'issue' && t.tenant_id === replacement.id))
  assert.equal((await owner('/rent-bills/' + first)).base_rent, 750000)
  console.log('撤权、续租生效、退租保留欠款、同月换租和历史保护通过')
} finally {
  await logout()
}

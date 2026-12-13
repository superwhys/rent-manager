import assert from 'node:assert/strict'
import test from 'node:test'
import { leaseTitle, rentStatus, parseCents, validPhone, leaseDate, paymentLabel } from '../src/utils/tenants.ts'
import { shanghaiDate } from '../src/utils/format.ts'

test('到期提醒以北京时间和自然日计算，归档优先于到期', () => {
  assert.equal(shanghaiDate(new Date('2026-12-31T16:00:00Z')), '2027-01-01')
  const today = '2026-12-13'
  const status = (end_date, checkout_date = null) =>
    rentStatus({ end_date, checkout_date }, today)
  assert.equal(status('2027-01-12').expiring, true)
  assert.equal(status('2027-01-13').expiring, false)
  assert.equal(status(today).label, '今天到期')
  assert.equal(status('2026-12-11').label, '已到期 2 天')
  assert.equal(status('2026-12-10', today).expiring, false)
})

test('租金和押金精确到分，拒绝空值、负值和超限金额', () => {
  for (const value of ['', ' ', '1e2', '-1', '3.123', '12.', '90071992547409.92'])
    assert.equal(parseCents(value), undefined)
  assert.equal(parseCents('0'), 0)
  assert.equal(parseCents('1200.1'), 120010)
  assert.equal(parseCents('43.56'), 4356)
  assert.equal(parseCents('90071992547409.91'), Number.MAX_SAFE_INTEGER)
})

test('电话选填，填写时仍校验格式和数字位数', () => {
  assert.equal(validPhone(''), true)
  assert.equal(validPhone(' 　'), true)
  assert.equal(validPhone('+86 138-0013-8000'), true)
  assert.equal(validPhone('123-45'), false)
  assert.equal(validPhone('abcdef'), false)
})

test('未填姓名按房间显示，补录后显示姓名和房号', () => {
  assert.equal(leaseTitle({ name: '', room_no: 'A-101' }), '房间 A-101')
  assert.equal(leaseTitle({ name: '陈女士', room_no: 'A-101' }), '陈女士 · A-101')
})

test('月付、季付和自定义付款月数，按起租日恢复月底日程', () => {
  assert.equal(leaseDate('2027-01-31',1),'2027-02-28')
  assert.equal(leaseDate('2027-01-31',2),'2027-03-31')
  assert.equal(leaseDate('2028-01-31',1),'2028-02-29')
  assert.equal(leaseDate('2026-11-15',12,1),'2027-11-14')
  assert.equal(paymentLabel(3),'季付')
  assert.equal(paymentLabel(2),'每 2 月付')
})

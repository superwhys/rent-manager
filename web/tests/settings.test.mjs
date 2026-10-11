import assert from 'node:assert/strict'
import test from 'node:test'
import { yuanToUnitPrice } from '../src/utils/meterItemValidation.ts'
import { isAccountId } from '../src/utils/accessValidation.ts'

test('计费单价从元换算为分，保留零值与小数分', () => {
  assert.equal(yuanToUnitPrice(2), 200)
  assert.equal(yuanToUnitPrice(0), 0)
  assert.equal(yuanToUnitPrice(0.29), 29)
  assert.equal(yuanToUnitPrice(0.005), 0.5)
  for (const value of [-1, NaN, Infinity, -Infinity, Number.MAX_VALUE]) {
    assert.equal(yuanToUnitPrice(value), undefined)
  }
})

test('固定费用精确到分，允许零金额但拒绝小数分和无效金额', () => {
  assert.equal(yuanToUnitPrice(50, 'FIXED'), 5000)
  assert.equal(yuanToUnitPrice(0, 'FIXED'), 0)
  assert.equal(yuanToUnitPrice(0.29, 'FIXED'), 29)
  assert.equal(yuanToUnitPrice(12.34, 'FIXED'), 1234)
  for (const value of [0.005, 50.001, -1, NaN, Infinity, Number.MAX_VALUE]) {
    assert.equal(yuanToUnitPrice(value, 'FIXED'), undefined)
  }
  assert.equal(yuanToUnitPrice(0.005, 'DIRECT'), 0.5)
})

test('授权账号必须是完整的 64 位小写十六进制 ID', () => {
  assert.equal(isAccountId('a'.repeat(64)), true)
  for (const value of [
    '',
    'a'.repeat(63),
    'a'.repeat(65),
    'A'.repeat(64),
    'g'.repeat(64),
    ` ${'a'.repeat(64)}`,
  ]) {
    assert.equal(isAccountId(value), false)
  }
})

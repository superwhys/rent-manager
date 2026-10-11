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

import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'
import * as Vue from 'vue'
import { compileScript, parse } from 'vue/compiler-sfc'
import * as billing from '../src/utils/billing.ts'
import * as tenants from '../src/utils/tenants.ts'
import * as format from '../src/utils/format.ts'

const renderer = Vue.createRenderer({
  insert() {},
  remove() {},
  createElement: () => ({}),
  createText: () => ({}),
  createComment: () => ({}),
  setText() {},
  setElementText() {},
  parentNode: () => null,
  nextSibling: () => null,
  patchProp() {},
})

async function formComponent(path) {
  const source = await readFile(new URL('../src/components/' + path, import.meta.url), 'utf8')
  const { descriptor } = parse(source)
  const script = compileScript(descriptor, { id: 'lease-payment' })
  const { outputText } = ts.transpileModule(script.content, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  })
  const imports = {
    vue: Vue,
    '@/utils/tenants': tenants,
    '@/utils/format': format,
    '@/utils/billing': billing,
    '@/api/tenants': {
      previewTenant: async (unit, body) => {
        assert.equal(unit, 5)
        assert.equal(body.collect_on_check_in, undefined)
        assert.equal(body.payment_remark, undefined)
        const deposit = body.deposit_months * body.monthly_rent
        return {
          preview_hash: 'verified',
          deposit_amount: deposit,
          first_total: body.monthly_rent + deposit,
        }
      },
    },
    './LeasePreview.vue': {},
  }
  const target = { exports: {} }
  new Function('require', 'module', 'exports', outputText)(
    (id) => {
      assert.ok(id in imports, id)
      return imports[id]
    },
    target,
    target.exports,
  )
  return (t, props) => {
    const root = {}
    const vnode = Vue.createVNode({ ...target.exports.default, render: () => null }, props)
    renderer.render(vnode, root)
    t.after(() => renderer.render(null, root))
    return vnode.component.setupState
  }
}
const mountTenant = await formComponent('tenants/TenantForm.vue')
const mountPayment = await formComponent('bills/PaymentForm.vue')
const tenantProps = {
  action: 'create',
  unitId: 5,
  rooms: [{ id: 1, price: 150000, meter_items: [] }],
  owner: true,
  allowCollect: true,
  allowPrice: true,
  allowReadings: true,
  saving: false,
  error: '',
}

test('入住预览不入账，确认与暂未收款使用不同请求号，原样重试不变', async (t) => {
  const writes = []
  const form = mountTenant(t, { ...tenantProps, onSave: (v) => writes.push(v.body) })
  form.draft.remark = '租约备注'
  await form.submit()
  assert.equal(form.canCollect, true)
  assert.equal(writes.length, 0)
  form.paymentRemark = ' 确认到账 '
  await form.submit()
  assert.equal(writes.length, 0, '预览后必须明确选择是否收款')
  await form.submit(true)
  await form.submit(true)
  await form.submit(false)
  assert.equal(writes[0].remark, '租约备注')
  assert.equal(writes[0].payment_remark, '确认到账')
  assert.equal(writes[0].collect_on_check_in, true)
  assert.equal(writes[0].preview_hash, 'verified')
  assert.deepEqual(writes[0], writes[1])
  assert.notEqual(writes[2].request_id, writes[1].request_id)
  assert.equal(writes[2].collect_on_check_in, false)
  assert.equal(writes[2].payment_remark, undefined)
})

for (const [title, allowCollect, deposit, rent, permitted] of [
  ['仅入住', false, '0', '1500', false],
  ['受托代收但有押金', true, '1', '1500', false],
  ['受托代收免押', true, '0', '1500', true],
  ['免租免押', true, '0', '0', false],
]) {
  test(title + '按权限和预览金额决定是否可以直接收款', async (t) => {
    const writes = []
    const form = mountTenant(t, {
      ...tenantProps,
      owner: false,
      allowCollect,
      onSave: (v) => writes.push(v.body),
    })
    form.draft.deposit = deposit
    form.draft.rent = rent
    await form.submit()
    assert.equal(form.canCollect, permitted)
    await form.submit(true)
    assert.equal(writes.length, Number(permitted))
    if (!permitted) await form.submit()
    assert.equal(writes[0].collect_on_check_in, permitted)
  })
}

test('本单默认收齐，允许分次收，不接收零、负数、超额和超过两位小数', (t) => {
  const writes = []
  const form = mountPayment(t, {
    bill: { id: 6, version: 3, balance: 165000 },
    saving: false,
    onSubmit: (v) => writes.push(v),
  })
  assert.equal(form.money, '1650.00')
  for (const value of ['', '0', '-10', '0.001', '1650.01']) {
    form.money = value
    form.submit()
  }
  assert.equal(writes.length, 0)
  form.money = '1000'
  form.submit()
  assert.deepEqual(writes, [
    { amount: 100000, reason: '', allocations: [{ bill_id: 6, version: 3, amount: 100000 }] },
  ])
})

test('补押不写入租金，按差额收齐', (t) => {
  const writes = []
  const form = mountPayment(t, {
    depositDue: 60007,
    saving: false,
    onSubmit: (v) => writes.push(v),
  })
  assert.equal(form.money, '600.07')
  form.submit()
  assert.deepEqual(writes, [
    { amount: 60007, reason: '', allocations: [{ bill_id: 0, amount: 60007 }] },
  ])
})

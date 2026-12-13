import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { register } from 'node:module'
import { afterEach, beforeEach, test } from 'node:test'
import ts from 'typescript'
import * as Vue from 'vue'
import { compileScript, parse } from 'vue/compiler-sfc'

register(`data:text/javascript,${encodeURIComponent(`
  export function resolve(specifier, context, nextResolve) {
    if (specifier.startsWith('@/'))
      specifier = new URL(specifier.slice(2) + '.ts', ${JSON.stringify(new URL('../src/', import.meta.url).href)}).href
    return nextResolve(specifier, context)
  }
`)}`, import.meta.url)

const roomsApi = await import('../src/api/rooms.ts')
const roomTypesApi = await import('../src/api/roomTypes.ts')
const meterItemsApi = await import('../src/api/meterItems.ts')
const units = await import('../src/stores/units.ts')
const format = await import('../src/utils/format.ts')
const filename = new URL('../src/views/rooms/RoomListView.vue', import.meta.url)
const { descriptor } = parse(await readFile(filename, 'utf8'))
const messages = { success: [], warning: [], error: [] }
const imports = {
  vue: Vue,
  'element-plus': {
    ElMessage: Object.fromEntries(Object.keys(messages).map((kind) => [
      kind, (message) => messages[kind].push(message),
    ])),
    ElMessageBox: { confirm: async () => {} },
  },
  '@/composables/useTaskRows': await import('../src/composables/useTaskRows.ts'),
  '@/utils/tasks': await import('../src/utils/tasks.ts'),
  '@/api/rooms': roomsApi,
  '@/api/roomTypes': roomTypesApi,
  '@/api/meterItems': meterItemsApi,
  '@/stores/units': units,
  '@/utils/format': format,
}
function compileComponent(descriptor) {
  const script = compileScript(descriptor, { id: 'room-status-test' })
  const { outputText } = ts.transpileModule(script.content, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  })
  const componentModule = { exports: {} }
  new Function('require', 'module', 'exports', outputText)(
    (specifier) => {
      if (specifier.endsWith('.vue')) return {}
      assert.ok(specifier in imports, `未处理的组件导入：${specifier}`)
      return imports[specifier]
    },
    componentModule,
    componentModule.exports,
  )
  return { ...componentModule.exports.default, render: () => null }
}
const component = compileComponent(descriptor)
const formPath = new URL('../src/components/rooms/RoomForm.vue', import.meta.url)
const { descriptor: formDescriptor } = parse(await readFile(formPath, 'utf8'))
const roomForm = compileComponent(formDescriptor)
const renderer = Vue.createRenderer({
  insert() {}, remove() {}, createElement: () => ({}), createText: () => ({}),
  createComment: () => ({}), setText() {}, setElementText() {}, parentNode: () => null,
  nextSibling: () => null, patchProp() {},
})
const originalFetch = globalThis.fetch
const store = units.useUnits()
const buildings = [
  { id: 1, name: '一号楼', is_owner: true, room_count: 2, rented_count: 1 },
  { id: 2, name: '二号楼', is_owner: true, room_count: 1, rented_count: 0 },
]
let container
let state
let requests

function room(id, isActive = true, unitId = 1) {
  return {
    id, unit_id: unitId, room_no: String(100 + id), floor: 1, price: 500,
    size: 10, room_type_id: 1, is_active: isActive,
    meter_items: [{ id: 3, code: '水费' }],
  }
}

async function flush() {
  await new Promise((resolve) => setImmediate(resolve))
  await Vue.nextTick()
}

function pending(method, path) {
  const request = requests.find((item) =>
    !item.finished && item.options.method === method && item.url.split('?')[0] === path,
  )
  assert.ok(request, `缺少请求：${method} ${path}`)
  return request
}

async function finish(request, data, message) {
  request.finished = true
  request.resolve(Response.json(message ? { code: 207022, message } : { code: 0, data }))
  await flush()
}

async function refresh(data, roomError, unitError) {
  const roomRequest = pending('GET', '/api/units/1/rooms')
  const unitRequest = pending('GET', '/api/units')
  await finish(roomRequest, data, roomError)
  await finish(unitRequest, buildings, unitError)
}

beforeEach(async () => {
  units.resetUnits()
  store.units.value = buildings.map((unit) => ({ ...unit }))
  store.setSelectedUnit(1)
  for (const values of Object.values(messages)) values.length = 0
  requests = []
  globalThis.fetch = (url, options) => new Promise((resolve) => {
    requests.push({ url, options, resolve, finished: false })
  })
  container = {}
  const vnode = Vue.createVNode(component)
  renderer.render(vnode, container)
  state = vnode.component.setupState
  await finish(pending('GET', '/api/units/1/rooms'), [room(1), room(2, false)])
  await finish(pending('GET', '/api/room-types'), [])
  await finish(pending('GET', '/api/meter-items'), [])
  await finish(pending('GET', '/api/home/tasks'), { rows: [
    { room_id: 2, kind: 'collect', amount: 817, archived: true },
    { room_id: 2, kind: 'collect', amount: 500, archived: false },
  ] })
  requests = []
})

afterEach(() => {
  renderer.render(null, container)
  units.resetUnits()
  globalThis.fetch = originalFetch
})


test('出租状态只能通过租约变动，房间列表只提供查看和登记入口', async () => {
  assert.equal(state.toggleRoomStatus, undefined)
  assert.equal(state.balances.get(2), 500)
  assert.doesNotMatch(descriptor.template.content, /仅标记已出租|设为空置/)
  assert.match(descriptor.template.content, /登记入住/)
  assert.match(descriptor.template.content, /查看租约/)
  assert.doesNotMatch(formDescriptor.template.content, /v-model="draft.is_active"/)
})

for (const status of ['vacant','rented','all']) {
  test(`按 ${status} 查询后沿用服务端房态，保留租约租金`, async () => {
    state.statusFilter = status
    if (status === 'all') void state.loadRooms()
    await flush()
    const r = pending('GET','/api/units/1/rooms')
    const url = new URL(r.url, 'https://test.invalid')
    assert.equal(url.searchParams.get('is_active'),status === 'all'?null:String(status==='vacant'))
    await finish(r,[{...room(2,false),has_tenant:true,current_rent:62000}])
    assert.equal(state.rooms[0].current_rent,62000)
    assert.equal(state.rooms[0].is_active,false)
    assert.equal(requests.length,1)
  })
}

function edit() {
  state.openForm(state.rooms[0])
  return state.saveRoom({room_no:'A101',unit_id:1,price:60000})
}

test('房间资料更新不提交房态，重复保存只发起一次请求', async () => {
  const action=edit()
  await state.saveRoom({room_no:'A102'})
  const r=pending('PUT','/api/rooms/1')
  assert.equal(requests.length,1)
  assert.equal('is_active' in JSON.parse(r.options.body),false)
  await finish(r,room(1))
  await refresh([room(1)])
  await action
  assert.equal(state.formVisible,false)
})

test('保存失败时保留原房态并提示重试',async () => {
  const action=edit()
  await finish(pending('PUT','/api/rooms/1'),undefined,'请先退租')
  await action
  assert.equal(state.formError,'请先退租')
  assert.equal(state.saving,false)
  assert.equal(state.rooms[0].is_active,true)
})

for (const subject of ['房间','楼栋']){
  test(`保存后${subject}刷新失败不误报写入失败`,async () => {
    const action=edit()
    await finish(pending('PUT','/api/rooms/1'),room(1))
    await refresh([room(1)], subject==='房间'?'失败':undefined,subject==='楼栋'?'失败':undefined)
    await action
    assert.equal(messages.warning.length,1)
    assert.equal(messages.error.length,0)
  })
}

test('写入期间切换楼栋，完成后只刷新楼栋统计而保留新楼栋房间', async () => {
  const action = edit()
  const write = pending('PUT', '/api/rooms/1')
  store.setSelectedUnit(2)
  await Vue.nextTick()
  await finish(pending('GET', '/api/units/2/rooms'), [room(21, true, 2)])
  await finish(pending('GET', '/api/room-types'), [])
  await finish(pending('GET', '/api/meter-items'), [])
  const count = requests.length
  await finish(write, room(1, false))
  assert.equal(requests.length, count + 1)
  const updatedBuildings = buildings.map((unit) =>
    unit.id === 1 ? { ...unit, rented_count: 2 } : unit,
  )
  await finish(pending('GET', '/api/units'), updatedBuildings)
  await action
  assert.equal(requests.length, count + 1)
  assert.equal(store.units.value.find((unit) => unit.id === 1).rented_count, 2)
  assert.equal(state.selectedUnitId, 2)
  assert.equal(state.rooms[0].id, 21)
  assert.equal(state.rooms[0].is_active, true)
  assert.deepEqual(messages.success, [])
})

test('刷新期间切换楼栋，迟到的旧房间结果不能覆盖新楼栋', async () => {
  const action = edit()
  await finish(pending('PUT', '/api/rooms/1'), room(1, false))
  const oldReload = pending('GET', '/api/units/1/rooms')
  store.setSelectedUnit(2)
  await Vue.nextTick()
  await finish(pending('GET', '/api/units/2/rooms'), [room(21, true, 2)])
  await finish(pending('GET', '/api/room-types'), [])
  await finish(pending('GET', '/api/meter-items'), [])
  await finish(oldReload, [room(1, false)])
  await finish(pending('GET', '/api/units'), buildings)
  await action
  assert.equal(state.rooms[0].id, 21)
  assert.equal(state.selectedUnitId, 2)
})

test('写入完成前离开页面，不会继续刷新或显示成功提示', async () => {
  const action = edit()
  renderer.render(null, container)
  await finish(pending('PUT', '/api/rooms/1'), room(1, false))
  await action
  assert.equal(requests.length, 1)
  assert.deepEqual(messages.success, [])
  assert.deepEqual(messages.error, [])
  assert.deepEqual(messages.warning, [])
})

function newRoomForm(t, unit) {
  const root = {}
  const submitted = []
  const vnode = Vue.createVNode(roomForm, {
    unit, units: [unit], meterItems: state.meterItems, roomTypes: [], saving: false, error: '',
    onNewMeterItem: (item) => state.meterItems.unshift(item),
    onSubmit: (input) => submitted.push(input),
  })
  renderer.render(vnode, root)
  t.after(() => renderer.render(null, root))
  return { form: vnode.component.setupState, submitted }
}

const water = { code: '水费', unit: '吨', calc_type: 'DIFFERENCE', unit_price: 450, remark: '' }

test('新增房间时可连续创建收费项，保留原字段和之前勾选的项目', async (t) => {
  const { form, submitted } = newRoomForm(t, buildings[0])
  Object.assign(form.draft, { room_no: '301', floor: 3, size: 32, rentYuan: 2000, room_type_id: 5 })
  form.form = { validate: async () => true }
  assert.equal(form.canAddMeter, true)
  assert.equal(form.meterOptions.length, 0)
  for (const item of [water, { code: '物业费', unit: '月', unit_price: 5000, calc_type: 'FIXED' }]) {
    form.openMeterDialog()
    const save = form.addMeterItem(item)
    await form.addMeterItem(item)
    await form.submit()
    assert.equal(submitted.length, 0)
    const request = pending('POST', '/api/meter-items')
    assert.deepEqual(JSON.parse(request.options.body), item)
    await finish(request, { ...item, id: requests.length })
    await save
    assert.equal(form.meterDialogOpen, false)
  }
  assert.equal(requests.length, 2)
  assert.deepEqual(form.meterOptions.map((item) => item.id), [2, 1])
  await form.submit()
  assert.deepEqual(submitted, [{
    room_no: '301', floor: 3, size: 32, price: 200000, unit_id: 1, room_type_id: 5,
    meter_item_ids: [1, 2],
  }])
})

test('创建收费项失败时保留房间草稿和默认项，不关闭收费项弹窗', async (t) => {
  const { form } = newRoomForm(t, { ...buildings[0], default_meter_items: [{ id: 3, ...water }] })
  form.draft.room_no = '502'
  form.openMeterDialog()
  const save = form.addMeterItem(water)
  await finish(pending('POST', '/api/meter-items'), undefined, '收费项已存在')
  await save
  assert.equal(form.meterError, '收费项已存在')
  assert.equal(form.meterDialogOpen, true)
  assert.equal(form.addingMeter, false)
  assert.equal(form.draft.room_no, '502')
  assert.deepEqual(form.draft.meter_item_ids, [3])
})

test('受托房源不能在新增房间时创建房东的收费项', async (t) => {
  const { form } = newRoomForm(t, { ...buildings[0], is_owner: false })
  assert.equal(form.canAddMeter, false)
  await form.addMeterItem(water)
  assert.equal(requests.length, 0)
})

test('收费目录的旧请求晚于创建返回时，保留新选中的收费项', async (t) => {
  const load = state.loadDictionaries()
  const { form } = newRoomForm(t, buildings[0])
  form.openMeterDialog()
  const save = form.addMeterItem(water)
  await finish(pending('POST', '/api/meter-items'), { ...water, id: 9 })
  await save
  await finish(pending('GET', '/api/room-types'), [])
  await finish(pending('GET', '/api/meter-items'), [{ ...water, id: 6, code: '电费' }])
  await load
  assert.deepEqual(state.meterItems.map((item) => item.id), [9, 6])
  assert.deepEqual(form.draft.meter_item_ids, [9])
})

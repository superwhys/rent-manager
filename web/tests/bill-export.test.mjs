import assert from 'node:assert/strict'
import { resolveObjectURL } from 'node:buffer'
import { readFile } from 'node:fs/promises'
import { afterEach, beforeEach, test } from 'node:test'
import ts from 'typescript'
import * as Vue from 'vue'
import { compileScript, parse } from 'vue/compiler-sfc'
import * as format from '../src/utils/format.ts'
import * as billing from '../src/utils/billing.ts'

const filename = new URL('../src/views/bills/BillListView.vue', import.meta.url)
const { descriptor } = parse(await readFile(filename, 'utf8'))
const script = compileScript(descriptor, { id: 'bill-export-test' })
const { outputText } = ts.transpileModule(script.content, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
})
const selectedUnitId = Vue.ref(1)
const png = new Blob(['bill'], { type: 'image/png' })
let renderPng
let getBillDetail
let fontsReady
let pngCalls
let downloads
let links
let messages

function bill(id = 17) {
  return {
    id,
    room_id: 3,
    period_month: '2026-10',
    base_rent: 100000,
    meter_fee: 1000,
    fixed_fee: 5000,
    total_amount: 106000,
    status: 'UNPAID',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
    meter_readings: [],
    fixed_items: [{ meter_item_id: 2, code: '物业费', amount: 5000 }],
  }
}

const componentModule = { exports: {} }
const imports = {
  vue: Vue,
  'element-plus': {
    ElMessage: {
      success() {},
      warning(message) {
        messages.push(message)
      },
      error(message) {
        messages.push(message)
      },
    },
  },
  '@/api/bills': {
    listUnitBills: async () => ({ bills: [], total: 0 }),
    listRoomBills: async () => [],
    getBill: (id) => getBillDetail(id),
  },
  '@/api/rooms': { listRooms: async () => [] },
  '@/stores/units': { useUnits: () => ({ selectedUnitId }) },
  '@/utils/format': format,
  '@/utils/billing': billing,
  '@/composables/useTaskRows': { useTaskRows: () => Vue.shallowRef([]) },
  'html-to-image': {
    toBlob(node, options) {
      pngCalls.push({ node, options })
      return renderPng(node, options)
    },
  },
}
new Function('require', 'module', 'exports', outputText)(
  (specifier) => {
    if (specifier.endsWith('.vue')) return {}
    assert.ok(specifier in imports, `未处理的组件导入：${specifier}`)
    return imports[specifier]
  },
  componentModule,
  componentModule.exports,
)
const component = { ...componentModule.exports.default, render: () => null }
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
const originalDocument = Object.getOwnPropertyDescriptor(globalThis, 'document')
let container
let state

beforeEach(() => {
  selectedUnitId.value = 1
  pngCalls = []
  downloads = []
  links = []
  messages = []
  renderPng = async () => png
  getBillDetail = async (id) => bill(id)
  fontsReady = Promise.resolve()
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    writable: true,
    value: {
      fonts: {
        get ready() {
          return fontsReady
        },
      },
      body: {
        appendChild(link) {
          link.attached = true
        },
      },
      createElement(tag) {
        assert.equal(tag, 'a')
        const link = {
          attached: false,
          download: '',
          href: '',
          click() {
            assert.equal(this.attached, true)
            downloads.push({ filename: this.download, href: this.href })
          },
          remove() {
            this.attached = false
          },
        }
        links.push(link)
        return link
      },
    },
  })
  container = {}
  const vnode = Vue.createVNode(component)
  renderer.render(vnode, container)
  state = vnode.component.setupState
})

afterEach(() => {
  renderer.render(null, container)
  if (originalDocument) Object.defineProperty(globalThis, 'document', originalDocument)
  else delete globalThis.document
})

function deferred() {
  let resolve
  const promise = new Promise((done) => {
    resolve = done
  })
  return { promise, resolve }
}

async function readyDetail(id = 17) {
  await state.showDetail(bill(id))
  state.detailContent = Vue.markRaw({ scrollWidth: 620, scrollHeight: 3200 })
  assert.equal(state.canExportDetail, true)
}

async function flush() {
  await new Promise((resolve) => setImmediate(resolve))
  await Vue.nextTick()
}

test('详情切换收款与更多操作共用窗口，返回保留当前单，关闭清空状态', async () => {
  await readyDetail()
  for (const [mode, title] of [['collect', '确认收款'], ['more', '更多操作']]) {
    state.openAccount(state.detail, mode)
    assert.equal(state.dialogTitle, title)
    assert.equal(state.account.bill.id, 17)
    state.account = undefined
    assert.equal(state.dialogTitle, '账单详情')
    assert.equal(state.detailOpen, true)
    assert.equal(state.detail.id, 17)
  }
  state.closeDialog()
  assert.equal(state.detailOpen, false)
  assert.equal(state.canExportDetail, false)
})

test('跨房源或跨租约的账单链接不能套用当前房源标题', async () => {
  for (const mismatch of [{ unit_id: 2 }, { tenant_id: 22 }, { room_id: 4 }]) {
    state.roomId = 3
    state.tenantId = 19
    getBillDetail = async (id) => ({ ...bill(id), unit_id: 1, tenant_id: 19, ...mismatch })
    await state.showDetail({ id: 17 })
    assert.match(state.detailError, /不属于当前房源/)
    assert.equal(state.detailLoaded, false)
    assert.equal(state.canExportDetail, false)
  }
})

test('详情未加载、正在加载或加载失败时禁止导出', async () => {
  state.detail = bill()
  state.detailOpen = true
  state.detailContent = Vue.markRaw({ scrollWidth: 620, scrollHeight: 3200 })
  assert.equal(state.canExportDetail, false)
  await state.exportDetailImage()

  const response = deferred()
  getBillDetail = () => response.promise
  const loading = state.showDetail(bill())
  assert.equal(state.detailLoading, true)
  assert.equal(state.canExportDetail, false)
  await state.exportDetailImage()
  response.resolve(bill())
  await loading

  getBillDetail = async () => {
    throw new Error('无法加载账单')
  }
  await state.showDetail(bill())
  assert.equal(state.detailLoaded, true)
  assert.equal(state.detailError, '无法加载账单')
  assert.equal(state.canExportDetail, false)
  await state.exportDetailImage()
  assert.equal(pngCalls.length, 0)
  assert.deepEqual(downloads, [])
})

test('正常导出 PNG，以完整正文尺寸生成并下载账单文件', async () => {
  await readyDetail()
  state.rooms = [{ id: 3, room_no: '302' }]
  assert.equal(state.detailRoomName, '302')
  const content = state.detailContent
  await state.exportDetailImage()
  assert.equal(pngCalls.length, 1)
  assert.equal(pngCalls[0].node, content)
  assert.deepEqual(pngCalls[0].options, {
    backgroundColor: '#fff',
    pixelRatio: 2,
    width: 620,
    height: 3200,
  })
  assert.deepEqual(downloads, [{ filename: '账单-2026-10-302-17.png', href: state.exported.url }])
  assert.equal(links[0].attached, false)
  assert.equal(state.exporting, false)
  assert.deepEqual(messages, [])
})

test('导出文件名替换房间号中的非法字符并去除首尾空格', async () => {
  await readyDetail()
  const roomNo = ' 3<>:"/\\|?*\u0000\u001f\u007f02 '
  state.rooms = [{ id: 3, room_no: roomNo }]
  assert.equal(state.detailRoomName, roomNo)
  await state.exportDetailImage()
  assert.deepEqual(downloads, [
    {
      filename: '账单-2026-10-3____________02-17.png',
      href: state.exported.url,
    },
  ])
})

test('找不到房间名称时，标题和导出文件名使用房间 ID', async () => {
  await readyDetail()
  state.rooms = [{ id: 4, room_no: '402' }]
  assert.equal(state.detailRoomName, '房间 #3')
  await state.exportDetailImage()
  assert.deepEqual(downloads, [
    { filename: '账单-2026-10-房间 #3-17.png', href: state.exported.url },
  ])
})

test('图片生成期间重复点击只触发一次生成和下载', async () => {
  await readyDetail()
  const image = deferred()
  renderPng = () => image.promise
  const firstExport = state.exportDetailImage()
  assert.equal(state.exporting, true)
  await state.exportDetailImage()
  await flush()
  assert.equal(pngCalls.length, 1)
  image.resolve(png)
  await firstExport
  assert.equal(downloads.length, 1)
  assert.equal(state.exporting, false)
})

test('字体准备期间切换账单，取消旧详情的图片生成', async () => {
  await readyDetail()
  const fonts = deferred()
  fontsReady = fonts.promise
  const exporting = state.exportDetailImage()
  await flush()
  await state.showDetail(bill(18))
  fonts.resolve()
  await exporting
  assert.equal(pngCalls.length, 0)
  assert.deepEqual(downloads, [])
  assert.equal(state.exporting, false)
})

test('图片生成期间关闭详情，取消下载', async () => {
  await readyDetail()
  const image = deferred()
  renderPng = () => image.promise
  const exporting = state.exportDetailImage()
  await flush()
  state.detailOpen = false
  image.resolve(png)
  await exporting
  assert.deepEqual(downloads, [])
  assert.deepEqual(messages, [])
  assert.equal(state.exporting, false)
})

test('图片生成期间重新加载同一账单，取消旧详情的下载', async () => {
  await readyDetail()
  const image = deferred()
  renderPng = () => image.promise
  const exporting = state.exportDetailImage()
  await flush()
  await state.showDetail(bill())
  image.resolve(png)
  await exporting
  assert.deepEqual(downloads, [])
  assert.equal(state.exporting, false)
})

test('图片生成期间切换物业，取消旧详情的下载', async () => {
  await readyDetail()
  const image = deferred()
  renderPng = () => image.promise
  const exporting = state.exportDetailImage()
  await flush()
  selectedUnitId.value = 2
  await Vue.nextTick()
  image.resolve(png)
  await exporting
  assert.equal(state.detailOpen, false)
  assert.deepEqual(downloads, [])
  assert.equal(state.exporting, false)
})

test('生成失败后显示错误并解除锁定，允许重试下载', async () => {
  await readyDetail()
  renderPng = async () => {
    throw new Error('无法生成图片')
  }
  await state.exportDetailImage()
  assert.equal(state.exporting, false)
  assert.deepEqual(downloads, [])
  assert.deepEqual(messages, ['图片导出失败，请重试'])

  renderPng = async () => png
  await state.exportDetailImage()
  assert.equal(pngCalls.length, 2)
  assert.equal(downloads.length, 1)
  assert.equal(state.exporting, false)
})

test('图片库返回非 PNG 数据时禁止下载并允许重试', async () => {
  await readyDetail()
  renderPng = async () => new Blob(['invalid'], { type: 'text/plain' })
  await state.exportDetailImage()
  assert.deepEqual(downloads, [])
  assert.deepEqual(messages, ['图片导出失败，请重试'])
  assert.equal(state.exporting, false)
})

test('导出前重新核验账单权限，撤权后不再导出已打开的详情', async () => {
  await readyDetail()
  getBillDetail = async () => {
    throw new Error('无权访问')
  }
  await state.exportDetailImage()
  assert.equal(state.detailError, '无权访问')
  assert.equal(state.canExportDetail, false)
  assert.equal(state.exporting, false)
  assert.equal(pngCalls.length, 0)
  assert.deepEqual(downloads, [])
})

test('导出采用重新核验后最新的账单金额', async () => {
  await readyDetail()
  getBillDetail = async (id) => ({ ...bill(id), total_amount: 254417 })
  await state.exportDetailImage()
  assert.equal(state.detail.total_amount, 254417)
  assert.equal(downloads.length, 1)
})

test('房间更名后仍使用出账房号，图片可在浏览器保存', async () => {
  getBillDetail = async (id) => ({ ...bill(id), room_no: '301' })
  await readyDetail()
  state.rooms = [{ id: 3, room_no: '已改为A栋302' }]
  assert.equal(state.detailRoomName, '301')
  await state.exportDetailImage()
  const url = state.exported.url
  assert.match(url, /^blob:/)
  assert.equal(resolveObjectURL(url).type, 'image/png')
  assert.equal(state.exported.name, '账单-2026-10-301-17.png')
  state.exported = undefined
  assert.equal(resolveObjectURL(url), undefined)
  assert.equal(downloads[0].filename, '账单-2026-10-301-17.png')
})

test('已取消账单或待核对读数不能继续导出', async () => {
  for (const override of [{ status: 'CANCELLED' }, { review_required: true }]) {
    getBillDetail = async (id) => ({ ...bill(id), ...override })
    await state.showDetail(bill())
    state.detailContent = Vue.markRaw({ scrollWidth: 620, scrollHeight: 3200 })
    assert.equal(state.canExportDetail, false)
    await state.exportDetailImage()
  }
  assert.equal(downloads.length, 0)
})

test('导出前账单版本变化时更新详情并拦截过期图片', async () => {
  await readyDetail()
  getBillDetail = async (id) => ({ ...bill(id), version: 2, total_amount: 115000 })
  await state.exportDetailImage()
  assert.equal(state.detail.total_amount, 115000)
  assert.equal(downloads.length, 0)
  assert.equal(pngCalls.length, 0)
  assert.match(messages[0], /账单有更新/)
})

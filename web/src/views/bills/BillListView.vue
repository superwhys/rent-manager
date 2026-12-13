<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { getBill, listUnitBills } from '@/api/bills'
import LeaseAccountPanel from '@/components/bills/LeaseAccountPanel.vue'
import BillHistory from '@/components/bills/BillHistory.vue'
import BillItems from '@/components/bills/BillItems.vue'
import { listRooms } from '@/api/rooms'
import AsyncState from '@/components/common/AsyncState.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import BillTable from '@/components/bills/BillTable.vue'
import GenerateBillForm from '@/components/bills/GenerateBillForm.vue'
import BillMeterReadings from '@/components/bills/BillMeterReadings.vue'
import { useUnits } from '@/stores/units'
import type { BillFilter, BillPage, RentBill, RentBillDetail } from '@/types/bills'
import type { Room } from '@/types/rooms'
import { currentMonth, errorMessage, formatMoney, validMonth } from '@/utils/format'

const props = defineProps<{
  initialMonth?: string
  initialRoom?: number
  initialTenant?: number
  initialDate?: string
  initialBill?: number
  account?: boolean
  overdue?: boolean
  unpaid?: boolean
  generate?: boolean
}>()
const { selectedUnitId, selectedUnit, can, loadUnits } = useUnits()
const manage = computed(() => can('rent_bill.manage'))
const canCollect = computed(() => manage.value || can('rent_bill.collect'))
const tenantId = ref(props.initialTenant)
const feeKind = ref('')
const dates = ref(false)
const from = ref('')
const to = ref('')
const account = ref<{
  tenantID: number
  billID?: number
  tab: 'history' | 'collect' | 'actions' | 'review'
}>()
const result = ref<BillPage>()
const month = ref(
  props.initialMonth === '' || validMonth(props.initialMonth) ? props.initialMonth : currentMonth(),
)
const status = ref<BillFilter>(props.overdue ? 'OVERDUE' : props.unpaid ? 'UNPAID' : '')
const roomId = ref<number>()
const rooms = ref<Room[]>([])
const roomsError = ref('')
const loading = ref(false)
const error = ref('')
const offset = ref(0)
const pageSize = 20
const bills = computed(() => result.value?.bills ?? [])
const hasNext = computed(() => offset.value + pageSize < (result.value?.total ?? 0))
const savedNotice = ref('')
const generateOpen = ref(false)
const detail = ref<RentBillDetail>()
const detailOpen = ref(false)
const detailLoading = ref(false)
const detailError = ref('')
const detailLoaded = ref(false)
const detailContent = ref<HTMLElement>()
const generatedAt = ref('')
const exporting = ref(false)
const exported = ref<{ url: string; name: string }>()
watch(
  exported,
  (_, previous) => {
    if (previous) URL.revokeObjectURL(previous.url)
  },
  { flush: 'sync' },
)
watch(detailOpen, (visible) => {
  if (!visible) exported.value = undefined
})
let requestId = 0
let roomRequestId = 0
let detailRequestId = 0

const roomNames = computed(() => new Map(rooms.value.map((room) => [room.id, room.room_no])))
const detailRoomName = computed(() =>
  detail.value
    ? (detail.value.room_no ??
      roomNames.value.get(detail.value.room_id) ??
      `房间 #${detail.value.room_id}`)
    : '',
)
const unpaidAmount = computed(() => result.value?.outstanding ?? 0)
const paidAmount = computed(() => result.value?.settled ?? 0)
const statusLabels = { UNPAID: '待收款', PAID: '已结清', CANCELLED: '已取消' }
const canExportDetail = computed(
  () =>
    detail.value?.status !== 'CANCELLED' &&
    !detail.value?.review_required &&
    detailLoaded.value &&
    !detailLoading.value &&
    !detailError.value &&
    !!detailContent.value,
)

async function loadBills(afterSave = false) {
  const unitId = selectedUnitId.value
  const currentRequest = ++requestId
  if (!unitId) {
    result.value = undefined
    loading.value = false
    error.value = ''
    return
  }
  if (dates.value && to.value && from.value > to.value) {
    loading.value = false
    error.value = '请核对计划结算起止日期'
    return
  }
  if (!dates.value && month.value && !validMonth(month.value)) {
    loading.value = false
    error.value = '请选择有效的结算月份'
    return
  }
  loading.value = true
  error.value = ''
  try {
    const page = await listUnitBills(unitId, {
      period_month: dates.value ? undefined : month.value || undefined,
      from_date: dates.value ? from.value || undefined : undefined,
      to_date: dates.value ? to.value || undefined : undefined,
      tenant_id: tenantId.value,
      room_id: roomId.value,
      status: status.value,
      fee_kind: feeKind.value,
      offset: offset.value,
      limit: pageSize,
    })
    if (currentRequest !== requestId) return
    result.value = page
    if (offset.value > 0 && offset.value >= page.total) {
      offset.value = 0
      void loadBills()
    }
  } catch (cause) {
    if (currentRequest !== requestId) return
    error.value =
      afterSave || savedNotice.value
        ? `操作已完成，但账单刷新失败：${errorMessage(cause)}`
        : errorMessage(cause)
  } finally {
    if (currentRequest === requestId) loading.value = false
  }
}

async function loadRoomOptions() {
  const unitId = selectedUnitId.value
  const currentRequest = ++roomRequestId
  rooms.value = []
  roomsError.value = ''
  if (!unitId || (selectedUnit?.value && !can('room.view'))) return
  try {
    const result = await listRooms(unitId)
    if (currentRequest === roomRequestId) rooms.value = result
  } catch (cause) {
    if (currentRequest === roomRequestId)
      roomsError.value = `房间名称加载失败：${errorMessage(cause)}`
  }
}

function openAccount(bill: RentBill, tab: 'collect' | 'actions' | 'history') {
  account.value = { tenantID: bill.tenant_id, billID: bill.id, tab }
}
function generated(count: number, period: string, room?: number, failed?: number) {
  if (!failed) generateOpen.value = false
  if (!count) return
  savedNotice.value = `已生成 ${count} 笔账单。`
  ElMessage.success(savedNotice.value)
  dates.value = false
  month.value = period
  roomId.value = room
  status.value = ''
  feeKind.value = ''
  offset.value = 0
  void loadUnits()
  void loadBills(true)
}
async function showDetail(bill: RentBill) {
  exported.value = undefined
  const currentRequest = ++detailRequestId
  if (detail.value?.id !== bill.id || !detailLoaded.value) {
    detail.value = { ...bill, meter_readings: null, fixed_items: null }
    detailLoaded.value = false
  }
  detailOpen.value = true
  detailLoading.value = true
  detailError.value = ''
  try {
    const result = await getBill(bill.id)
    if (currentRequest === detailRequestId) {
      generatedAt.value = formatTime(new Date().toISOString())
      detail.value = result
      detailLoaded.value = true
    }
  } catch (cause) {
    if (currentRequest === detailRequestId) detailError.value = errorMessage(cause)
  } finally {
    if (currentRequest === detailRequestId) detailLoading.value = false
  }
}

async function exportDetailImage() {
  const bill = detail.value
  const content = detailContent.value
  if (!detailOpen.value || !bill || !content || !canExportDetail.value || exporting.value) return
  const refresh = showDetail(bill)
  const currentRequest = detailRequestId
  const isCurrentDetail = () =>
    detailOpen.value &&
    currentRequest === detailRequestId &&
    detail.value?.id === bill.id &&
    detailContent.value === content

  exporting.value = true
  try {
    await refresh
    await nextTick()
    if (!isCurrentDetail() || !canExportDetail.value) return
    if (detail.value?.version !== bill.version) {
      ElMessage.warning('账单有更新，请核对最新金额后重新导出')
      return
    }
    const { toBlob } = await import('html-to-image')
    await document.fonts.ready
    if (!isCurrentDetail()) return
    const roomName = detailRoomName.value.replace(/[<>:"/\\|?*\u0000-\u001f\u007f]/g, '_').trim()
    const png = await toBlob(content, {
      backgroundColor: '#fff',
      pixelRatio: 2,
      width: content.scrollWidth,
      height: content.scrollHeight,
    })
    if (!isCurrentDetail()) return
    if (!png?.size || png.type !== 'image/png') throw new Error('图片生成失败')
    const dataUrl = URL.createObjectURL(png)
    const link = document.createElement('a')
    link.download = `账单-${bill.period_month}-${roomName}-${bill.id}.png`
    link.href = dataUrl
    exported.value = { url: dataUrl, name: link.download }
    document.body.appendChild(link)
    link.click()
    link.remove()
  } catch {
    if (isCurrentDetail()) ElMessage.error('图片导出失败，请重试')
  } finally {
    exporting.value = false
  }
}

function changePage(nextOffset: number) {
  if (loading.value || nextOffset < 0) return
  offset.value = nextOffset
  void loadBills()
}

function formatTime(value?: string) {
  return value
    ? new Date(value).toLocaleString('zh-CN', { hour12: false, timeZone: 'Asia/Shanghai' })
    : '—'
}

watch(
  selectedUnitId,
  (id, previous) => {
    roomId.value =
      !previous && Number.isSafeInteger(props.initialRoom) ? props.initialRoom : undefined
    generateOpen.value = !!id && !previous && !!props.generate && manage.value
    if (previous) tenantId.value = undefined
    account.value =
      !previous && id && props.account && props.initialTenant
        ? { tenantID: props.initialTenant, billID: props.initialBill, tab: 'history' }
        : undefined
    detailOpen.value = false
    detailLoaded.value = false
    detailRequestId++
    savedNotice.value = ''
    result.value = undefined
    void loadRoomOptions()
  },
  { immediate: true },
)

watch(
  [selectedUnitId, month, dates, from, to, tenantId, roomId, status, feeKind],
  () => {
    offset.value = 0
    result.value = undefined
    void loadBills()
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  exported.value = undefined
  requestId++
  roomRequestId++
  detailRequestId++
})
</script>

<template>
  <div class="bills-page">
    <PageHeader title="租金账单">
      <template v-if="manage" #actions>
        <el-button type="primary" :disabled="!selectedUnitId" @click="generateOpen = true">
          <AppIcon name="plus" :size="17" />生成账单
        </el-button>
      </template>
    </PageHeader>

    <div v-if="tenantId" class="section-heading">
      <b>本次租约 #{{ tenantId }}</b>
      <div class="actions compact">
        <button class="btn" @click="account = { tenantID: tenantId, tab: 'history' }">
          {{ can('tenant.view') ? '租约账目与押金' : '租约账目' }}
        </button>
        <button class="text-link" @click="tenantId = undefined">查看房间全部租约</button>
      </div>
    </div>
    <div v-if="selectedUnitId" class="bill-metrics panel">
      <div class="metric">
        <span>待收金额</span>
        <strong>{{ (loading && !bills.length) || error ? '—' : formatMoney(unpaidAmount) }}</strong>
      </div>
      <div class="metric">
        <span>已结算金额</span>
        <strong>{{ (loading && !bills.length) || error ? '—' : formatMoney(paidAmount) }}</strong>
      </div>
      <div class="metric">
        <span>账单总数</span>
        <strong>
          {{ (loading && !bills.length) || error ? '—' : (result?.total ?? 0) }}
          <small>笔</small>
        </strong>
      </div>
    </div>

    <el-alert
      v-if="savedNotice"
      :title="savedNotice"
      type="success"
      show-icon
      @close="savedNotice = ''"
    />

    <section class="panel bill-panel" aria-label="账单列表">
      <div class="toolbar bill-toolbar">
        <div class="segmented">
          <button :aria-pressed="!dates" @click="dates = false">按月</button>
          <button :aria-pressed="dates" @click="dates = true">日期范围</button>
        </div>
        <template v-if="dates">
          <label class="field"><span>计划结算起日</span><input type="date" v-model="from" /></label>
          <label class="field"><span>计划结算止日</span><input type="date" v-model="to" /></label>
        </template>
        <label v-else class="field filter-month">
          <span>结算月份</span>
          <el-date-picker
            v-model="month"
            type="month"
            format="YYYY-MM"
            value-format="YYYY-MM"
            value-on-clear=""
            popper-class="rent-date-picker"
            placeholder="全部月份"
            :disabled="!selectedUnitId"
            aria-label="结算月份"
          />
        </label>
        <label class="field filter-select">
          <span>收款状态</span>
          <el-select
            v-model="status"
            :disabled="!selectedUnitId"
            :empty-values="[null, undefined]"
            aria-label="收款状态"
          >
            <el-option value="" label="全部状态" />
            <el-option value="UNPAID" label="待收款" />
            <el-option value="PARTIAL" label="部分结清" />
            <el-option value="OVERDUE" label="已逾期" />
            <el-option value="CREDIT" label="多收待退" />
            <el-option value="PAID" label="已结清" />
            <el-option value="CANCELLED" label="已取消" />
          </el-select>
        </label>
        <label class="field filter-select">
          <span>收费项目</span>
          <select v-model="feeKind">
            <option value="">全部费用</option>
            <option value="RENT">含房租</option>
            <option value="METER">含水电</option>
            <option value="FIXED">含固定费</option>
          </select>
        </label>
        <label v-if="can('room.view')" class="field filter-select">
          <span>房间</span>
          <el-select
            v-model="roomId"
            clearable
            filterable
            placeholder="全部房间"
            :disabled="!selectedUnitId || !!roomsError || !!tenantId"
            aria-label="筛选房间"
          >
            <el-option
              v-for="room in rooms"
              :key="room.id"
              :label="room.room_no"
              :value="room.id"
            />
          </el-select>
        </label>
        <el-button
          class="refresh-button"
          :loading="loading"
          :disabled="!selectedUnitId"
          @click="loadBills()"
        >
          刷新
        </el-button>
      </div>
      <div v-if="roomsError" class="room-warning">
        <span>{{ roomsError }}</span>
        <el-button text size="small" @click="loadRoomOptions">重新加载房间</el-button>
      </div>
      <AsyncState
        :loading="loading"
        :error="error"
        :has-content="bills.length > 0"
        loading-layout="list"
        :empty="!selectedUnitId || !bills.length"
        :empty-title="selectedUnitId ? '暂无符合条件的账单' : '先选择一个物业'"
        :empty-description="
          selectedUnitId
            ? '调整筛选条件，或完成抄表后生成月度账单。'
            : '选择物业后，查看和管理租金账单。'
        "
        @retry="loadBills()"
      >
        <BillTable
          :bills="bills"
          :room-names="roomNames"
          :disabled="loading"
          :collect="canCollect"
          :manage="manage"
          @paid="openAccount($event, 'collect')"
          @account="openAccount($event, manage ? 'actions' : 'history')"
          @detail="showDetail"
        />
      </AsyncState>
      <div v-if="selectedUnitId && !error && (hasNext || offset)" class="bill-pagination">
        <span class="muted">第 {{ offset / pageSize + 1 }} 页 · 共 {{ result?.total }} 笔</span>
        <div class="pagination-actions">
          <el-button :disabled="loading || offset === 0" @click="changePage(offset - pageSize)">
            上一页
          </el-button>
          <el-button :disabled="loading || !hasNext" @click="changePage(offset + pageSize)">
            下一页
          </el-button>
        </div>
      </div>
    </section>

    <AppDialog v-model="generateOpen" title="预览并生成账单" width="min(620px, calc(100vw - 32px))">
      <GenerateBillForm
        v-if="selectedUnitId && generateOpen"
        :unit-id="selectedUnitId"
        :unit-name="selectedUnit?.name ?? ''"
        :initial-date="dates ? undefined : initialDate"
        :initial-from="dates ? from : undefined"
        :initial-to="dates ? to : undefined"
        :month="month"
        :initial-room="roomId"
        :tenant-id="tenantId"
        :rooms="rooms"
        @saved="generated"
        @cancel="generateOpen = false"
      />
    </AppDialog>
    <AppDialog
      :model-value="!!account"
      :title="'租约账目 · #' + (account?.tenantID ?? '')"
      width="min(640px, calc(100vw - 32px))"
      @update:model-value="account = undefined"
    >
      <LeaseAccountPanel
        v-if="account && selectedUnitId"
        :unit-id="selectedUnitId"
        :tenant-id="account.tenantID"
        :bill-id="account.billID"
        :initial="account.tab"
        @changed="loadBills(true)"
      />
    </AppDialog>

    <AppDialog
      :model-value="!!exported"
      title="账单图片"
      width="min(580px, calc(100vw - 28px))"
      @update:model-value="exported = undefined"
    >
      <img v-if="exported" :src="exported.url" alt="生成的账单图片" class="png-preview" />
      <template #footer>
        <button class="btn" @click="exported = undefined">返回账单</button>
        <a v-if="exported" :href="exported.url" :download="exported.name" class="btn btn-primary"
          >保存 PNG</a
        >
      </template>
    </AppDialog>
    <el-dialog
      v-model="detailOpen"
      class="bill-detail-dialog"
      align-center
      append-to-body
      title="账单详情"
      width="min(680px, calc(100vw - 32px))"
    >
      <el-scrollbar
        class="bill-detail-scrollbar"
        max-height="calc(88dvh - 11rem)"
        always
        :tabindex="0"
        role="region"
        aria-label="账单详情内容"
      >
        <AsyncState
          :loading="detailLoading"
          :error="detailError"
          :has-content="detailLoaded"
          loading-layout="form"
          @retry="detail && showDetail(detail)"
        >
          <el-alert
            v-if="detail?.review_required"
            title="有待核对的费用，请房东先核对后再发单。"
            type="warning"
            :closable="false"
          />
          <div
            v-if="detail"
            ref="detailContent"
            class="bill-detail-content"
            :class="{ 'bill-print': exporting }"
          >
            <h2 class="bill-image-heading">
              {{ selectedUnit?.name }} · {{ detailRoomName }} 租金账单
            </h2>
            <div class="receipt-total">
              <span
                >{{ detail.scheduled_date ?? detail.period_month }} ·
                {{
                  detail.credit
                    ? '多收待退'
                    : detail.balance && detail.settled_amount
                      ? '部分结清'
                      : statusLabels[detail.status]
                }}</span
              >
              <strong class="amount">{{ formatMoney(detail.total_amount) }}</strong>
            </div>
            <dl class="bill-details">
              <div>
                <dt>账单编号</dt>
                <dd>#{{ detail.id }}</dd>
              </div>
              <div>
                <dt>房间</dt>
                <dd>{{ detailRoomName }}</dd>
              </div>
              <div>
                <dt>租约</dt>
                <dd>#{{ detail.tenant_id }}</dd>
              </div>
              <div v-if="detail.rent_payment_months">
                <dt>预收约定</dt>
                <dd>
                  <template v-if="detail.deposit_months !== undefined"
                    >{{
                      detail.deposit_months ? '押 ' + detail.deposit_months + ' 个月' : '免押'
                    }}
                    · </template
                  >每 {{ detail.rent_payment_months }} 个月付租
                </dd>
              </div>
              <div>
                <dt>租金</dt>
                <dd>{{ formatMoney(detail.base_rent) }}</dd>
              </div>
              <div>
                <dt>抄表费用</dt>
                <dd>{{ formatMoney(detail.meter_fee) }}</dd>
              </div>
              <div>
                <dt>固定费用</dt>
                <dd>{{ formatMoney(detail.fixed_fee) }}</dd>
              </div>
              <div v-if="detail.cash != null">
                <dt>到账净额</dt>
                <dd>{{ formatMoney(detail.cash) }}</dd>
              </div>
              <div v-if="detail.internal">
                <dt>抵扣及转抵净额</dt>
                <dd>{{ formatMoney(detail.internal) }}</dd>
              </div>
              <div>
                <dt>已结算</dt>
                <dd>{{ formatMoney(detail.settled_amount) }}</dd>
              </div>
              <div>
                <dt>{{ detail.credit ? '待退' : '剩余应收' }}</dt>
                <dd>{{ formatMoney(detail.credit || detail.balance) }}</dd>
              </div>
              <div v-if="detail.other_balance">
                <dt>其他旧单未结（不含本单）</dt>
                <dd>{{ formatMoney(detail.other_balance) }}</dd>
              </div>
              <div v-if="detail.notified_date">
                <dt>付款截止日</dt>
                <dd>{{ detail.due_date }}</dd>
              </div>
              <div>
                <dt>结清时间</dt>
                <dd>{{ formatTime(detail.paid_at) }}</dd>
              </div>
              <div>
                <dt>创建时间</dt>
                <dd>{{ formatTime(detail.created_at) }}</dd>
              </div>
              <div>
                <dt>更新时间</dt>
                <dd>{{ formatTime(detail.updated_at) }}</dd>
              </div>
            </dl>
            <BillItems v-if="detail.items?.length" :items="detail.items" />
            <section
              v-if="!detail.items?.length"
              class="bill-readings-section bill-fixed-items"
              aria-label="账单固定费用明细"
            >
              <h3>固定费用明细</h3>
              <template v-if="detail.fixed_items">
                <p>以下为 {{ detail.period_month }} 账单生成时保存的固定费用。</p>
                <dl v-if="detail.fixed_items.length" class="bill-details fixed-item-details">
                  <div v-for="item in detail.fixed_items" :key="item.meter_item_id">
                    <dt>{{ item.code }}</dt>
                    <dd>{{ formatMoney(item.amount) }}</dd>
                  </div>
                </dl>
                <p v-else>生成账单时，该房间未配置固定计费项。</p>
              </template>
              <template v-else>
                <p>此历史账单未保存生成时的固定费用明细。</p>
              </template>
            </section>
            <section
              v-if="!detail.items?.length"
              class="bill-readings-section"
              aria-label="账单抄表明细"
            >
              <BillMeterReadings
                v-if="detail.meter_readings"
                :readings="detail.meter_readings"
                :period-month="detail.period_month"
              />
              <div v-else class="bill-readings-missing">
                <h3>抄表明细</h3>
                <p>此历史账单未保存生成时的抄表明细。</p>
              </div>
            </section>
            <p v-if="generatedAt" class="hint">
              生成时间 {{ generatedAt }} ·
              {{ detail.items?.some((i) => i.adjustments.length) ? '修订账单' : '账单' }}版本
              {{ detail.version }}
            </p>
          </div>
          <BillHistory v-if="detail" :bill="detail" />
        </AsyncState>
      </el-scrollbar>
      <template #footer>
        <div class="bill-detail-actions">
          <el-button @click="detailOpen = false">关闭</el-button>
          <el-button
            type="primary"
            :disabled="!canExportDetail"
            :loading="exporting"
            @click="exportDetailImage"
          >
            {{ exporting ? '正在导出…' : '导出图片' }}
          </el-button>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.png-preview {
  display: block;
  width: 100%;
  height: auto;
}

.bills-page {
  min-width: 0;
}
.bill-metrics {
  display: grid;
  grid-template-columns: 1.2fr 1.2fr 1fr;
  margin-bottom: 1.35rem;
  gap: 1rem;
}
.metric {
  display: grid;
  gap: 0.42rem;
  align-content: start;
}
.metric > span,
.metric small {
  color: var(--text-secondary);
  font-size: 0.82rem;
  font-weight: 450;
}
.metric strong {
  font-size: clamp(1.2rem, 2.2vw, 1.75rem);
  font-weight: 620;
  letter-spacing: -0.034em;
  overflow-wrap: anywhere;
}
.metric:first-child strong {
  color: var(--orange);
}
.metric:nth-child(2) strong {
  color: var(--green);
}
.bill-panel {
  overflow: clip;
  padding: 0;
  margin-top: 1.1rem;
}
.bill-toolbar {
  padding: 1.25rem;
  align-items: flex-end;
  margin-bottom: 0;
}
.filter-month {
  width: 11rem;
}
.filter-select {
  width: min(12rem, 100%);
}
.refresh-button {
  margin-left: auto;
}
.receipt-total {
  padding: 1.2rem;
  margin-bottom: 1.3rem;
  border-radius: 1rem;
  background: var(--accent-soft);
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.55rem;
  color: var(--accent);
}
.receipt-total strong {
  font-size: 1.6rem;
}
.room-warning {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  padding: 0 1.25rem 1rem;
  color: var(--orange);
  font-size: 0.8125rem;
}
.bill-pagination {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
  align-items: center;
  padding: 1.25rem;
  border-top: 1px solid var(--border, #edf0f3);
  font-size: 0.8125rem;
}
:global(body .el-dialog.bill-detail-dialog) {
  overflow: hidden;
}
.bill-detail-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 0.75rem;
}
.bill-detail-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}
.bill-detail-scrollbar :deep(.el-scrollbar__view) {
  padding-right: 0.75rem;
}
.bill-detail-content {
  padding: 1rem;
  background: var(--surface, #fff);
}
/* Keep the exported receipt readable independently of the app theme. */
.bill-detail-content.bill-print {
  color-scheme: light;
  --text-primary: #171d29;
  --text-secondary: #485972;
  --text-tertiary: #5d687c;
  --accent: #075bbe;
  --accent-soft: #e9f2ff;
  --border: #dbe3eb;
  --hairline: #e7ebf3;
  --surface: #fff;
  color: var(--text-primary);
  background: #fff;
}
.bill-image-heading {
  margin: 0 0 1.5rem;
  color: var(--text-primary, #232b31);
  font-size: 1.25rem;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.bill-details {
  display: grid;
  gap: 0.875rem;
  margin: 0;
}
.bill-details > div {
  display: grid;
  grid-template-columns: 6rem 1fr;
  gap: 1rem;
}
.bill-details dt {
  color: var(--text-secondary, #67717c);
}
.bill-details dd {
  margin: 0;
  text-align: right;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.bill-readings-section {
  margin-top: 1.5rem;
  padding-top: 1.5rem;
  border-top: 1px solid var(--border, #edf0f3);
}
.bill-readings-missing h3,
.bill-fixed-items h3 {
  margin: 0 0 0.75rem;
  font-size: 0.9375rem;
  font-weight: 600;
}
.bill-readings-missing p,
.bill-fixed-items p {
  margin: 0.25rem 0 0;
  color: var(--text-secondary, #67717c);
  font-size: 0.8125rem;
  line-height: 1.7;
}
.fixed-item-details {
  margin-top: 1rem;
}
.fixed-item-details > div {
  grid-template-columns: minmax(0, 1fr) auto;
}
.fixed-item-details dt {
  overflow-wrap: anywhere;
}

@media (max-width: 800px) {
  .bill-metrics {
    gap: 0.6rem;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .metric:last-child {
    grid-column: 1/-1;
    display: flex;
    gap: 0.8rem;
    align-items: center;
  }
  .metric:last-child strong {
    font-size: 0.9rem;
  }
  .bill-detail-content {
    padding: 0.4rem;
  }
  .bill-toolbar {
    padding: 1rem;
  }
  .bill-toolbar {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .filter-month,
  .filter-select {
    width: 100%;
    min-width: 0;
  }
  .refresh-button {
    width: 100%;
    margin: auto 0 0;
  }
}
</style>

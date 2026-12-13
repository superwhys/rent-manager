<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { getRoomReadings, getUnitReadings, saveRoomReadings } from '@/api/readings'
import AsyncState from '@/components/common/AsyncState.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import RoomReadingCard from '@/components/readings/RoomReadingCard.vue'
import RoomReadingForm from '@/components/readings/RoomReadingForm.vue'
import { useUnits } from '@/stores/units'
import type { RoomMonthReadings, SaveReadingsInput, UnitMonthReadings } from '@/types/readings'
import { readingTotals } from '@/utils/readings'
import { currentMonth, errorMessage, formatMoney, validMonth, shanghaiDate } from '@/utils/format'

const props = defineProps<{
  initialMonth?: string
  missing?: boolean
  initialDate?: string
  initialTenant?: number
}>()
const { selectedUnitId, can } = useUnits()
const canEdit = computed(() => can('meter_reading.manage'))
const today = shanghaiDate()
const month = ref(validMonth(props.initialMonth) ? props.initialMonth : currentMonth())
const result = ref<UnitMonthReadings>()
const loading = ref(false)
const error = ref('')
const search = ref('')
const onlyMissing = ref(false)
const day = ref(props.initialDate ?? (props.initialMonth ? '' : today))
const mode = ref<'month' | 'week' | 'overdue' | 'range'>('month')
const from = ref(today)
const to = ref(today)
const range = computed(() => {
  const date = new Date(today)
  const shift = (days: number) => new Date(+date + days * 86400_000).toISOString().slice(0, 10)
  if (mode.value === 'overdue') return { to_date: shift(-1) }
  if (mode.value === 'range') return { from_date: from.value, to_date: to.value }
  if (mode.value === 'week') {
    const monday = 1 - (date.getUTCDay() || 7)
    return { from_date: shift(monday), to_date: shift(monday + 6) }
  }
  return undefined
})
const tenantId = ref(props.initialTenant)
const savedSlot = ref<RoomMonthReadings>()
const includeVacantRecords = ref(false)
const page = ref(1)
const pageSize = 12
const editorOpen = ref(false)
const editingRoom = ref<RoomMonthReadings>()
const editorLoading = ref(false)
const editorError = ref('')
const submitting = ref(false)
const submitError = ref('')
const savedNotice = ref('')
let requestId = 0
let editorRequestId = 0

const scopedRooms = computed(() =>
  (result.value?.rooms ?? []).filter(
    (room) =>
      (!search.value.trim() ||
        room.room_no.toLowerCase().includes(search.value.trim().toLowerCase())) &&
      (!day.value || room.scheduled_date === day.value) &&
      (!tenantId.value || tenantId.value === room.tenant_id) &&
      (mode.value !== 'overdue' || room.missing_count > 0),
  ),
)
const scopeTotals = computed(() => readingTotals(scopedRooms.value))
const nextMissing = computed(() =>
  scopedRooms.value.find(
    (room) =>
      room.missing_count > 0 &&
      !room.pending_review &&
      room.scheduled_date <= today &&
      (room.tenant_id !== editingRoom.value?.tenant_id ||
        room.kind !== editingRoom.value?.kind ||
        room.scheduled_date !== editingRoom.value?.scheduled_date),
  ),
)
const filteredRooms = computed(() =>
  scopedRooms.value.filter((room) => !onlyMissing.value || room.missing_count > 0),
)
const visibleRooms = computed(() =>
  filteredRooms.value.slice((page.value - 1) * pageSize, page.value * pageSize),
)
const pageCount = computed(() => Math.max(1, Math.ceil(filteredRooms.value.length / pageSize)))

function clearRoomFilters() {
  search.value = ''
  onlyMissing.value = false
  tenantId.value = undefined
  day.value = ''
  mode.value = 'month'
  savedSlot.value = undefined
  savedNotice.value = ''
}
async function showToday() {
  clearRoomFilters()
  month.value = today.slice(0, 7)
  await nextTick()
  day.value = today
}
function chooseMode(value: typeof mode.value) {
  clearRoomFilters()
  mode.value = value
}

async function loadReadings(afterSave = false) {
  const unitId = selectedUnitId.value
  const currentRequest = ++requestId
  if (!unitId) {
    result.value = undefined
    loading.value = false
    error.value = ''
    return
  }
  if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month.value)) {
    loading.value = false
    error.value = '请选择有效的抄表月份'
    return
  }
  loading.value = true
  error.value = ''
  try {
    const next = await getUnitReadings(unitId, month.value, includeVacantRecords.value, range.value)
    if (currentRequest !== requestId) return
    result.value = next
    page.value = Math.min(page.value, pageCount.value)
  } catch (cause) {
    if (currentRequest !== requestId) return
    error.value = afterSave
      ? `抄表已保存，但月度汇总刷新失败：${errorMessage(cause)}`
      : errorMessage(cause)
  } finally {
    if (currentRequest === requestId) loading.value = false
  }
}

async function openEditor(room: RoomMonthReadings) {
  if (loading.value || submitting.value || !room.readings.length) return
  const currentRequest = ++editorRequestId
  editorOpen.value = true
  editingRoom.value = room
  editorLoading.value = true
  editorError.value = ''
  submitError.value = ''
  try {
    const latest = await getRoomReadings(room.room_id, room)
    if (currentRequest === editorRequestId) editingRoom.value = latest
  } catch (cause) {
    if (currentRequest === editorRequestId) editorError.value = errorMessage(cause)
  } finally {
    if (currentRequest === editorRequestId) editorLoading.value = false
  }
}

async function save(input: SaveReadingsInput, advance = false) {
  const room = editingRoom.value
  const unitId = selectedUnitId.value
  if (!room || !unitId || submitting.value || editorLoading.value || editorError.value) return
  if (room.unit_id !== unitId || input.tenant_id !== room.tenant_id) return
  const version = editorRequestId
  submitting.value = true
  submitError.value = ''
  try {
    await saveRoomReadings(room.room_id, input)
    if (unitId !== selectedUnitId.value || version !== editorRequestId) return
    if (!advance) editorOpen.value = false
    savedSlot.value = input.defer_review ? undefined : room
    if (!advance) onlyMissing.value = false
    savedNotice.value = input.defer_review
      ? `${room.room_no} · 已暂存，待房东在租约账目核对。`
      : `${room.room_no} · ${room.scheduled_date} 读数已提交。`
    ElMessage.success(input.defer_review ? '待房东核对' : '抄表已保存')
    await loadReadings(true)
    if (advance && unitId === selectedUnitId.value && version === editorRequestId) {
      const next = nextMissing.value
      if (next && !error.value) {
        submitting.value = false
        await openEditor(next)
      } else editorOpen.value = false
    }
  } catch (cause) {
    if (unitId === selectedUnitId.value && version === editorRequestId)
      submitError.value = errorMessage(cause)
  } finally {
    submitting.value = false
  }
}

watch(
  [selectedUnitId, month, includeVacantRecords, range],
  ([unitId, periodMonth], [previousUnitId, previousMonth]) => {
    if (unitId !== previousUnitId || periodMonth !== previousMonth) result.value = undefined
    page.value = 1
    search.value = ''
    onlyMissing.value = !previousUnitId && !!props.missing
    editorOpen.value = false
    editingRoom.value = undefined
    editorRequestId++
    if (previousUnitId && (unitId !== previousUnitId || periodMonth !== previousMonth)) {
      tenantId.value = undefined
      day.value =
        unitId !== previousUnitId && periodMonth === today.slice(0, 7) && mode.value === 'month'
          ? today
          : ''
    }
    savedSlot.value = undefined
    savedNotice.value = ''
    void loadReadings()
  },
  { immediate: true },
)

watch([search, onlyMissing, day, tenantId], () => {
  page.value = 1
})

onBeforeUnmount(() => {
  requestId++
  editorRequestId++
})
</script>

<template>
  <div class="readings-page">
    <PageHeader title="月度抄表">
      <template #actions>
        <button
          class="icon-button refresh"
          aria-label="刷新记录"
          :disabled="loading || submitting"
          @click="loadReadings()"
        >
          <AppIcon name="refresh" :size="18" />
        </button>
      </template>
    </PageHeader>
    <div class="toolbar readings-toolbar">
      <div class="segmented" role="group" aria-label="抄表房间范围">
        <button :aria-pressed="!includeVacantRecords" @click="includeVacantRecords = false">
          在租及待补
        </button>
        <button :aria-pressed="includeVacantRecords" @click="includeVacantRecords = true">
          含退租记录
        </button>
      </div>
      <el-date-picker
        v-if="mode === 'month'"
        v-model="month"
        type="month"
        format="YYYY 年 MM 月"
        value-format="YYYY-MM"
        :clearable="false"
        popper-class="rent-date-picker"
        aria-label="抄表月份"
      />
      <el-input
        v-model="search"
        class="search"
        clearable
        placeholder="搜索房号"
        aria-label="搜索房号"
      >
        <template #prefix><AppIcon name="search" :size="18" /></template>
      </el-input>
    </div>
    <div class="section-heading">
      <div class="actions compact">
        <button class="btn" :class="{ 'btn-primary': day === today }" @click="showToday">
          今天应抄
        </button>
        <button
          class="btn"
          :class="{ 'btn-primary': mode === 'overdue' }"
          @click="chooseMode('overdue')"
        >
          逾期未抄
        </button>
        <button class="btn" :class="{ 'btn-primary': mode === 'week' }" @click="chooseMode('week')">
          本周
        </button>
        <button
          class="btn"
          :class="{ 'btn-primary': mode === 'month' && !day }"
          @click="chooseMode('month')"
        >
          按月
        </button>
        <button
          class="btn"
          :class="{ 'btn-primary': mode === 'range' }"
          @click="chooseMode('range')"
        >
          日期范围
        </button>
        <template v-if="mode === 'range'">
          <input type="date" v-model="from" aria-label="抄表起日" /><input
            type="date"
            v-model="to"
            aria-label="抄表止日"
          />
        </template>
        <button
          v-if="(day && day !== today) || tenantId"
          class="text-link"
          @click="clearRoomFilters"
        >
          清除筛选 {{ day }} {{ tenantId ? '· 租约 #' + tenantId : '' }}
        </button>
      </div>
      <RouterLink
        v-if="can('rent_bill.manage') && can('rent_bill.view')"
        class="btn btn-primary"
        :to="{
          path: '/bills',
          query: {
            unit_id: selectedUnitId,
            month: savedSlot?.period_month || month,
            room_id: savedSlot?.room_id,
            generate: '1',
            date: savedSlot?.scheduled_date || day || undefined,
            tenant_id: savedSlot?.tenant_id || tenantId,
          },
        }"
        >{{ savedSlot ? '预览本户账单' : '预览账单' }}</RouterLink
      >
    </div>
    <el-alert
      v-if="savedNotice"
      :title="savedNotice"
      type="success"
      show-icon
      @close="savedNotice = ''"
    />

    <section class="readings-results">
      <AsyncState
        :loading="loading"
        :has-content="!!result?.rooms.length"
        loading-layout="cards"
        :error="error"
        :empty="!selectedUnitId || !result?.rooms.length"
        :empty-title="selectedUnitId ? '所选月份暂无房间可供抄表' : '先选择一个物业'"
        :empty-description="
          selectedUnitId
            ? includeVacantRecords
              ? '当前显示租约对应的交接和月度读数。'
              : '入住后按每户对应日期抄表，可切换“含退租记录”查看历史。'
            : '选择物业后，查看当月用量和抄表进度。'
        "
        @retry="loadReadings()"
      >
        <template v-if="result">
          <section class="panel usage" aria-label="抄表项目汇总">
            <div class="reading-metrics">
              <div>
                <span class="hint">抄表费用合计</span>
                <strong class="amount">{{ formatMoney(scopeTotals.total_fee) }}</strong>
              </div>
              <div>
                <span class="hint">已录入</span>
                <strong>{{ scopeTotals.recorded }} <small>项</small></strong>
              </div>
              <div>
                <span class="hint">待录入</span>
                <strong :class="{ pending: scopeTotals.missing_count }"
                  >{{ scopeTotals.missing_count }} <small>项</small></strong
                >
              </div>
            </div>
            <details v-if="scopeTotals.summaries.length">
              <summary>
                各项用量与费用
                <span v-if="includeVacantRecords" class="hint">含已退租记录</span>
              </summary>
              <div
                v-for="summary in scopeTotals.summaries"
                :key="summary.meter_item_id + summary.unit + summary.calc_type"
                class="usage-line"
              >
                <span
                  >{{ summary.code }}
                  <small class="hint"
                    >已录 {{ summary.recorded }} · 待录 {{ summary.missing }}</small
                  ></span
                >
                <span>{{ Number(summary.usage_amount.toFixed(4)) }} {{ summary.unit }}</span>
                <strong>{{ formatMoney(summary.fee) }}</strong>
              </div>
            </details>
          </section>
          <div class="section-heading">
            <h2>
              抄表记录 <span class="hint">{{ filteredRooms.length }} 次</span>
            </h2>
            <el-checkbox v-model="onlyMissing">只看待抄表</el-checkbox>
          </div>
          <AsyncState
            :empty="!filteredRooms.length"
            :empty-title="
              onlyMissing && scopeTotals.missing_count === 0 ? '所选范围已抄完' : '没有匹配的房间'
            "
            empty-description="可切换日期范围、取消“只看待抄表”，或查看全部当月记录。"
          >
            <template #empty>
              <div class="actions">
                <button class="btn" @click="clearRoomFilters">查看全部</button>
                <RouterLink
                  v-if="
                    !scopeTotals.missing_count && can('rent_bill.manage') && can('rent_bill.view')
                  "
                  class="btn btn-primary"
                  :to="{
                    path: '/bills',
                    query: { unit_id: selectedUnitId, month, generate: '1' },
                  }"
                  >生成账单</RouterLink
                >
              </div>
            </template>
            <div class="reading-grid">
              <RoomReadingCard
                v-for="room in visibleRooms"
                :key="room.tenant_id + room.kind + room.scheduled_date"
                :room="room"
                :disabled="submitting || loading"
                :can-edit="canEdit"
                @edit="openEditor"
              />
            </div>
          </AsyncState>
          <div v-if="pageCount > 1" class="reading-pagination">
            <span class="muted">第 {{ page }} / {{ pageCount }} 页</span>
            <div class="pagination-actions">
              <el-button :disabled="page === 1" @click="page--">上一页</el-button>
              <el-button :disabled="page === pageCount" @click="page++">下一页</el-button>
            </div>
          </div>
        </template>
      </AsyncState>
    </section>

    <AppDialog
      v-model="editorOpen"
      :title="canEdit ? '记录月度用量' : '月度抄表详情'"
      width="min(600px, calc(100vw - 32px))"
      destroy-on-close
      :close-on-click-modal="false"
      :show-close="!submitting"
      :close-on-press-escape="!submitting"
    >
      <AsyncState
        :loading="editorLoading"
        loading-layout="form"
        :error="editorError"
        @retry="editingRoom && openEditor(editingRoom)"
      >
        <RoomReadingForm
          v-if="editingRoom"
          :key="editingRoom.tenant_id + editingRoom.kind + editingRoom.scheduled_date"
          :room="editingRoom"
          :busy="submitting"
          :read-only="!canEdit || editingRoom.pending_review || editingRoom.scheduled_date > today"
          :has-next="!!nextMissing"
          :error="submitError"
          @submit="save"
          @cancel="editorOpen = false"
        />
      </AsyncState>
    </AppDialog>
  </div>
</template>

<style scoped>
.refresh {
  background: var(--surface);
}
.readings-toolbar :deep(.el-date-editor.el-input) {
  width: 11rem;
  margin-left: auto;
}
.search {
  width: 13rem;
}
.usage {
  margin-bottom: 1.45rem;
}
.reading-metrics {
  display: grid;
  grid-template-columns: 1.4fr 1fr 1fr;
  gap: 1rem;
}
.reading-metrics strong {
  display: block;
  font-size: clamp(1.25rem, 2.2vw, 1.85rem);
  margin-top: 0.3rem;
  overflow-wrap: anywhere;
}
.reading-metrics strong small {
  font-size: 0.83rem;
  font-weight: 450;
}
.pending {
  color: var(--orange);
}
details {
  border-top: 1px solid var(--hairline);
  margin-top: 1rem;
  padding-top: 0.85rem;
}
summary {
  color: var(--accent);
  cursor: pointer;
  font-size: 0.89rem;
}
.usage-line {
  display: grid;
  grid-template-columns: 1.4fr 1fr 1fr;
  gap: 0.75rem;
  margin-top: 0.85rem;
  font-size: 0.9rem;
  overflow-wrap: anywhere;
  align-items: center;
}
.usage-line small {
  margin-left: 0.4rem;
}
.section-heading {
  margin-bottom: 0.95rem;
}
.section-heading h2 span {
  font-weight: 450;
  padding-left: 0.45rem;
}
.reading-grid {
  display: grid;
  gap: 1rem;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr));
}
.reading-pagination {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  margin-top: 1rem;
}
.readings-page > .el-alert {
  margin: 0.75rem 0;
}
@media (max-width: 780px) {
  .readings-toolbar .segmented {
    width: 100%;
  }
  .segmented button,
  .search {
    flex: 1;
  }
  .readings-toolbar :deep(.el-date-editor.el-input) {
    width: min(50%, 12rem);
  }
  .usage-line small {
    display: block;
    margin: 0;
  }
  .reading-metrics,
  .usage-line {
    gap: 0.5rem;
    grid-template-columns: 1.5fr 0.95fr 1fr;
  }
  .reading-metrics .hint {
    font-size: 0.75rem;
  }
}
@media (max-width: 460px) {
  .reading-metrics {
    grid-template-columns: 1.3fr 0.8fr 1fr;
  }
  .reading-metrics strong {
    font-size: 1.06rem;
    margin-top: 0.18rem;
  }
  .usage {
    margin-bottom: 0.9rem;
  }
  .usage details {
    margin-top: 0.7rem;
    padding-top: 0.55rem;
  }
}
</style>

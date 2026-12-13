<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { generateBills, previewBills } from '@/api/bills'
import { currentMonth, errorMessage, formatMoney, shanghaiDate } from '@/utils/format'
import { requestKey } from '@/utils/billing'
import { paymentLabel } from '@/utils/tenants'
import type { Due } from '@/types/bills'
import type { Room } from '@/types/rooms'

const props = defineProps<{
  unitId: number
  unitName: string
  initialRoom?: number
  tenantId?: number
  initialDate?: string
  month: string
  rooms: Room[]
}>()
const emit = defineEmits<{
  saved: [count: number, month: string, room?: number, failed?: number]
  cancel: []
}>()
const from = shallowRef(props.initialDate || (props.month || currentMonth()) + '-01')
const to = shallowRef(
  props.initialDate ||
    (props.month && props.month < currentMonth()
      ? new Date(Date.UTC(Number(props.month.slice(0, 4)), Number(props.month.slice(5)), 0))
          .toISOString()
          .slice(0, 10)
      : shanghaiDate()),
)
const roomID = shallowRef(props.initialRoom)
const kind = shallowRef('')
const rows = shallowRef<Due[]>([])
const selected = shallowRef<string[]>([])
const remark = shallowRef('')
const error = shallowRef('')
const loading = shallowRef(false)
const saving = shallowRef(false)
const reload = shallowRef(0)
const failures = shallowRef<string[]>([])
const key = requestKey()
const keyOf = (row: Due) => row.tenant_id + '-' + row.scheduled_date
const choices = computed(() => rows.value.filter((row) => selected.value.includes(keyOf(row))))
const total = computed(() => choices.value.reduce((sum, g) => sum + g.amount, 0))
const eligible = (row: Due) => row.lines.length > 0 && !row.review
watch(
  [from, to, roomID, kind, reload],
  async (_, __, onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    rows.value = []
    selected.value = []
    loading.value = false
    error.value = ''
    if (!from.value || !to.value || from.value > to.value) {
      error.value = '请核对结算起止日期'
      return
    }
    loading.value = true
    try {
      const result = await previewBills(
        props.unitId,
        {
          from_date: from.value,
          to_date: to.value,
          room_id: roomID.value,
          tenant_id: props.tenantId,
          fee_kind: kind.value || undefined,
        },
        controller.signal,
      )
      if (controller.signal.aborted) return
      rows.value = result
      selected.value = result.filter((r) => eligible(r) && !r.missing).map(keyOf)
    } catch (err) {
      if (!controller.signal.aborted) error.value = errorMessage(err)
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)
async function submit() {
  if (loading.value || saving.value || !choices.value.length) return
  saving.value = true
  error.value = ''
  try {
    const result = await generateBills(
      props.unitId,
      key([choices.value, remark.value]),
      choices.value,
      remark.value.trim(),
    )
    failures.value = result
      .filter((v) => v.error)
      .map((v) => `租约 #${v.tenant_id} · ${v.scheduled_date} · ${v.error}`)
    if (failures.value.length) reload.value++
    emit(
      'saved',
      result.length - failures.value.length,
      from.value.slice(0, 7) === to.value.slice(0, 7) ? from.value.slice(0, 7) : '',
      roomID.value,
      failures.value.length || undefined,
    )
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <form class="stack" @submit.prevent="submit">
    <div class="between">
      <strong
        >{{ unitName }}<template v-if="tenantId"> · 租约 #{{ tenantId }}</template></strong
      >
      <button type="button" class="text-link" :disabled="loading || saving" @click="reload++">
        刷新预览
      </button>
    </div>
    <div class="form-grid">
      <label class="field"
        ><span>结算起日</span><input v-model="from" type="date" :disabled="saving" required
      /></label>
      <label class="field"
        ><span>结算止日</span
        ><input v-model="to" type="date" :max="shanghaiDate()" :disabled="saving" required
      /></label>
    </div>
    <label class="field">
      <span>本次开单项目</span>
      <el-select
        v-model="kind"
        :disabled="saving"
        :empty-values="[null, undefined]"
        aria-label="本次开单项目"
      >
        <el-option value="" label="合收所有到期费用" />
        <el-option value="RENT" label="只收房租" />
        <el-option value="METER" label="只收水电" />
        <el-option value="FIXED" label="只收固定费" />
      </el-select>
    </label>
    <p v-if="kind" class="hint">未选的费用会继续保留在待办中。</p>
    <el-select
      v-if="rooms.length && !tenantId"
      v-model="roomID"
      clearable
      filterable
      aria-label="开单房间"
      :disabled="saving"
      placeholder="全部房间"
    >
      <el-option v-for="room in rooms" :key="room.id" :value="room.id" :label="room.room_no" />
    </el-select>
    <div v-if="failures.length" role="alert" class="form-error">
      部分账单未生成，已刷新可选项。
      <p v-for="line in failures" :key="line">{{ line }}</p>
    </div>
    <p v-if="loading" class="hint">正在按租约核对应收…</p>
    <p v-else-if="!rows.length && !error" class="hint">
      所选期间暂无待出费用，已出项目不会重复计费。
    </p>
    <div v-else-if="rows.length" class="items">
      <label
        v-for="row in rows"
        :key="keyOf(row)"
        class="entry"
        :class="{ selected: selected.includes(keyOf(row)) }"
      >
        <input
          v-model="selected"
          type="checkbox"
          :value="keyOf(row)"
          :disabled="saving || !eligible(row)"
          :aria-label="'选择 ' + (row.room_no ?? row.room_id) + ' ' + row.scheduled_date"
        />
        <div class="lines">
          <div class="between">
            <strong>{{ row.room_no ?? '房间 #' + row.room_id }} · {{ row.scheduled_date }}</strong
            ><b>{{ formatMoney(row.amount) }}</b>
          </div>
          <small class="muted"
            ><template v-if="row.floor">{{ row.floor }} 层 · </template>租约 #{{ row.tenant_id }} ·
            <template v-if="row.deposit_months != null"
              >{{ row.deposit_months ? '押 ' + row.deposit_months + ' 个月' : '免押' }} · </template
            >{{ paymentLabel(row.rent_payment_months) }}</small
          >
          <div v-for="line in row.lines" :key="line.source_key" class="between fee">
            <span
              >{{ line.label }}<small>{{ line.start_date }} 至 {{ line.end_date }}</small></span
            >
            <span>{{ formatMoney(line.amount) }}</span>
          </div>
          <small v-if="row.previous_balance" class="muted"
            >其他旧单待收 {{ formatMoney(row.previous_balance) }}，未计入本单</small
          >
          <p v-if="row.review" class="warning">有待核对的更正，请先核对本租约。</p>
          <p v-else-if="row.missing" class="warning">
            待补 {{ row.missing_items?.join('、') || '水电读数' }}。{{
              eligible(row) ? '勾选后先收已确定的费用，水电补抄后另结。' : '请先完成抄表。'
            }}
          </p>
        </div>
      </label>
    </div>
    <label class="field"
      ><span>账单备注（选填）</span><input v-model="remark" maxlength="255" :disabled="saving"
    /></label>
    <p v-if="error" class="form-error" role="alert">{{ error }}</p>
    <div class="dialog-actions">
      <button type="button" class="btn" :disabled="saving" @click="emit('cancel')">返回</button>
      <el-button
        type="primary"
        native-type="submit"
        :loading="saving"
        :disabled="loading || !choices.length"
        >生成 {{ choices.length }} 笔 · {{ formatMoney(total) }}</el-button
      >
    </div>
  </form>
</template>
<style scoped>
.items,
.lines {
  display: grid;
  gap: 0.6rem;
  min-width: 0;
  overflow-wrap: anywhere;
}
.entry {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 0.8rem;
  padding: 1rem;
  border: 1px solid var(--border);
  border-radius: 1rem;
  cursor: pointer;
}
.entry.selected {
  background: var(--accent-soft);
  border-color: var(--accent);
}
.entry input {
  margin-top: 0.2rem;
}
.entry b {
  font-variant-numeric: tabular-nums;
}
.fee {
  font-size: 0.875rem;
}
.fee small {
  display: block;
  color: var(--text-secondary);
  margin-top: 0.2rem;
}
.warning {
  font-size: 0.82rem;
  color: var(--orange);
  line-height: 1.5;
  margin: 0;
}
</style>

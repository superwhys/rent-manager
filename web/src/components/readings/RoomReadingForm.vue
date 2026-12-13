<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import type { ReadingPreview, RoomMonthReadings, SaveReadingsInput } from '@/types/readings'
import { formatReadingPrice, readingFee, readingUsage } from '@/utils/readings'
import { errorMessage, formatMoney, formatDate, shanghaiDate } from '@/utils/format'
import { requestKey } from '@/utils/billing'
import { previewReading } from '@/api/readings'
import SharedHandover from './SharedHandover.vue'
import ReadingChanges from './ReadingChanges.vue'

const props = defineProps<{
  room: RoomMonthReadings
  busy: boolean
  readOnly: boolean
  hasNext: boolean
  error: string
}>()
const emit = defineEmits<{ submit: [input: SaveReadingsInput, advance: boolean]; cancel: [] }>()
const room = props.room
const draft = ref(
  room.readings.map((line) => ({
    line,
    value: line.current_reading?.toString() ?? '',
    remark: line.remark ?? '',
    combine: line.combine_gap ?? false,
    baseline: '',
    oldValue: room.kind === 'RATE' ? (line.current_reading?.toString() ?? '') : '',
  })),
)
const kind = shallowRef<string>(room.kind)
const date = shallowRef(room.scheduled_date)
const time = shallowRef('')
const extra = computed(() => kind.value === 'REPLACE' || kind.value === 'RATE')
const rows = computed(() =>
  draft.value.filter((r) => !extra.value || r.line.meter_item.calc_type === 'DIFFERENCE'),
)
const problem = shallowRef('')
const loading = shallowRef(false)
const preview = shallowRef<ReadingPreview>()
const submitted = shallowRef<SaveReadingsInput>()
const transfer = shallowRef(false)
const shared = shallowRef(false)
const key = requestKey()
const advanced = shallowRef(false)
const title = computed(() =>
  room.kind === 'OPEN'
    ? '入住表底'
    : room.kind === 'CLOSE'
      ? '退租交接'
      : room.kind === 'RATE'
        ? '换价分界'
        : '月度抄表',
)
function cost(row: (typeof draft.value)[number]) {
  if (
    extra.value ||
    room.kind === 'OPEN' ||
    row.value === '' ||
    (row.line.segments && row.line.segments.length > 1)
  )
    return
  const usage = readingUsage(
    row.line.meter_item.calc_type,
    Number(row.value),
    row.line.previous_reading,
  )
  if (usage === undefined) return
  return `${Number(usage.toFixed(4))} ${row.line.meter_item.unit} · ${formatReadingPrice(readingFee(usage, row.line.meter_item.unit_price))}`
}
async function submit(advance = false, defer = false) {
  if (loading.value || props.busy || props.readOnly) return
  problem.value = ''
  if (preview.value && submitted.value) {
    if (preview.value.handover && !shared.value) {
      problem.value = '请先核对前后两份租约的交接读数与差额'
      return
    }
    const pending = defer || !preview.value.changes
    const confirm = {
      ...submitted.value,
      transfer_credit: !pending && transfer.value,
      confirm_changes: !pending,
      confirm_handover: !!preview.value.handover && shared.value,
      defer_review: pending,
    }
    emit('submit', { ...confirm, request_id: key(confirm) }, advanced.value)
    return
  }
  const body: SaveReadingsInput = {
    tenant_id: room.tenant_id,
    revision: room.revision,
    scheduled_date: extra.value ? date.value : room.scheduled_date,
    period_month: room.period_month,
    kind: kind.value,
    readings: [],
  }
  for (const row of rows.value) {
    const line = row.line
    if (line.shared_point_id) continue
    const value = extra.value ? row.oldValue : row.value
    if (value === '') {
      if (!extra.value && line.is_recorded) {
        problem.value = '已录入的读数不能清空'
        return
      }
      continue
    }
    if (
      !extra.value &&
      Number(value) === line.current_reading &&
      row.remark === (line.remark ?? '') &&
      date.value === room.scheduled_date &&
      !time.value
    )
      continue
    if (kind.value === 'REPLACE' && !row.baseline) {
      problem.value = '请填写新表的起始读数'
      return
    }
    body.readings.push({
      meter_item_id: line.meter_item.id,
      current_reading: Number(value),
      combine_gap: row.combine,
      new_baseline: kind.value === 'REPLACE' ? Number(row.baseline) : undefined,
      reading_time:
        date.value === room.scheduled_date && !time.value && line.is_recorded && !extra.value
          ? line.reading_time
          : date.value + 'T' + (time.value || '00:00') + ':00+08:00',
      remark: row.remark.trim() || undefined,
    })
  }
  if (!body.readings.length) {
    problem.value = '请至少填写一项新读数'
    return
  }
  loading.value = true
  try {
    const result = await previewReading(room.room_id, body)
    const ready = {
      ...body,
      preview_hash: result.preview_hash,
      request_id: key([body, result.preview_hash]),
    }
    if (!result.requires_review) {
      emit('submit', ready, advance)
      return
    }
    transfer.value = shared.value = false
    preview.value = result
    submitted.value = ready
    advanced.value = advance
  } catch (err) {
    problem.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}
</script>
<template>
  <form class="reading-form" @submit.prevent="submit()">
    <p class="form-context">
      <strong>{{ room.room_no }}</strong
      ><span>{{ room.scheduled_date }} · {{ title }} · 租约 #{{ room.tenant_id }}</span>
    </p>
    <template v-if="preview">
      <p class="hint">本次变更会影响已出账费用，原始账单与收款记录会保留。</p>
      <ReadingChanges v-if="preview.changes" :changes="preview.changes" :extra="preview.extra" />
      <p v-else>提交后由房东确认金额，核对前原读数继续有效。</p>
      <SharedHandover v-if="preview.handover" v-model="shared" :data="preview.handover" />
      <el-checkbox v-else-if="preview.transferable > 0" v-model="transfer"
        >转抵本次应补水电 {{ formatMoney(preview.transferable) }}</el-checkbox
      >
    </template>
    <template v-else>
      <p v-if="room.pending_review" class="hint">本户有待读数更正，请由房东在租约账目中核对。</p>
      <p v-else class="hint form-intro">
        {{
          room.kind === 'OPEN'
            ? '记录入住时的表底，不收使用费。'
            : '可以分次保存。水电每月结算，遇收房租日合并出账。'
        }}
      </p>
      <div v-if="!readOnly" class="form-grid">
        <label
          v-if="
            room.kind !== 'OPEN' &&
            room.kind !== 'RATE' &&
            room.readings.some((l) => l.meter_item.calc_type === 'DIFFERENCE')
          "
          class="field"
        >
          <span>记录类型</span>
          <el-select v-model="kind" aria-label="记录类型">
            <el-option :value="room.kind" :label="title" />
            <el-option value="REPLACE" label="更换表具" />
            <el-option value="RATE" label="换价分界" />
          </el-select>
        </label>
        <label class="field"
          ><span>实际抄表日</span
          ><input
            type="date"
            v-model="date"
            :max="shanghaiDate()"
            :disabled="(room.kind !== 'MONTHLY' && !extra) || room.kind === 'RATE'"
            required
        /></label>
        <label class="field">
          <span>抄表时间（北京时间）</span>
          <input type="time" v-model="time" :required="kind === 'REPLACE'" />
        </label>
      </div>
      <fieldset
        v-for="row in rows"
        :key="row.line.meter_item.id"
        class="reading-item"
        :disabled="busy || loading || readOnly || !!row.line.shared_point_id"
      >
        <legend>
          {{ row.line.meter_item.code }} <span>{{ row.line.meter_item.unit }}</span>
        </legend>
        <div class="reading-meta">
          <span>{{
            row.line.meter_item.calc_type === 'DIFFERENCE' ? '按差值计费' : '按本次用量计费'
          }}</span>
          <span
            >{{ formatReadingPrice(row.line.meter_item.unit_price) }} /
            {{ row.line.meter_item.unit }}</span
          >
        </div>
        <div v-if="extra" class="reading-fields">
          <label class="field"
            ><span>{{ kind === 'REPLACE' ? '旧表末值' : '分界读数' }}</span
            ><input
              v-model="row.oldValue"
              type="text"
              inputmode="decimal"
              pattern="[0-9]+([.][0-9]+)?"
              placeholder="空白不变"
          /></label>
          <label v-if="kind === 'REPLACE'" class="field"
            ><span>新表初值</span
            ><input v-model="row.baseline" inputmode="decimal" pattern="[0-9]+([.][0-9]+)?"
          /></label>
        </div>
        <div v-else class="reading-fields">
          <label v-if="row.line.previous_reading != null" class="field"
            ><span>上次读数 · {{ row.line.previous_date }}</span
            ><input :value="row.line.previous_reading" disabled
          /></label>
          <label class="field"
            ><span>{{
              room.kind === 'OPEN'
                ? '起始读数'
                : row.line.meter_item.calc_type === 'DIRECT'
                  ? '本次用量'
                  : '本次读数'
            }}</span>
            <input
              v-model="row.value"
              inputmode="decimal"
              pattern="[0-9]+([.][0-9]+)?"
              :aria-label="row.line.meter_item.code + '本次读数'"
              placeholder="待填写"
            />
          </label>
        </div>
        <p v-if="row.line.reading_time" class="hint">
          上次登记的实际读数时间 {{ formatDate(row.line.reading_time) }}
        </p>
        <p v-if="row.line.shared_point_id" class="hint">沿用上户交接读数。</p>
        <p v-if="row.line.vacant_usage != null" class="hint">
          空置期用量 {{ row.line.vacant_usage }} {{ row.line.meter_item.unit }}，由房东承担。
        </p>
        <p v-if="row.line.covered" class="hint">已跨月合并计费。补录实际读数后需核对相邻费用。</p>
        <el-checkbox v-if="row.line.gap && !extra && !readOnly" v-model="row.combine"
          >确认从上次实读起合并漏抄区间</el-checkbox
        >
        <p v-if="cost(row)" class="usage-preview">预计 {{ cost(row) }}</p>
        <div v-else-if="row.line.segments?.length" class="hint">
          <p v-for="part in row.line.segments" :key="part.from">
            {{ part.previous_reading }} → {{ part.current_reading }} ·
            {{ formatReadingPrice(part.amount) }}
          </p>
        </div>
        <label class="field reading-remark"
          ><span>备注（选填）</span><input v-model="row.remark" maxlength="255"
        /></label>
      </fieldset>
    </template>
    <p v-if="problem || error" class="form-error" role="alert">{{ problem || error }}</p>
    <div class="form-actions">
      <button
        type="button"
        class="btn"
        :disabled="busy || loading"
        @click="preview ? (preview = undefined) : emit('cancel')"
      >
        返回
      </button>
      <template v-if="!readOnly">
        <el-button
          v-if="hasNext && !preview && !extra"
          :disabled="busy || loading"
          @click="submit(true)"
          >保存并继续</el-button
        >
        <button
          v-if="preview?.changes && !preview.handover"
          type="button"
          class="btn"
          :disabled="busy || loading"
          @click="submit(false, true)"
        >
          暂存待核对
        </button>
        <el-button type="primary" native-type="submit" :loading="busy || loading">{{
          preview ? (preview.changes ? '确认更正' : '提交房东核对') : '保存抄表'
        }}</el-button>
      </template>
    </div>
  </form>
</template>
<style scoped>
.reading-form {
  display: grid;
  gap: 1.25rem;
}
.form-context {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  margin: 0;
}
.form-context strong {
  font-size: 1.5rem;
  letter-spacing: -0.035em;
  overflow-wrap: anywhere;
}
.form-context > span {
  color: var(--text-secondary, #67717c);
}
.form-intro {
  margin: 0;
  font-size: 0.8125rem;
  line-height: 1.7;
}
.reading-item {
  min-width: 0;
  border: 1px solid var(--border, #e6e9ee);
  border-radius: 1rem;
  padding: 1rem;
}
.reading-item legend {
  padding: 0 0.4rem;
  font-weight: 600;
}
.reading-item legend span {
  margin-left: 0.375rem;
  font-size: 0.75rem;
  font-weight: 400;
}
.reading-meta {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 1rem;
  color: var(--text-secondary, #67717c);
  font-size: 0.75rem;
}
.reading-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
}
.reading-fields input:disabled {
  background: var(--surface-secondary);
  opacity: 1;
}
.reading-fields .field:only-child {
  grid-column: 1 / -1;
}
.field-error {
  margin: 0.5rem 0 0;
  color: var(--danger, #b64646);
  font-size: 0.8125rem;
}
.usage-preview {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin: 0.75rem 0 0;
  font-size: 0.8125rem;
}
.usage-preview > span {
  color: var(--text-secondary, #67717c);
  font-size: 0.75rem;
}
.reading-remark {
  margin-top: 1rem;
}
.form-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.form-actions > span {
  margin-right: auto;
  font-size: 0.75rem;
}

@media (max-width: 450px) {
  .form-actions :deep(.el-button) {
    padding-inline: 0.65rem;
  }
  .reading-fields {
    gap: 0.6rem;
  }
  .reading-fields .field > span {
    font-size: 0.8rem;
  }
  .form-actions > span {
    display: none;
  }
}
</style>

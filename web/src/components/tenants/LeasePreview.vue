<script setup lang="ts">
import { computed, onMounted, shallowRef, useTemplateRef } from 'vue'
import type { LeasePreview } from '@/types/tenants'
import { formatReadingPrice } from '@/utils/readings'
import ReadingChanges from '@/components/readings/ReadingChanges.vue'
import { formatMoney } from '@/utils/format'

const props = defineProps<{
  preview: LeasePreview
  previousEnd?: string
  adjusting: boolean
  roomNo?: string
}>()
const summary = useTemplateRef<HTMLElement>('summary')
onMounted(() => summary.value?.scrollIntoView({ block: 'start' }))
const firstFees = computed(() =>
  props.preview.months
    .flatMap((m) => m.charges)
    .filter((c) => c.kind === 'FIXED' && c.due_date === props.preview.term.effective_from),
)
const expanded = shallowRef(false)
const cutoff = computed(() => (props.adjusting ? props.preview.term.effective_from : undefined))
const dates = computed(() => {
  const list = new Map<string, { date: string; rent: number; fixed: number; periods: string[] }>()
  for (const m of props.preview.months) {
    for (const line of m.charges) {
      if (
        cutoff.value
          ? line.end_date < cutoff.value
          : props.previousEnd && line.end_date <= props.previousEnd
      )
        continue
      const row = list.get(line.due_date) ?? {
        date: line.due_date,
        rent: 0,
        fixed: 0,
        periods: [] as string[],
      }
      if (line.kind === 'RENT') {
        row.rent += line.amount
        row.periods.push(`${line.start_date} 至 ${line.end_date}`)
      } else row.fixed += line.amount
      list.set(row.date, row)
    }
    if ((!props.previousEnd || m.start_date > props.previousEnd) && !list.has(m.start_date))
      list.set(m.start_date, { date: m.start_date, rent: 0, fixed: 0, periods: [] })
  }
  return Array.from(list.values()).sort((a, b) => a.date.localeCompare(b.date))
})
const visibleDates = computed(() =>
  expanded.value || dates.value.length <= 4
    ? dates.value
    : [...dates.value.slice(0, 3), ...dates.value.slice(-1)],
)
</script>

<template>
  <section ref="summary" class="stack lease-preview" aria-label="租约费用预览">
    <template v-if="!previousEnd">
      <div class="between">
        <b>{{ roomNo }} 房 · {{ preview.term.effective_from }} 入住</b>
        <span class="hint">每 {{ preview.term.rent_payment_months }} 个月付租</span>
      </div>
      <div class="between">
        <span>首期房租（{{ dates[0]?.periods.length }} 个月）</span>
        <b>{{ formatMoney(dates[0]?.rent ?? 0) }}</b>
      </div>
      <div v-for="fee in firstFees" :key="fee.source_key" class="between">
        <span>{{ fee.label }}（首月）</span>
        <b>{{ formatMoney(fee.amount) }}</b>
      </div>
      <div v-if="preview.deposit_amount" class="between">
        <span>押金</span><b>{{ formatMoney(preview.deposit_amount) }}</b>
      </div>
    </template>
    <div class="estimate">
      <template v-if="!previousEnd">
        <span>入住合计</span>
        <strong>{{ formatMoney(preview.first_total) }}</strong>
        <small
          >首期账单 {{ formatMoney(preview.first_total - preview.deposit_amount)
          }}<template v-if="preview.deposit_amount"> · 押金单独记账</template></small
        >
      </template>
      <template v-else-if="adjusting">
        <span>{{ preview.term.effective_from }} 起执行新约定</span>
        <strong>{{ formatMoney(preview.term.monthly_rent) }} / 月</strong>
        <small
          >每 {{ preview.term.rent_payment_months }} 个月预收。原押金
          {{ formatMoney(preview.deposit_amount) }} 保持不变。</small
        >
      </template>
      <template v-else>
        <span>续约后首笔新增费用</span>
        <strong>{{ formatMoney((dates[0]?.rent ?? 0) + (dates[0]?.fixed ?? 0)) }}</strong>
        <small>押金保持不变，已覆盖的期间不重复计费。</small>
      </template>
    </div>
    <p v-if="preview.payment_change_date" class="hint">
      {{ preview.payment_change_date }} 开始每
      {{ preview.term.rent_payment_months }} 个月预收一次，已开过的租金月保持原安排。
    </p>
    <div v-if="preview.handover?.length">
      <b>上一户交接记录</b>
      <p v-for="point in preview.handover" :key="point.id" class="hint">
        租约 #{{ point.tenant_id }} · {{ point.checkout_date }}
        {{ preview.term.items.find((item) => item.id === point.meter_item_id)?.code }} 末值
        {{ point.current_reading }}。
        {{
          point.checkout_date === preview.term.effective_from
            ? '同日入住自动沿用此读数。'
            : '空置期间的用量由房东承担。'
        }}
      </p>
    </div>
    <div v-if="previousEnd && preview.term.items.length">
      <b>约定收费</b>
      <p v-for="fee in preview.term.items" :key="fee.id" class="hint">
        {{ fee.code }} · {{ formatReadingPrice(fee.unit_price) }} / {{ fee.unit }}
      </p>
    </div>
    <section v-if="preview.review_required" class="stack">
      <b>已出账费用有变化</b>
      <ReadingChanges v-if="preview.changes" :changes="preview.changes" />
      <p class="hint">保存后由房东在「租约账目」确认补退差额。确认前暂停发单和收款。</p>
    </section>
    <details :open="!!previousEnd">
      <summary>{{ previousEnd ? '费用明细' : '查看租期内的收费安排' }}</summary>
      <p v-if="adjusting" class="hint">
        以下为涉及变更的租金月及固定费，按原预收日归组。已出账部分仅处理上方差额。
      </p>
      <div v-for="row in visibleDates" :key="row.date" class="preview-line">
        <b>{{ row.date }}</b>
        <div>
          <span v-if="row.periods.length">房租 {{ formatMoney(row.rent) }}</span>
          <span v-else>本月无需预收房租</span>
          <span v-if="row.fixed">固定费 {{ formatMoney(row.fixed) }}</span>
          <small v-if="row.periods.length"
            >{{ row.periods[0]?.slice(0, 10) }} 至
            {{ row.periods[row.periods.length - 1]?.slice(-10) }}</small
          >
        </div>
      </div>
      <button v-if="dates.length > 4" type="button" class="text-link" @click="expanded = !expanded">
        {{ expanded ? '收起明细' : `查看全部 ${dates.length} 个结算日` }}
      </button>
    </details>
    <p class="hint">
      下次收房租 {{ preview.next_rent_date || '无' }} · 下次抄表
      {{ preview.next_reading_date || '无' }}。 水电按月另算，遇收房租日合单。
    </p>
  </section>
</template>

<style scoped>
.lease-preview {
  gap: 0.85rem;
  overflow-wrap: anywhere;
}
.estimate {
  display: grid;
  gap: 0.3rem;
  padding: 1rem;
  border-radius: 1rem;
  background: var(--surface-secondary);
}
.estimate strong {
  font-size: 1.55rem;
  color: var(--accent);
  font-variant-numeric: tabular-nums;
}
.preview-line {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.75rem 0;
  border-bottom: 1px solid var(--hairline);
  font-size: 0.86rem;
}
.preview-line div {
  display: grid;
  gap: 0.3rem;
  text-align: right;
  margin-left: auto;
}
small {
  color: var(--text-secondary);
  font-size: 0.8rem;
}
</style>

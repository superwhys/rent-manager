<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { useUnits } from '@/stores/units'
import { getReport } from '@/api/home'
import { currentMonth, errorMessage, formatMoney, validMonth } from '@/utils/format'
import CashReport from '@/components/reports/CashReport.vue'
import { cashEntries, downloadCSV, cashCSV, reportCSV, totals } from '@/utils/reports'
import type { Report } from '@/types/home'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import AppIcon from '@/components/common/AppIcon.vue'

const { units, can, accessVersion } = useUnits()
const options = computed(() => units.value.filter((unit) => can('rent_bill.view', unit)))
const cash = shallowRef(false)
const period = shallowRef('')
const channel = shallowRef('')
const operator = shallowRef('')
const unitID = shallowRef(0)
const end = shallowRef(currentMonth())
const report = shallowRef<Report>()
const selected = shallowRef(11)
const loading = shallowRef(false)
const error = shallowRef('')
let pending: AbortController | undefined
const months = computed(() => report.value?.months ?? [])
const range = computed(() => `${months.value[0]?.period_month} 至 ${end.value}`)
const sum = computed(() => totals(months.value))
const max = computed(() => Math.max(1, ...months.value.map((m) => m.received + m.unpaid)))
const active = computed(() => months.value[selected.value])

async function loadReport(exportCSV = false) {
  pending?.abort()
  const controller = new AbortController()
  pending = controller
  if (!exportCSV) report.value = undefined
  error.value = ''
  if (!validMonth(end.value)) {
    error.value = '请选择有效的截止月份'
    loading.value = false
    return
  }
  loading.value = true
  try {
    const data = await getReport(end.value, unitID.value || undefined, controller.signal)
    if (controller.signal.aborted) return
    report.value = data
    if (!exportCSV) selected.value = 11
    else if (data.unit_count) download()
  } catch (cause) {
    if (!controller.signal.aborted) {
      report.value = undefined
      error.value = errorMessage(cause)
    }
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

watch(
  [unitID, end, accessVersion],
  () => {
    period.value = channel.value = operator.value = ''
    void loadReport()
  },
  { immediate: true },
)
onBeforeUnmount(() => pending?.abort())

function download() {
  const current = report.value
  if (!current) return
  const content = cash.value
    ? cashCSV(
        cashEntries(current.cash ?? [], period.value, channel.value, operator.value),
        !!current.deposit_units,
      )
    : reportCSV(current.months)
  const name = `租序-${cash.value ? '到账流水' : '收缴进度'}-${unitID.value ? '房源' + unitID.value : '全部房源'}-${cash.value && period.value ? period.value : end.value}.csv`
  downloadCSV(name, content)
}
</script>

<template>
  <PageHeader title="经营报表">
    <template #actions>
      <button
        v-if="report?.unit_count"
        class="btn btn-primary"
        :disabled="loading"
        @click="loadReport(true)"
      >
        <AppIcon name="download" :size="17" />导出{{ cash ? '所选流水' : '收缴' }} CSV
      </button>
    </template>
  </PageHeader>
  <div class="toolbar report-filters">
    <div class="segmented">
      <button :aria-pressed="!cash" @click="cash = false">收缴进度</button>
      <button :aria-pressed="cash" @click="cash = true">到账流水</button>
    </div>
    <el-select v-model="unitID" aria-label="报表房源" filterable>
      <el-option label="全部可见房源" :value="0" />
      <el-option v-for="unit in options" :key="unit.id" :value="unit.id" :label="unit.name" />
    </el-select>
    <el-date-picker
      v-model="end"
      placeholder="截止月份"
      type="month"
      :clearable="false"
      value-format="YYYY-MM"
      format="YYYY-MM"
      aria-label="截止月份"
      popper-class="rent-date-picker"
    />
    <span class="hint">{{
      cash ? '按到账日汇总最近 12 个月。' : '按计划结算日汇总，含押金抵账，不含取消单。'
    }}</span>
  </div>
  <AsyncState
    :loading="loading"
    :has-content="!!report?.unit_count"
    :error="error"
    :empty="!report?.unit_count"
    empty-title="没有可统计的房源"
    empty-description="添加自己的房源，或请房东授予账单查看权限。"
    @retry="loadReport()"
  >
    <CashReport
      v-if="cash && report"
      :report="report"
      v-model:period="period"
      v-model:channel="channel"
      v-model:operator="operator"
    />
    <div v-else-if="report && active" class="stack">
      <section class="panel">
        <div class="section-heading">
          <h2>近 12 个月收缴进度</h2>
          <span class="hint">{{ range }} · {{ report.unit_count }} 处房源</span>
        </div>
        <dl class="totals">
          <div>
            <dt>应收合计</dt>
            <dd class="amount">{{ formatMoney(sum.received + sum.unpaid) }}</dd>
          </div>
          <div>
            <dt><i class="paid" />已结金额 · 结清 {{ sum.paid_count }} 笔</dt>
            <dd class="amount">{{ formatMoney(sum.received) }}</dd>
          </div>
          <div>
            <dt><i class="unpaid" />待收 · {{ sum.unpaid_count }} 笔</dt>
            <dd class="amount">{{ formatMoney(sum.unpaid) }}</dd>
          </div>
        </dl>
        <div class="bars" role="group" aria-label="选择月份查看费用构成">
          <button
            v-for="(item, i) in months"
            :key="item.period_month"
            :aria-label="item.period_month + ' 月度明细'"
            :aria-pressed="selected === i"
            @click="selected = i"
          >
            <span class="bar">
              <span
                v-if="item.unpaid"
                class="unpaid"
                :style="{ height: (100 * item.unpaid) / max + '%' }"
              />
              <span class="paid" :style="{ height: (100 * item.received) / max + '%' }" />
            </span>
            <small>{{ Number(item.period_month.slice(-2)) }}<span>月</span></small>
          </button>
        </div>
        <div class="breakdown">
          <div class="between">
            <strong>{{ active.period_month }} 费用构成</strong>
            <RouterLink
              v-if="unitID"
              :to="{ path: '/bills', query: { unit_id: unitID, month: active.period_month } }"
              class="text-link"
              >查看账单 <AppIcon name="arrow-right" :size="16"
            /></RouterLink>
          </div>
          <dl>
            <div>
              <dt>房间租金</dt>
              <dd>{{ formatMoney(active.base_rent) }}</dd>
            </div>
            <div>
              <dt>抄表费</dt>
              <dd>{{ formatMoney(active.meter_fee) }}</dd>
            </div>
            <div>
              <dt>固定费用</dt>
              <dd>{{ formatMoney(active.fixed_fee) }}</dd>
            </div>
          </dl>
        </div>
      </section>
      <section class="panel">
        <h2>月度明细</h2>
        <p class="hint">
          {{ active.period_month }} · 应出未出 {{ active.unissued }} 户（可计
          {{ formatMoney(active.expected) }}，缺表部分另计） · 已逾期
          {{ formatMoney(active.overdue) }} · 多收待退 {{ formatMoney(active.credit) }}
        </p>
        <table>
          <thead>
            <tr>
              <th>账期</th>
              <th>应收</th>
              <th>已结</th>
              <th>待收</th>
              <th>收款进度</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="m in [...months].reverse()"
              :key="m.period_month"
              :class="{ chosen: m === active }"
            >
              <th scope="row">{{ m.period_month }}</th>
              <td>{{ formatMoney(m.received + m.unpaid) }}</td>
              <td>{{ formatMoney(m.received) }}</td>
              <td>{{ formatMoney(m.unpaid) }}</td>
              <td>
                {{
                  m.received + m.unpaid
                    ? Math.round((m.received * 100) / (m.received + m.unpaid)) + '%'
                    : '—'
                }}
              </td>
            </tr>
          </tbody>
        </table>
      </section>
    </div>
  </AsyncState>
</template>

<style scoped>
.report-filters .el-select {
  width: min(100%, 16rem);
}
.report-filters :deep(.el-date-editor.el-input) {
  width: 12rem;
}
.report-filters .hint {
  margin-left: auto;
}
dl {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}
dt,
th {
  color: var(--text-secondary);
  font-size: 0.82rem;
  font-weight: 450;
}
dd {
  margin-top: 0.3rem;
  font-weight: 570;
  overflow-wrap: anywhere;
}
.totals dd {
  font-size: clamp(1.12rem, 2.3vw, 1.8rem);
}
.totals i {
  display: inline-block;
  width: 0.55rem;
  height: 0.55rem;
  border-radius: 50%;
  margin-right: 0.38rem;
}
.paid {
  background: var(--el-color-primary);
}
.unpaid {
  background: #ffa838;
}
.bars {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: 0.5rem;
  margin: 1.4rem 0;
}
.bars button {
  padding: 0.6rem 0;
  border-radius: 0.75rem;
  color: var(--text-secondary);
}
.bars button:hover {
  background: var(--surface-secondary);
}
.bars button[aria-pressed='true'] {
  color: var(--accent);
  background: var(--accent-soft);
  font-weight: 600;
}
.bar {
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  height: 9.25rem;
  width: min(2.45rem, 66%);
  margin: 0 auto 0.55rem;
  border-bottom: 2px solid var(--border);
}
.bar > span {
  border-radius: 0.4rem 0.4rem 0 0;
}
.bar > .paid {
  background: linear-gradient(#499dff, #086ce6);
}
.bar > .unpaid + .paid {
  border-radius: 0;
}
.breakdown {
  background: var(--surface-secondary);
  border-radius: 1rem;
  padding: 1rem 1.2rem;
}
.breakdown dl {
  margin-top: 0.8rem;
}
table {
  width: 100%;
  margin-top: 1.1rem;
  border-collapse: collapse;
  font-variant-numeric: tabular-nums;
}
td,
th {
  text-align: right;
  padding: 0.86rem 0.6rem;
  border-bottom: 1px solid var(--hairline);
  overflow-wrap: anywhere;
}
td {
  font-size: 0.9rem;
}
tr th:first-child {
  text-align: left;
}
.chosen {
  background: var(--accent-soft);
}
@media (max-width: 720px) {
  .report-filters .el-select,
  .report-filters :deep(.el-date-editor.el-input) {
    flex: 1;
    width: 0;
  }
  .report-filters .hint {
    flex-basis: 100%;
  }
  .bars button {
    border-radius: 0.5rem;
  }
  .bars small span {
    display: none;
  }
  .bar {
    height: 7rem;
    width: 78%;
  }
  .breakdown {
    padding: 0.85rem;
  }
  dl {
    gap: 0.7rem;
  }
  dl:not(.totals) {
    font-size: 0.88rem;
  }
  .totals {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .totals div:first-child {
    grid-column: span 2;
  }
  .totals div:first-child dd {
    font-size: 1.55rem;
  }
  th:last-child,
  td:last-child {
    display: none;
  }
  table {
    table-layout: fixed;
  }
  th,
  td {
    padding: 0.78rem 0.15rem;
    font-size: clamp(0.7rem, 2.9vw, 0.83rem);
  }
  th:first-child {
    width: 20%;
  }
}
@media (max-width: 420px) {
  .breakdown dl {
    grid-template-columns: minmax(0, 1fr);
  }
  .breakdown dl div {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .breakdown dd {
    margin: 0;
  }
}
</style>

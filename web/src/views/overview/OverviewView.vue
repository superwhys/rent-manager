<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { getHomeSummary } from '@/api/home'
import type { HomeSummary } from '@/types/home'
import { useUnits } from '@/stores/units'
import AppIcon from '@/components/common/AppIcon.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import TaskListDialog from '@/components/reports/TaskListDialog.vue'
import { groupedTasks, taskRoute } from '@/utils/tasks'
import IncomeChart from '@/components/reports/IncomeChart.vue'
import OccupancyPanel from '@/components/reports/OccupancyPanel.vue'
import { errorMessage, formatMoney } from '@/utils/format'

const data = shallowRef<HomeSummary>()
const loading = shallowRef(true)
const error = shallowRef('')
const { units, loadUnits, can, loadAccess, selectedUnit } = useUnits()
const today = new Date().toLocaleDateString('zh-CN', {
  year: 'numeric',
  month: 'long',
  day: 'numeric',
  weekday: 'long',
  timeZone: 'Asia/Shanghai',
})
const period = computed(() => data.value?.report.months.slice(-1)[0])
const shortcuts = computed(() => {
  const options = [
    { to: '/properties?new=1', label: '添加房源', icon: 'building', permission: '' },
    { to: '/rooms?new=1', label: '新增房间', icon: 'door', permission: 'room.manage' },
    { to: '/tenants?new=1', label: '登记入住', icon: 'person', permission: 'tenant.manage' },
    { to: '/utilities', label: '录入读数', icon: 'meter', permission: 'meter_reading.manage' },
    {
      to: '/bills?generate=1',
      label: '生成账单',
      icon: 'receipt',
      permission: 'rent_bill.manage',
    },
  ]
  return options.flatMap((item) => {
    if (!item.permission) return [item]
    const unit = [selectedUnit.value, ...units.value].find(
      (u) =>
        u &&
        can(item.permission, u) &&
        can(item.permission.replace('.manage', '.view'), u) &&
        (item.permission !== 'tenant.manage' || can('room.view', u)),
    )
    if (!unit) return []
    return [{ ...item, to: item.to + (item.to.includes('?') ? '&' : '?') + 'unit_id=' + unit.id }]
  })
})
const tasks = computed(() => {
  if (!data.value) return []
  return groupedTasks(data.value.tasks.rows).map(({ first: row, rows }, index) => ({
    key: row.tenant_id + '-' + index,
    name: row.unit_name + ' · ' + (row.room_no || '房间 #' + row.room_id),
    icon:
      row.kind === 'expiry'
        ? 'users'
        : row.kind === 'read'
          ? 'meter'
          : row.kind === 'issue'
            ? 'receipt'
            : 'wallet',
    tone: row.kind === 'collect' ? 'orange' : row.kind === 'read' ? 'blue' : 'green',
    text: `${row.date} · ${row.description}${row.amount == null ? '' : ' · ' + formatMoney(row.amount)}${rows.length > 1 ? ' · 另有 ' + (rows.length - 1) + ' 项' : ''}`,
    to: taskRoute(row),
  }))
})
const taskKind = shallowRef<string>()
function unitRoute(unit: (typeof units.value)[number]) {
  const path = can('room.view', unit)
    ? '/rooms'
    : can('meter_reading.view', unit)
      ? '/utilities'
      : can('rent_bill.view', unit)
        ? '/bills'
        : can('tenant.view', unit)
          ? '/tenants'
          : '/properties'
  return { path, query: { unit_id: unit.id } }
}

async function load(refresh = false) {
  loading.value = true
  error.value = ''
  if (refresh) {
    void loadUnits()
    void loadAccess()
  }
  try {
    data.value = await getHomeSummary()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    loading.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <PageHeader title="经营概览" :description="today">
    <template #actions>
      <button
        class="icon-button refresh"
        :disabled="loading"
        aria-label="刷新经营概览"
        @click="load(true)"
      >
        <AppIcon name="refresh" :size="18" />
      </button>
      <el-dropdown trigger="click" placement="bottom-end">
        <button class="btn btn-primary"><AppIcon name="plus" :size="18" />新建</button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item v-for="item in shortcuts" :key="item.to">
              <RouterLink :to="item.to" class="shortcut"
                ><AppIcon :name="item.icon" :size="18" />{{ item.label }}</RouterLink
              >
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </template>
  </PageHeader>
  <AsyncState
    :loading="loading"
    :error="error"
    :has-content="!!data"
    loading-layout="dashboard"
    @retry="load(true)"
  >
    <section
      v-if="data && !data.building_room_summary.building_count"
      class="panel getting-started"
    >
      <div class="intro-image" />
      <div class="intro-copy stack">
        <h2>添加第一处房源</h2>
        <p class="muted">先录入楼栋和房间，再登记租约。按押付约定预收房租，水电每月结算。</p>
        <div class="toolbar">
          <RouterLink class="btn btn-primary" to="/properties?new=1"
            ><AppIcon name="plus" />添加房源</RouterLink
          >
          <RouterLink class="btn" to="/settings">查看协作账号 ID</RouterLink>
        </div>
      </div>
    </section>
    <div v-else-if="data" class="overview-grid">
      <div v-if="data.tasks" class="daily">
        <button class="panel" @click="taskKind = 'today'">
          <span>今日应办</span><b>{{ data.tasks.today_count }} 户</b
          ><small v-if="data.tasks.reading_units">今日 {{ data.tasks.today_missing }} 项待抄</small
          ><small v-else>查看今天的安排</small>
        </button>
        <button v-if="data.report.unit_count" class="panel" @click="taskKind = 'unissued'">
          <span>应出未出</span><b>{{ data.tasks.unissued }} 户</b><small>查看缺项与账期</small>
        </button>
        <button v-if="data.report.unit_count" class="panel" @click="taskKind = 'collect'">
          <span>全部待收</span
          ><b class="amount outstanding">{{ formatMoney(data.tasks.outstanding) }}</b
          ><small
            >{{ data.tasks.outstanding_leases }} 户 {{ data.tasks.outstanding_count }} 笔 ·
            含往月欠款</small
          >
        </button>
        <button v-if="data.report.deposit_units" class="panel" @click="taskKind = 'checkout'">
          <span>保管押金</span><b class="amount">{{ formatMoney(data.tasks.deposits) }}</b
          ><small
            >退租未结 {{ data.tasks.pending_count }} 户 · 待退
            {{ formatMoney(data.tasks.pending_refund) }}</small
          >
        </button>
      </div>
      <section v-if="period && data.report.unit_count" class="panel income">
        <div class="between">
          <h2>本月净到账</h2>
          <RouterLink class="text-link" to="/reports"
            >经营报表 <AppIcon name="chevron-right" :size="15"
          /></RouterLink>
        </div>
        <div class="income-value amount">
          <span>¥</span>{{ data.income_amount }}<small>{{ data.income_decimal }}</small>
        </div>
        <div class="between income-comparison">
          <span
            >较上月
            <b :class="{ down: data.monthly_growth.startsWith('-') }">{{
              data.monthly_growth
            }}</b></span
          >
          <span
            >本期待收 <strong>{{ formatMoney(period.unpaid) }}</strong></span
          >
        </div>
        <p v-if="period" class="hint">
          实收 {{ formatMoney(period.income) }} · 退款 {{ formatMoney(period.refunded) }}
        </p>
        <IncomeChart :months="data.report.months.slice(-6)" />
      </section>
      <OccupancyPanel
        v-if="data.room_unit_count"
        :counts="data.building_room_summary"
        :visible="data.room_unit_count"
      />
      <section class="panel tasks">
        <div class="section-heading">
          <h2>
            待办事项
            <span v-if="tasks.length" class="badge">{{ data.tasks.total }}</span>
          </h2>
          <button class="text-link" @click="taskKind = ''">
            查看全部<template v-if="data.tasks.total > data.tasks.rows.length">
              · 另有 {{ data.tasks.total - data.tasks.rows.length }} 条</template
            >
          </button>
        </div>
        <button
          v-if="data.lease_alerts.length"
          class="text-link expiry-link"
          @click="taskKind = 'expiry'"
        >
          {{ data.lease_alerts.reduce((n, r) => n + r.count, 0) }} 份租约已到期或将在 30 天内到期
        </button>
        <el-scrollbar v-if="tasks.length" max-height="21rem" :tabindex="0" aria-label="待办事项">
          <RouterLink
            v-for="task in tasks"
            :key="task.key"
            :to="task.to"
            class="overview-row pressable"
          >
            <span class="symbol" :class="'tone-' + task.tone"><AppIcon :name="task.icon" /></span>
            <span class="row-copy"
              ><strong>{{ task.name }}</strong
              ><small>{{ task.text }}</small></span
            >
            <AppIcon class="muted" name="chevron-right" :size="16" />
          </RouterLink>
        </el-scrollbar>
        <div v-else class="clear-state">
          <span class="symbol tone-green"><AppIcon name="check" :size="25" /></span>
          <strong>当前没有待办</strong>
          <span class="hint">未完成的抄表、出账、收款和到期租约会显示在这里。</span>
        </div>
      </section>
      <section class="panel">
        <div class="section-heading">
          <h2>我的房源</h2>
          <RouterLink class="text-link" to="/properties"
            >查看全部 <AppIcon name="chevron-right" :size="15"
          /></RouterLink>
        </div>
        <el-scrollbar max-height="21rem" :tabindex="0" aria-label="我的房源">
          <RouterLink
            v-for="(unit, i) in units"
            :key="unit.id"
            :to="unitRoute(unit)"
            class="overview-row pressable"
          >
            <span class="symbol" :class="['tone-blue', 'tone-purple', 'tone-green'][i % 3]"
              ><AppIcon name="building"
            /></span>
            <span class="row-copy"
              ><strong>{{ unit.name }}</strong>
              <small v-if="unit.room_count !== undefined"
                >已租 {{ unit.rented_count }} / {{ unit.room_count }} 间</small
              >
              <small v-else>受托房源</small>
            </span>
            <span v-if="unit.current_month_received_amount !== undefined" class="unit-income">
              <strong class="amount">{{ formatMoney(unit.current_month_received_amount) }}</strong
              ><small>本月净到账</small>
            </span>
            <AppIcon v-else name="chevron-right" :size="16" />
          </RouterLink>
        </el-scrollbar>
      </section>
    </div>
  </AsyncState>
  <TaskListDialog
    v-if="taskKind !== undefined"
    :initial-kind="taskKind"
    @close="taskKind = undefined"
  />
</template>

<style scoped>
.daily {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr));
  grid-column: 1/-1;
  gap: 1rem;
}
.daily button {
  display: grid;
  gap: 0.5rem;
  text-align: left;
  min-width: 0;
  padding: 1.15rem;
  transition: background 0.2s;
}
.daily button:hover {
  background: var(--accent-soft);
}
.daily b {
  font-size: clamp(1.1rem, 1.65vw, 1.38rem);
  overflow-wrap: anywhere;
}
.daily span,
.daily small {
  color: var(--text-secondary);
  font-size: 0.82rem;
}
.daily .outstanding {
  color: var(--orange);
}
@media (max-width: 640px) {
  .daily {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.75rem;
  }
  .daily button {
    padding: 0.92rem;
  }
}

.refresh {
  background: var(--surface);
  box-shadow: var(--shadow);
}
.shortcut {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  min-width: 8rem;
  min-height: 2rem;
}
.shortcut svg {
  color: var(--accent);
}
.overview-grid {
  display: grid;
  gap: 1.35rem;
  grid-template-columns: minmax(0, 1.35fr) minmax(21rem, 1fr);
}
.income {
  background: linear-gradient(
    155deg,
    color-mix(in srgb, var(--accent-soft) 42%, var(--surface)),
    var(--surface) 68%
  );
}
.income-value {
  font-size: clamp(2.15rem, 3.2vw, 3rem);
  font-weight: 670;
  letter-spacing: -0.04em;
  line-height: 1.15;
  margin: 1rem 0 0.55rem;
  overflow-wrap: anywhere;
}
.income-value span {
  font-size: 0.68em;
  margin-right: 0.2em;
}
.income-value small {
  font-size: 0.68em;
  letter-spacing: -0.015em;
}
.income-comparison {
  font-size: 0.84rem;
  color: var(--text-secondary);
  gap: 0.45rem;
}
.income-comparison b,
.income-comparison strong {
  margin-left: 0.2rem;
  color: var(--text-primary);
  font-weight: 560;
}
.income-comparison b {
  color: var(--green);
}
.income-comparison .down {
  color: var(--orange);
}
.section-heading {
  margin-bottom: 0.6rem;
}
.tasks h2 {
  display: flex;
  gap: 0.65rem;
  align-items: center;
}
.expiry-link {
  margin-bottom: 0.75rem;
}
.tasks .badge {
  font-size: 0.81rem;
  padding: 0.1rem 0.5rem;
  min-width: 1.55rem;
}
.overview-row {
  display: flex;
  align-items: center;
  gap: 0.92rem;
  padding: 1rem 0.65rem 1rem 0.15rem;
}
.overview-row + .overview-row {
  border-top: 1px solid var(--hairline);
}
.overview-row:hover strong {
  color: var(--accent);
}
.row-copy,
.unit-income {
  display: grid;
  gap: 0.22rem;
  overflow-wrap: anywhere;
}
.row-copy {
  flex: 1;
  min-width: 0;
}
.overview-row strong {
  font-size: 0.94rem;
  font-weight: 560;
}
.overview-row small {
  color: var(--text-secondary);
  font-size: 0.8rem;
}
.unit-income {
  text-align: right;
  max-width: 45%;
}
.clear-state {
  min-height: 10rem;
  display: flex;
  justify-content: center;
  align-items: center;
  flex-direction: column;
  gap: 0.65rem;
  text-align: center;
}
.getting-started {
  display: grid;
  grid-template-columns: 42% minmax(0, 1fr);
  padding: 0;
  overflow: clip;
}
.intro-copy {
  padding: clamp(1.5rem, 5vw, 5rem);
  align-content: center;
}
.intro-copy h2 {
  font-size: 1.55rem;
}
.intro-copy .toolbar {
  margin: 0;
}
.intro-image {
  min-height: 18rem;
  background: url('@/assets/coast.webp') 20% center / cover;
}
@media (max-width: 1220px) {
  .overview-grid {
    gap: 1rem;
    grid-template-columns: minmax(0, 1.2fr) minmax(19rem, 1fr);
  }
}
@media (max-width: 849px) {
  .overview-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .overview-row {
    gap: 0.7rem;
  }
  .getting-started {
    grid-template-columns: minmax(0, 1fr);
  }
  .intro-image {
    min-height: 13rem;
  }
}
@media (max-width: 520px) {
  .overview-grid {
    gap: 0.95rem;
  }
  .overview-row {
    padding-block: 0.85rem;
  }
  .overview-row .symbol {
    width: 2.4rem;
    height: 2.4rem;
  }
  .income-comparison {
    font-size: 0.8rem;
  }
}
</style>

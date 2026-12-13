<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { formatMoney, monthLabel } from '@/utils/format'
import type { MonthlyTotals } from '@/types/home'

const props = defineProps<{ months: MonthlyTotals[] }>()
const highlighted = shallowRef<number>()
const maximum = computed(() => Math.max(1, ...props.months.map((m) => m.net_income)))
const minimum = computed(() => Math.min(0, ...props.months.map((m) => m.net_income)))
const points = computed(() =>
  props.months.map((month, index) => ({
    x: (100 * index) / Math.max(1, props.months.length - 1),
    y: 96 - ((month.net_income - minimum.value) / (maximum.value - minimum.value)) * 85,
    month,
  })),
)
// 水平控制点让相邻月份平滑衔接，不超过实际数据的峰值。
const line = computed(() =>
  points.value
    .map(({ x, y }, i, list) => {
      const previous = list[i - 1]
      if (!previous) return `M ${x} ${y}`
      const middle = (previous.x + x) / 2
      return `C ${middle} ${previous.y}, ${middle} ${y}, ${x} ${y}`
    })
    .join(' '),
)
</script>

<template>
  <figure class="chart" aria-label="月度净到账趋势" @pointerleave="highlighted = undefined">
    <div class="plot">
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
        <defs>
          <linearGradient id="income-fill" x1="0" x2="0" y1="0" y2="1">
            <stop offset="0%" stop-color="currentColor" stop-opacity=".22" />
            <stop offset="100%" stop-color="currentColor" stop-opacity=".015" />
          </linearGradient>
        </defs>
        <path
          v-for="y in [11, 54, 96]"
          :key="y"
          :d="`M0 ${y} H100`"
          vector-effect="non-scaling-stroke"
          stroke="var(--hairline)"
          stroke-dasharray="4 4"
        />
        <path :d="line + ' L100 100 H0 Z'" fill="url(#income-fill)" />
        <path
          :d="line"
          fill="none"
          stroke="currentColor"
          stroke-width="3"
          stroke-linecap="round"
          vector-effect="non-scaling-stroke"
        />
      </svg>
      <button
        v-for="({ month, x, y }, index) in points"
        :key="month.period_month"
        class="point"
        :style="{ left: x + '%', width: 'min(2.5rem,' + 100 / points.length + '%)' }"
        :aria-label="`${month.period_month} 净到账 ${formatMoney(month.net_income)}`"
        :aria-pressed="index === highlighted"
        @pointerenter="highlighted = index"
        @focus="highlighted = index"
        @click="highlighted = index"
        @blur="highlighted = undefined"
      >
        <i :style="{ top: y + '%' }" />
        <span v-if="index === highlighted" class="tooltip" :style="{ bottom: 108 - y + '%' }">{{
          formatMoney(month.net_income)
        }}</span>
        <span class="label">{{ monthLabel(month.period_month) }}</span>
      </button>
    </div>
  </figure>
</template>

<style scoped>
.chart {
  padding: 1.7rem 1.25rem 1.85rem;
  overflow: clip;
}
.plot {
  position: relative;
  height: 6.5rem;
  color: var(--accent);
}
.plot svg {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}
.point {
  position: absolute;
  top: 0;
  bottom: -1.6rem;
  transform: translateX(-50%);
  height: 100%;
}
.point:not(:disabled):active {
  transform: translateX(-50%);
}
.point i {
  display: block;
  position: absolute;
  left: 50%;
  width: 0.56rem;
  height: 0.56rem;
  transform: translate(-50%, -50%);
  border-radius: 50%;
  background: var(--surface);
  border: 2px solid currentColor;
  transition: box-shadow 0.18s;
}
.point:last-child i,
.point[aria-pressed='true'] i {
  background: currentColor;
  box-shadow: 0 0 0 0.31rem var(--el-color-primary-light-8);
}
.label {
  position: absolute;
  bottom: -1.75rem;
  left: 50%;
  transform: translateX(-50%);
  font-size: 0.78rem;
  color: var(--text-secondary);
  white-space: nowrap;
}
.point:last-child .label {
  color: var(--accent);
  font-weight: 620;
}
.tooltip {
  position: absolute;
  z-index: 1;
  padding: 0.15rem 0.45rem;
  border-radius: 0.42rem;
  font-size: 0.76rem;
  white-space: nowrap;
  left: 50%;
  transform: translateX(-50%);
  color: var(--surface);
  background: var(--text-primary);
}
.point:first-of-type .tooltip {
  transform: translateX(-12%);
}
.point:last-of-type .tooltip {
  transform: translateX(-88%);
}
</style>

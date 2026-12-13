<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import type { Report } from '@/types/home'
import { formatMoney } from '@/utils/format'
import { cashEntries } from '@/utils/reports'
import { channels } from '@/utils/billing'
const props = defineProps<{ report: Report }>()
const period = defineModel<string>('period', { required: true })
const channel = defineModel<string>('channel', { required: true })
const operator = defineModel<string>('operator', { required: true })
const actors = computed(() => Array.from(new Set(props.report.cash?.map((r) => r.actor_id))))
const entries = computed(() =>
  cashEntries(props.report.cash ?? [], period.value, channel.value, operator.value),
)
const amounts = computed(() =>
  entries.value.reduce(
    (a, r) => ({
      income: a.income + Math.max(r.income, 0),
      refunds: a.refunds + Math.max(-r.income, 0),
      net: a.net + r.income,
      deposits: a.deposits + Math.max(r.deposit, 0),
      returns: a.returns + Math.max(-r.deposit, 0),
      total: a.total + r.income + r.deposit,
    }),
    { income: 0, refunds: 0, net: 0, deposits: 0, returns: 0, total: 0 },
  ),
)
const page = shallowRef(0)
const rows = computed(() => entries.value.slice(page.value * 25, page.value * 25 + 25))
watch([period, channel, operator], () => {
  page.value = 0
})
</script>
<template>
  <section class="panel stack">
    <div class="section-heading">
      <h2>到账流水</h2>
      <span class="hint">按实际发生时间，冲正已抵消</span>
    </div>
    <div class="grid">
      <label class="field"
        ><span>到账月份</span
        ><select v-model="period">
          <option value="">全部 12 个月</option>
          <option v-for="m in [...report.months].reverse()" :key="m.period_month">
            {{ m.period_month }}
          </option>
        </select></label
      >
      <label class="field"
        ><span>渠道</span
        ><select v-model="channel">
          <option value="">全部渠道</option>
          <option v-for="(text, id) in channels" :key="id" :value="id">{{ text }}</option>
        </select></label
      >
      <label class="field"
        ><span>登记人</span
        ><select v-model="operator">
          <option value="">全部账号</option>
          <option v-for="id in actors" :key="id" :value="id">{{ id.slice(0, 10) }}</option>
        </select></label
      >
    </div>
    <div class="grid totals">
      <div>
        经营收款<b>{{ formatMoney(amounts.income) }}</b>
      </div>
      <div>
        经营退款<b>{{ formatMoney(amounts.refunds) }}</b>
      </div>
      <div>
        经营净到账<b>{{ formatMoney(amounts.net) }}</b>
      </div>
      <template v-if="report.deposit_units">
        <div>
          收押<b>{{ formatMoney(amounts.deposits) }}</b>
        </div>
        <div>
          退押<b>{{ formatMoney(amounts.returns) }}</b>
        </div>
        <div>
          含可见押金净变动<b>{{ formatMoney(amounts.total) }}</b>
        </div>
      </template>
    </div>
    <p class="hint">
      共 {{ entries.length }} 笔。押金只统计同时具有租约查看权限的房源。转抵和扣款不产生新到账。
    </p>
    <article v-for="r in rows" :key="r.id" class="between">
      <RouterLink
        class="label"
        :to="{
          path: '/bills',
          query: {
            unit_id: r.unit_id,
            room_id: r.room_id,
            tenant_id: r.tenant_id,
            all: '1',
            account: '1',
          },
        }"
      >
        <b>{{ r.unit_name }} · {{ r.room_no || '#' + r.room_id }}</b>
        <small
          >{{ r.date.slice(0, 16).replace('T', ' ') }} · {{ channels[r.channel] }} · #{{
            r.id
          }}</small
        >
      </RouterLink>
      <div class="amount">
        <strong v-if="r.income">{{ formatMoney(r.income) }}</strong
        ><small v-if="r.deposit">押金 {{ formatMoney(r.deposit) }}</small>
      </div>
    </article>
    <div class="dialog-actions" v-if="entries.length > 25">
      <button class="btn" :disabled="page === 0" @click="page--">上一页</button>
      <button class="btn" :disabled="(page + 1) * 25 >= entries.length" @click="page++">
        下一页
      </button>
    </div>
  </section>
</template>
<style scoped>
.grid {
  display: grid;
  gap: 1rem;
  grid-template-columns: repeat(auto-fit, minmax(min(10rem, 100%), 1fr));
}
.totals {
  background: var(--surface-secondary);
  border-radius: 1rem;
  padding: 1rem;
}
.totals div,
small {
  color: var(--text-secondary);
  font-size: 0.82rem;
  overflow-wrap: anywhere;
}
.totals b {
  display: block;
  color: var(--text-primary);
  font-size: 1.12rem;
  margin-top: 0.25rem;
}
article {
  border-bottom: 1px solid var(--hairline);
  padding-bottom: 1rem;
}
.label,
.amount {
  display: grid;
  gap: 0.35rem;
  overflow-wrap: anywhere;
  font-size: 0.9rem;
}
.label:hover {
  color: var(--accent);
}
.amount {
  text-align: right;
  margin-left: auto;
}
</style>

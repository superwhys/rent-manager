<script setup lang="ts">
import type { BillItem } from '@/types/bills'
import { currentLine as latest } from '@/utils/billing'
import { formatMoney } from '@/utils/format'

defineProps<{ items: BillItem[]; cancelled?: boolean }>()
</script>
<template>
  <section class="items" aria-label="费用期间与结算">
    <h3>费用明细</h3>
    <article v-for="row in items" :key="row.id">
      <div class="between">
        <strong>{{ latest(row).label }} {{ row.waived ? ' · 已免收' : '' }}</strong>
        <strong>{{ formatMoney(row.amount) }}</strong>
      </div>
      <div class="between">
        <span>{{ latest(row).start_date }} 至 {{ latest(row).end_date }}</span>
        <span v-if="!cancelled && row.settled">已结 {{ formatMoney(row.settled) }}</span>
        <span v-if="!cancelled && row.amount > row.settled"
          >待收 {{ formatMoney(row.amount - row.settled) }}</span
        >
      </div>
      <template v-for="r in latest(row).rates" :key="r.from">
        <small v-if="r.days !== r.full_days"
          >{{ r.from }} 至 {{ r.to }} · {{ formatMoney(r.monthly) }} × {{ r.days }} /
          {{ r.full_days }} 天 = {{ formatMoney(r.amount) }}</small
        >
      </template>
      <template v-if="latest(row).reading">
        <small v-for="part in latest(row).reading?.segments" :key="part.from"
          >{{ part.previous_reading }} → {{ part.current_reading }} · {{ part.usage_amount }}
          {{ latest(row).reading?.meter_item.unit }} × ¥{{ part.unit_price / 100 }} =
          {{ formatMoney(part.amount) }}</small
        >
        <small v-if="!latest(row).reading?.segments?.length"
          >{{ latest(row).reading?.usage_amount }} {{ latest(row).reading?.meter_item.unit }} × ¥{{
            (latest(row).reading?.meter_item.unit_price ?? 0) / 100
          }}</small
        >
      </template>
      <small v-if="row.adjustments.length"
        >原金额 {{ formatMoney(row.original.amount) }} · 已调整
        {{ row.adjustments.length }} 次</small
      >
    </article>
  </section>
</template>
<style scoped>
.items {
  margin-top: 1.4rem;
  border-top: 1px solid var(--hairline);
  padding-top: 1.2rem;
}
.items h3 {
  font-size: 1rem;
  margin: 0;
}
.items article {
  display: grid;
  gap: 0.35rem;
  padding: 0.8rem 0;
  overflow-wrap: anywhere;
}
.items article + article {
  border-top: 1px solid var(--hairline);
}
.items span,
.items small {
  font-size: 0.8rem;
  color: var(--text-secondary);
}
</style>

<script setup lang="ts">
import type { BillChange, BillLine } from '@/types/bills'
import { formatMoney } from '@/utils/format'
defineProps<{ changes: BillChange[]; extra?: BillLine[] }>()
</script>
<template>
  <div class="changes">
    <div v-for="item in changes" :key="item.item_id">
      <strong>账单 #{{ item.bill_id }} · {{ item.before.label }}</strong>
      <span>{{ item.before.start_date }} 至 {{ item.before.end_date }}</span>
      <span v-if="item.after.reading"
        >用量 {{ item.before.reading?.usage_amount }} → {{ item.after.reading.usage_amount }}
        {{ item.after.reading.meter_item.unit }}</span
      >
      <span
        >{{ formatMoney(item.before.amount) }} → {{ formatMoney(item.after.amount) }} ·
        <template v-if="item.delta"
          >{{ item.delta > 0 ? '补收' : '减收' }} {{ formatMoney(Math.abs(item.delta)) }}</template
        ><template v-else>仅变更计费依据</template></span
      >
    </div>
    <div v-for="item in extra" :key="item.source_key">
      <strong>新增{{ item.label }} {{ formatMoney(item.amount) }}</strong
      ><span>{{ item.start_date }} 至 {{ item.end_date }}</span>
    </div>
  </div>
</template>
<style scoped>
.changes {
  display: grid;
  gap: 0.65rem;
}
.changes div {
  display: grid;
  gap: 0.25rem;
  padding: 0.85rem 1rem;
  background: var(--surface-secondary);
  border-radius: 0.9rem;
  font-size: 0.9rem;
  overflow-wrap: anywhere;
}
.changes span {
  font-size: 0.82rem;
  color: var(--text-secondary);
}
</style>

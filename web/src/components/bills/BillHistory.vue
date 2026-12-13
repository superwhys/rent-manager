<script setup lang="ts">
import type { RentBillDetail } from '@/types/bills'
import { formatMoney, formatDate } from '@/utils/format'
import { paymentTypes, channels } from '@/utils/billing'
defineProps<{ bill: RentBillDetail }>()
</script>

<template>
  <section
    v-if="
      bill.history?.length ||
      bill.follow_ups?.length ||
      bill.items?.some((row) => row.adjustments.length) ||
      bill.replaces_id ||
      bill.remark
    "
    class="stack entries"
  >
    <h3>内部记录</h3>
    <p class="hint">以下内容不会出现在账单图片中。</p>
    <p v-if="bill.replaces_id">重开自账单 #{{ bill.replaces_id }}</p>
    <p v-if="bill.remark">{{ bill.remark }}</p>
    <div v-for="record in bill.history" :key="record.id">
      <div class="between">
        <b>流水 #{{ record.id }} · {{ paymentTypes[record.kind] }}</b
        ><b>{{ formatMoney(record.amount) }}</b>
      </div>
      <small
        >{{ formatDate(record.occurred_at) }} · {{ channels[record.channel] || '内部结算' }}</small
      >
    </div>
    <template v-for="item in bill.items" :key="item.id">
      <div v-for="(change, i) in item.adjustments" :key="i">
        <div class="between">
          <b>{{ item.original.label }} · 调整</b><b>{{ formatMoney(change.delta) }}</b>
        </div>
        <small>{{ formatDate(change.at) }} · {{ change.reason }}</small>
      </div>
    </template>
    <div v-for="(follow, i) in bill.follow_ups" :key="i">
      <b>{{ formatDate(follow.at) }} · 催租跟进</b>
      <p>{{ follow.note }}</p>
      <small v-if="follow.date">下次跟进 {{ follow.date }}</small>
    </div>
  </section>
</template>
<style scoped>
.entries {
  border-top: 1px solid var(--hairline);
  padding-top: 1.25rem;
  margin: 0 1rem;
  font-size: 0.88rem;
  overflow-wrap: anywhere;
}
.entries h3 {
  font-size: 1rem;
}
.entries small {
  color: var(--text-secondary);
}
</style>

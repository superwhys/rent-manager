<script setup lang="ts">
import type { MonthlyTotals } from '@/types/home'
import { formatMoney } from '@/utils/format'

defineProps<{ month: MonthlyTotals; showDeposit: boolean }>()
</script>

<template>
  <section class="panel stack">
    <div class="section-heading">
      <h2>{{ month.period_month }} 实际到账</h2>
      <span class="hint">按确认收款和退款的时间统计，押金单列</span>
    </div>
    <dl class="cash-totals">
      <div>
        <dt>经营实收</dt>
        <dd>{{ formatMoney(month.income) }}</dd>
      </div>
      <div>
        <dt>经营退款</dt>
        <dd>{{ formatMoney(month.refunded) }}</dd>
      </div>
      <div>
        <dt>经营净到账</dt>
        <dd>{{ formatMoney(month.net_income) }}</dd>
      </div>
      <template v-if="showDeposit">
        <div>
          <dt>收押金</dt>
          <dd>{{ formatMoney(month.deposit_in) }}</dd>
        </div>
        <div>
          <dt>退押金</dt>
          <dd>{{ formatMoney(month.deposit_out) }}</dd>
        </div>
        <div>
          <dt>押金收退净额</dt>
          <dd>{{ formatMoney(month.deposit_in - month.deposit_out) }}</dd>
        </div>
      </template>
    </dl>
  </section>
</template>

<style scoped>
.cash-totals {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}
dt {
  color: var(--text-secondary);
  font-size: 0.82rem;
}
dd {
  font-weight: 570;
  margin-top: 0.3rem;
  overflow-wrap: anywhere;
}
@media (max-width: 520px) {
  .cash-totals {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>

<script setup lang="ts">
import type { RentBill } from '@/types/bills'
import { billStatus } from '@/utils/billing'
import { formatMoney } from '@/utils/format'

defineProps<{
  bills: RentBill[]
  pendingReview: Set<number>
  roomNames: Map<number, string>
  disabled: boolean
  collect: boolean
}>()

defineEmits<{
  paid: [bill: RentBill]
  detail: [bill: RentBill]
}>()
</script>

<template>
  <div class="bill-list">
    <div class="bill-heading" aria-hidden="true">
      <span>房间 / 账期</span>
      <span>租金</span>
      <span>水电费</span>
      <span>固定费用</span>
      <span>合计</span>
      <span>状态</span>
      <span class="align-end">操作</span>
    </div>
    <article v-for="bill in bills" :key="bill.id" class="bill-row">
      <div class="bill-room">
        <button class="bill-detail" type="button" @click="$emit('detail', bill)">
          {{ bill.room_no ?? roomNames.get(bill.room_id) ?? `房间 #${bill.room_id}` }}
        </button>
        <small class="muted">{{ bill.scheduled_date }}</small>
      </div>
      <div class="fee"><span>租金</span>{{ formatMoney(bill.base_rent) }}</div>
      <div class="fee"><span>水电费</span>{{ formatMoney(bill.meter_fee) }}</div>
      <div class="fee"><span>固定费用</span>{{ formatMoney(bill.fixed_fee) }}</div>
      <div class="bill-amount">
        <strong>{{ formatMoney(bill.total_amount) }}</strong>
        <template v-if="bill.balance && bill.settled_amount">
          <small class="muted">已结 {{ formatMoney(bill.settled_amount) }}</small>
          <small>剩余 {{ formatMoney(bill.balance) }}</small>
        </template>
        <small v-if="bill.credit">待退 {{ formatMoney(bill.credit) }}</small>
      </div>
      <span
        v-if="bill.status !== 'CANCELLED' && pendingReview.has(bill.tenant_id)"
        class="bill-status unpaid"
      >
        待核对
      </span>
      <span v-else class="bill-status" :class="bill.credit ? 'unpaid' : bill.status.toLowerCase()">
        {{ billStatus(bill) }}
      </span>
      <div class="bill-actions">
        <el-button
          v-if="
            collect &&
            bill.status === 'UNPAID' &&
            bill.balance > 0 &&
            !pendingReview.has(bill.tenant_id)
          "
          :disabled="disabled"
          size="small"
          type="primary"
          plain
          @click="$emit('paid', bill)"
          >收款</el-button
        >
        <el-button size="small" text @click="$emit('detail', bill)">详情</el-button>
      </div>
    </article>
  </div>
</template>

<style scoped>
.bill-heading,
.bill-row {
  display: grid;
  grid-template-columns:
    minmax(7rem, 1.15fr) repeat(3, minmax(0, 1fr)) minmax(0, 1.35fr)
    5rem 7.25rem;
  align-items: center;
  gap: 0.75rem;
}
.bill-heading {
  padding: 0.8rem 1.35rem;
  background: var(--surface-subtle);
  color: var(--text-secondary);
  font-size: 0.8rem;
  font-weight: 530;
}
.bill-row {
  padding: 1.12rem 1.35rem;
  border-top: 1px solid var(--hairline);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.bill-room,
.fee {
  display: grid;
  min-width: 0;
  gap: 0.2rem;
  font-size: 0.86rem;
}
.fee span {
  display: none;
}
.bill-detail {
  font-size: 1.08rem;
  font-weight: 620;
  text-align: left;
  width: fit-content;
  max-width: 100%;
}
.bill-detail:hover {
  color: var(--accent);
}
.bill-amount small {
  display: block;
  margin-top: 0.25rem;
  font-size: 0.78rem;
}
.bill-status {
  width: fit-content;
  padding: 0.26rem 0.65rem;
  border-radius: 2rem;
  font-size: 0.78rem;
  white-space: nowrap;
}
.unpaid {
  color: var(--orange);
  background: var(--orange-soft);
}
.paid {
  color: var(--green);
  background: var(--green-soft);
}
.cancelled {
  color: var(--text-secondary);
  background: var(--surface-muted);
}
.bill-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.5rem;
}
.align-end {
  text-align: right;
}
@media (max-width: 1150px) {
  .bill-heading {
    display: none;
  }
  .bill-row {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.85rem 0.5rem;
    padding: 1rem;
  }
  .bill-amount {
    grid-column: 2 / 4;
    grid-row: 1;
    text-align: right;
  }
  .fee {
    grid-row: 2;
    font-size: 0.81rem;
  }
  .fee span {
    display: block;
    font-size: 0.76rem;
    color: var(--text-secondary);
  }
  .bill-actions {
    grid-column: 2 / 4;
  }
  .bill-actions :deep(.el-button) {
    min-height: 2.6rem;
  }
}
</style>

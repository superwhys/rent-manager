<script setup lang="ts">
import type { RentBill } from '@/types/bills'
import { billStatus } from '@/utils/billing'
import { formatMoney } from '@/utils/format'

defineProps<{
  bills: RentBill[]
  roomNames: Map<number, string>
  disabled: boolean
  collect: boolean
  manage: boolean
}>()

defineEmits<{
  paid: [bill: RentBill]
  account: [bill: RentBill]
  detail: [bill: RentBill]
}>()
</script>

<template>
  <div class="bill-list">
    <div class="bill-heading" aria-hidden="true">
      <span>房间 / 账期</span>
      <span>费用明细</span>
      <span>应收金额</span>
      <span>状态</span>
      <span class="align-end">操作</span>
    </div>
    <article v-for="bill in bills" :key="bill.id" class="bill-row">
      <div class="bill-room">
        <button class="bill-detail" type="button" @click="$emit('detail', bill)">
          {{ bill.room_no ?? roomNames.get(bill.room_id) ?? `房间 #${bill.room_id}` }}
        </button>
        <span class="muted">{{ bill.scheduled_date }} · #{{ bill.id }}</span>
        <small class="muted">租约 #{{ bill.tenant_id }}</small>
      </div>
      <div class="bill-breakdown">
        <span v-if="bill.base_rent">租金 {{ formatMoney(bill.base_rent) }}</span>
        <span v-if="bill.meter_fee" class="muted">水电 {{ formatMoney(bill.meter_fee) }}</span>
        <span v-if="bill.fixed_fee" class="muted">固定费用 {{ formatMoney(bill.fixed_fee) }}</span>
      </div>
      <div class="bill-amount">
        <strong>{{ formatMoney(bill.total_amount) }}</strong>
        <small v-if="bill.balance">待收 {{ formatMoney(bill.balance) }}</small>
        <small v-if="bill.credit">待退 {{ formatMoney(bill.credit) }}</small>
        <small v-if="bill.days_overdue" class="form-error">逾期 {{ bill.days_overdue }} 天</small>
        <small v-else-if="bill.balance && !bill.notified_date">待通知</small>
      </div>
      <span class="bill-status" :class="bill.status.toLowerCase()">
        {{ billStatus(bill) }}
      </span>
      <div class="bill-actions">
        <template v-if="collect && bill.status === 'UNPAID'">
          <el-button
            :disabled="disabled"
            size="small"
            type="primary"
            plain
            @click="$emit('paid', bill)"
          >
            登记收款
          </el-button>
        </template>
        <el-button :disabled="disabled" size="small" text @click="$emit('account', bill)">{{
          manage ? '管理' : '流水'
        }}</el-button>
        <el-button size="small" text @click="$emit('detail', bill)">查看详情</el-button>
      </div>
    </article>
  </div>
</template>

<style scoped>
.bill-heading,
.bill-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.16fr) minmax(0, 1fr) 4.7rem 15.8rem;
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
}
.bill-room,
.bill-breakdown {
  display: grid;
  min-width: 0;
  gap: 0.15rem;
  font-size: 0.81rem;
  overflow-wrap: anywhere;
}
.bill-detail {
  font-size: 1.08rem;
  font-weight: 620;
  text-align: left;
  width: fit-content;
  overflow-wrap: anywhere;
}
.bill-detail:hover {
  color: var(--accent);
}
.bill-amount {
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.025em;
  overflow-wrap: anywhere;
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
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0.7rem;
    padding: 1rem;
  }
  .bill-breakdown {
    grid-column: 1;
    grid-row: 2;
  }
  .bill-amount {
    grid-column: 2;
    grid-row: 1;
    text-align: right;
  }
  .bill-status {
    grid-column: 2;
    grid-row: 2;
    justify-self: end;
  }
  .bill-actions {
    grid-column: 1/-1;
  }
  .bill-actions :deep(.el-button) {
    min-height: 2.6rem;
  }
}
</style>

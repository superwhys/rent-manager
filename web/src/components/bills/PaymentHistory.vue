<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { formatMoney, formatDate } from '@/utils/format'
import { parseCents } from '@/utils/tenants'
import { channels, paymentTypes, refundable } from '@/utils/billing'
import type { Payment, Allocation, RentBillDetail } from '@/types/bills'
const props = defineProps<{
  payments: Payment[]
  bills: RentBillDetail[]
  owner: boolean
  saving: boolean
}>()
const emit = defineEmits<{
  correct: [id: number, action: 'refund' | 'reverse', reason: string, amount?: number]
}>()
const chosen = shallowRef<number>()
const action = shallowRef<'refund' | 'reverse'>('refund')
const reason = shallowRef('')
const amount = shallowRef('')
const history = computed(() => props.payments.slice().reverse())
const corrected = computed(
  () =>
    new Set(
      props.payments
        .filter((p) => p.kind === 'REVERSAL' || p.kind === 'RESTORE')
        .map((p) => p.original_id),
    ),
)
function allocationName(a: Allocation) {
  if (!a.bill_id) return '押金'
  const item = props.bills
    .find((b) => b.id === a.bill_id)
    ?.items?.find((item) => item.id === a.item_id)
  return (
    '账单 #' +
    a.bill_id +
    (item ? ' · ' + item.original.label + ' · ' + item.original.start_date : '')
  )
}
function open(id: number, kind: 'refund' | 'reverse') {
  chosen.value = id
  action.value = kind
  reason.value = ''
  amount.value = ''
}
function submit() {
  if (!chosen.value || !reason.value.trim()) return
  emit(
    'correct',
    chosen.value,
    action.value,
    reason.value.trim(),
    action.value === 'refund' ? parseCents(amount.value) : undefined,
  )
}
</script>
<template>
  <div>
    <p v-if="!history.length" class="hint">还没有收退记录。</p>
    <article v-for="p in history" :key="p.id" class="history">
      <div class="between">
        <strong
          >{{ paymentTypes[p.kind] }} · #{{ p.id }}
          {{ corrected.has(p.id) ? '已更正' : '' }}</strong
        >
        <b>{{ formatMoney(p.amount) }}</b>
      </div>
      <small
        >{{ formatDate(p.occurred_at) }} · {{ channels[p.channel] || '内部结算' }}
        <template v-if="p.original_id"> · 原流水 #{{ p.original_id }}</template></small
      >
      <small v-for="(part, index) in p.allocations" :key="index"
        >{{ allocationName(part) }} {{ formatMoney(part.amount) }}</small
      >
      <span v-if="p.reason">{{ p.reason }}</span>
      <small>登记人 {{ p.actor_id.slice(0, 8) }} · 登记于 {{ formatDate(p.created_at) }}</small>
      <div
        v-if="owner && !corrected.has(p.id) && !['REVERSAL', 'RESTORE'].includes(p.kind)"
        class="actions compact"
      >
        <button
          v-if="refundable(p, payments) > 0"
          type="button"
          class="text-link"
          @click="open(p.id, 'refund')"
        >
          实际退款
        </button>
        <button
          v-if="
            p.kind !== 'RECEIPT' ||
            !payments.some(
              (q) => q.kind === 'REFUND' && q.original_id === p.id && !corrected.has(q.id),
            )
          "
          type="button"
          class="text-link"
          @click="open(p.id, 'reverse')"
        >
          录错冲正
        </button>
      </div>
      <form v-if="chosen === p.id" class="stack" @submit.prevent="submit">
        <p class="hint">
          {{
            action === 'refund'
              ? '登记今天已退回的账款。仅退钱会重新产生待收，押金请单独退还。'
              : '冲正会撤销这笔交易的全部分配，回到原交易日期更正，不产生现金退款。'
          }}
        </p>
        <label v-if="action === 'refund'" class="field"
          ><span>退款金额（元） · 原流水未退 {{ formatMoney(refundable(p, payments)) }}</span
          ><input v-model="amount" inputmode="decimal" required
        /></label>
        <label class="field"
          ><span>处理原因</span><input v-model="reason" required maxlength="255"
        /></label>
        <div class="dialog-actions">
          <button type="button" class="btn" @click="chosen = undefined">返回</button>
          <el-button
            native-type="submit"
            type="danger"
            :loading="saving"
            :disabled="
              action === 'refund' &&
              (!parseCents(amount) || (parseCents(amount) ?? 0) > refundable(p, payments))
            "
            >确认{{ action === 'refund' ? '已退款' : '冲正' }}</el-button
          >
        </div>
      </form>
    </article>
  </div>
</template>
<style scoped>
.history {
  display: grid;
  gap: 0.45rem;
  padding: 0.95rem 0;
  font-size: 0.88rem;
  overflow-wrap: anywhere;
}
.history + .history {
  border-top: 1px solid var(--hairline);
}
.history small {
  color: var(--text-secondary);
}
.history form {
  background: var(--surface-secondary);
  padding: 1rem;
  border-radius: 1rem;
}
</style>

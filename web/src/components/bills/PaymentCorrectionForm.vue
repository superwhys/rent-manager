<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import type { Payment } from '@/types/bills'
import { allocationTotal, refundable } from '@/utils/billing'
import { formatMoney, formatDate } from '@/utils/format'
import { parseCents } from '@/utils/tenants'

const props = defineProps<{
  action: 'refund' | 'reverse'
  choices: Payment[]
  payments: Payment[]
  billId: number
  saving: boolean
}>()
const emit = defineEmits<{
  correct: [
    id: number,
    action: 'refund' | 'reverse',
    reason: string,
    amount?: number,
    billId?: number,
  ]
  cancel: []
}>()
const selected = shallowRef(props.choices[0]?.id)
const payment = computed(() => props.choices.find((p) => p.id === selected.value))
const limit = computed(() =>
  payment.value ? refundable(payment.value, props.payments, props.billId) : 0,
)
const reason = shallowRef('')
const money = shallowRef('')
const amount = computed(() => parseCents(money.value))
const refund = computed(() => props.action === 'refund')
const valid = computed(
  () =>
    !!payment.value &&
    !!reason.value.trim() &&
    (!refund.value || (!!amount.value && amount.value <= limit.value)),
)
const impact = computed(() => {
  const p = payment.value
  if (!p) return []
  return Array.from(new Set(p.allocations.map((a) => a.bill_id))).map((id) => ({
    id,
    name: id === 0 ? '押金' : id === props.billId ? '本单' : '其他账单 #' + id,
    amount: Math.abs(allocationTotal(p, id)),
  }))
})
function label(p: Payment) {
  return [
    formatDate(p.occurred_at),
    p.kind === 'REFUND' ? '退款' : '收款',
    formatMoney(p.amount),
    p.reason,
  ]
    .filter(Boolean)
    .join(' · ')
}
function submit() {
  if (props.saving || !valid.value || !payment.value) return
  emit(
    'correct',
    payment.value.id,
    props.action,
    reason.value.trim(),
    refund.value ? amount.value : undefined,
    refund.value ? props.billId : undefined,
  )
}
</script>
<template>
  <form class="stack" @submit.prevent="submit">
    <label v-if="choices.length > 1" class="field">
      <span>选择要处理的款项</span>
      <el-select
        v-model="selected"
        aria-label="选择要处理的款项"
        :disabled="saving"
        @change="money = ''"
      >
        <el-option v-for="p in choices" :key="p.id" :label="label(p)" :value="p.id" />
      </el-select>
    </label>
    <b v-else-if="payment">{{ label(payment) }}</b>
    <template v-if="refund">
      <label class="field">
        <span>本次实际退款（元）</span>
        <input v-model="money" inputmode="decimal" required />
        <small>这笔收款在本单最多可退 {{ formatMoney(limit) }}，退款可能产生新的待收。</small>
      </label>
    </template>
    <template v-else>
      <p class="form-error">
        将整笔撤销下列{{
          payment?.kind === 'REFUND' ? '退款' : '收款'
        }}记录，按原日期更正，不会实际转账。
      </p>
      <div v-for="item in impact" :key="item.id" class="between">
        <span>{{ item.name }}</span
        ><b>{{ formatMoney(item.amount) }}</b>
      </div>
    </template>
    <label class="field"
      ><span>处理原因</span><input v-model="reason" maxlength="255" required
    /></label>
    <div class="dialog-actions">
      <el-button :disabled="saving" @click="emit('cancel')">取消</el-button>
      <el-button type="danger" native-type="submit" :loading="saving" :disabled="!valid">
        {{ refund ? '确认已退款' : '确认撤销整笔记录' }}
      </el-button>
    </div>
  </form>
</template>

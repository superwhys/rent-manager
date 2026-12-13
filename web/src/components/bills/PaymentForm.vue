<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import type { MoneyInput, RentBill } from '@/types/bills'
import { receipt } from '@/utils/billing'
import { formatMoney } from '@/utils/format'
import { parseCents } from '@/utils/tenants'

const props = defineProps<{
  bill?: RentBill
  depositDue?: number
  saving: boolean
}>()
const emit = defineEmits<{ submit: [value: MoneyInput]; cancel: [] }>()
const due = computed(() => props.bill?.balance ?? props.depositDue ?? 0)
const money = shallowRef((due.value / 100).toFixed(2))
const amount = computed(() => parseCents(money.value))
const valid = computed(
  () => amount.value !== undefined && amount.value > 0 && amount.value <= due.value,
)
const reason = shallowRef('')

function submit() {
  if (props.saving || !valid.value || amount.value === undefined) return
  emit('submit', receipt(amount.value, reason.value, props.bill))
}
</script>

<template>
  <form class="stack" @submit.prevent="submit">
    <div v-if="bill" class="between">
      <strong>{{ bill.room_no || '房间 #' + bill.room_id }}</strong>
      <span class="muted">{{ bill.scheduled_date }}</span>
    </div>
    <div class="between">
      <span>{{ bill ? '本单待收' : '待补押金' }}</span>
      <strong class="amount">{{ formatMoney(due) }}</strong>
    </div>
    <label class="field">
      <span>实收金额（元）</span>
      <input v-model="money" inputmode="decimal" required :disabled="saving" />
      <small v-if="!valid" class="form-error" role="alert"
        >金额须大于 0，不超过待收金额，最多两位小数</small
      >
      <small v-else-if="amount && amount < due">收后剩余 {{ formatMoney(due - amount) }}</small>
    </label>
    <label class="field">
      <span>备注（选填）</span>
      <input v-model="reason" maxlength="255" :disabled="saving" />
    </label>
    <div class="dialog-actions">
      <el-button :disabled="saving" @click="emit('cancel')">取消</el-button>
      <el-button type="primary" :loading="saving" :disabled="!valid" native-type="submit">
        {{ bill ? '确认收款' : '确认补收押金' }}
      </el-button>
    </div>
  </form>
</template>

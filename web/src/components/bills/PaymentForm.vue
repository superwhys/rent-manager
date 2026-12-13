<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import type { LeaseAccount, MoneyInput, Allocation } from '@/types/bills'
import { channels, distribute, orderItems } from '@/utils/billing'
import { formatMoney } from '@/utils/format'
import { parseCents } from '@/utils/tenants'

const props = defineProps<{
  account: LeaseAccount
  billId?: number
  owner: boolean
  saving: boolean
}>()
const emit = defineEmits<{ submit: [value: MoneyInput] }>()
const owed = computed(() =>
  props.account.bills
    .filter((b) => b.balance > 0)
    .sort((a, b) => a.due_date.localeCompare(b.due_date)),
)
const deposit = computed(() =>
  props.owner
    ? Math.max(0, (props.account.deposit_amount ?? 0) - (props.account.deposit_received ?? 0))
    : 0,
)
const selected = shallowRef<number[]>(
  owed.value.filter((b) => !props.billId || b.id === props.billId).map((b) => b.id),
)
const includeDeposit = shallowRef(false)
const chosen = computed(() => owed.value.filter((b) => selected.value.includes(b.id)))
const due = computed(() => chosen.value.reduce((sum, b) => sum + b.balance, 0))
const money = shallowRef(String(due.value / 100))
const depositMoney = shallowRef(String(deposit.value / 100))
const manual = shallowRef(false)
const inputs = reactive<Record<number, string>>({})
const channel = shallowRef('WECHAT')
const paidAt = shallowRef('')
const reason = shallowRef('')
const problem = shallowRef('')
const amount = computed(() => (chosen.value.length ? parseCents(money.value) : 0))
const depositPaid = computed(() => (includeDeposit.value ? parseCents(depositMoney.value) : 0))
const total = computed(() => (amount.value ?? 0) + (depositPaid.value ?? 0))
const lines = computed(() =>
  chosen.value.flatMap((b) =>
    orderItems(b.items ?? [])
      .filter((item) => item.amount > item.settled)
      .map((item) => ({ bill: b, item })),
  ),
)
const allocation = computed<Allocation[]>(() =>
  manual.value
    ? lines.value
        .map(({ bill, item }) => ({
          bill_id: bill.id,
          item_id: item.id,
          version: bill.version,
          amount: parseCents(inputs[item.id] ?? '0') ?? -1,
        }))
        .filter((r) => r.amount !== 0)
    : distribute(chosen.value, amount.value ?? 0),
)
const parts = computed(() => new Map(allocation.value.map((a) => [a.item_id, a.amount])))
watch(chosen, () => {
  money.value = String(due.value / 100)
  manual.value = false
})
function toggleManual() {
  if (!manual.value)
    for (const { item } of lines.value)
      inputs[item.id] = String((parts.value.get(item.id) ?? 0) / 100)
  manual.value = !manual.value
}
function submit() {
  problem.value = ''
  if (
    amount.value === undefined ||
    amount.value > due.value ||
    depositPaid.value === undefined ||
    depositPaid.value > deposit.value ||
    !Number.isSafeInteger(total.value) ||
    total.value <= 0
  ) {
    problem.value = '请核对收款金额，须大于 0 且不超过所选余额'
    return
  }
  if (
    allocation.value.reduce((sum, a) => sum + a.amount, 0) !== amount.value ||
    lines.value.some(
      ({ item }) =>
        (parts.value.get(item.id) ?? 0) < 0 ||
        (parts.value.get(item.id) ?? 0) > item.amount - item.settled,
    )
  ) {
    problem.value = '请核对各项金额，分配合计应等于本次账单到账'
    return
  }
  const date = paidAt.value ? new Date(paidAt.value + '+08:00') : undefined
  if (date && (!Number.isFinite(date.getTime()) || date.getTime() > Date.now())) {
    problem.value = '到账时间不能晚于现在'
    return
  }
  const allocations = [...allocation.value]
  if (depositPaid.value) allocations.push({ bill_id: 0, amount: depositPaid.value })
  emit('submit', {
    allocations,
    amount: total.value,
    channel: channel.value,
    occurred_at: date?.toISOString(),
    reason: reason.value.trim(),
  })
}
</script>
<template>
  <form class="stack" @submit.prevent="submit">
    <div v-if="owed.length" class="options">
      <label v-for="b in owed" :key="b.id" class="between check">
        <span
          ><input v-model="selected" :value="b.id" type="checkbox" /> {{ b.scheduled_date }} · #{{
            b.id
          }}</span
        >
        <strong>{{ formatMoney(b.balance) }}</strong>
      </label>
    </div>
    <label v-if="deposit" class="between check">
      <span><input v-model="includeDeposit" type="checkbox" /> 同时收取押金</span>
      <b>{{ formatMoney(deposit) }}</b>
    </label>
    <div class="form-grid">
      <label v-if="chosen.length" class="field">
        <span>本次账单到账（元）</span><input v-model="money" inputmode="decimal" required />
        <small>收后剩余 {{ formatMoney(Math.max(0, due - (amount ?? 0))) }}</small>
      </label>
      <label v-if="includeDeposit" class="field">
        <span>本次收押（元）</span><input v-model="depositMoney" inputmode="decimal" required />
      </label>
    </div>
    <div v-if="chosen.length" class="split">
      <div class="between">
        <strong>款项分配</strong
        ><button type="button" class="text-link" @click="toggleManual">
          {{ manual ? '自动分配' : '手动分配' }}
        </button>
      </div>
      <div v-for="{ bill, item } in lines" :key="item.id" class="between">
        <span
          >{{ item.original.label }} · {{ item.original.start_date }}
          <small class="muted">#{{ bill.id }}</small></span
        >
        <input
          v-if="manual"
          v-model="inputs[item.id]"
          :aria-label="item.original.label + '分配金额（元）'"
          inputmode="decimal"
        />
        <b v-else>{{ formatMoney(parts.get(item.id) ?? 0) }}</b>
      </div>
    </div>
    <div class="form-grid">
      <label class="field"
        ><span>收款渠道</span
        ><select v-model="channel">
          <option v-for="(label, id) in channels" :key="id" :value="id">{{ label }}</option>
        </select></label
      >
      <label class="field"
        ><span>到账时间（北京时间）</span><input type="datetime-local" v-model="paidAt" /><small
          >留空为现在</small
        ></label
      >
    </div>
    <label class="field"
      ><span>收款备注（选填）</span><input v-model="reason" maxlength="255"
    /></label>
    <p class="hint">仅登记已实际收到的款项，押金单独记账。</p>
    <p v-if="problem" role="alert" class="form-error">{{ problem }}</p>
    <div class="dialog-actions">
      <el-button type="primary" :loading="saving" :disabled="!total" native-type="submit"
        >确认收款 {{ formatMoney(total) }}</el-button
      >
    </div>
  </form>
</template>
<style scoped>
.options,
.split {
  display: grid;
  gap: 0.7rem;
}
.check,
.split {
  padding: 0.9rem 1rem;
  border-radius: 0.85rem;
  background: var(--surface-secondary);
  font-size: 0.9rem;
}
.check span {
  display: flex;
  gap: 0.6rem;
  align-items: center;
}
.split input {
  max-width: 7rem;
}
.split .between {
  font-size: 0.83rem;
  overflow-wrap: anywhere;
}
</style>

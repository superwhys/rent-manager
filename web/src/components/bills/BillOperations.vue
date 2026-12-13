<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import type { LeaseAccount, BillAction, MoneyInput } from '@/types/bills'
import { formatMoney, shanghaiDate } from '@/utils/format'
import { parseCents } from '@/utils/tenants'
import { channels, billStatus } from '@/utils/billing'
import { previewBills } from '@/api/bills'
import { errorMessage } from '@/utils/format'

const props = defineProps<{
  account: LeaseAccount
  unitId: number
  owner: boolean
  manage: boolean
  collect: boolean
  billId?: number
  saving: boolean
}>()
const emit = defineEmits<{
  change: [id: number, action: BillAction, data: Record<string, unknown>]
  payment: [data: MoneyInput]
}>()
const reissueQuote = shallowRef<{ amount: number; preview_hash: string }>()
const selected = shallowRef(props.billId ?? props.account.bills[0]?.id)
const bill = computed(() => props.account.bills.find((v) => v.id === selected.value))
const mode = shallowRef('')
const problem = shallowRef('')
const draft = reactive({
  date: shanghaiDate(),
  due: shanghaiDate(),
  note: '',
  amount: '',
  kind: 'reduce',
  item: 0,
  target: 0,
  channel: 'WECHAT',
})
const targets = computed(() =>
  props.account.bills.filter((v) => v.balance > 0 && v.id !== selected.value),
)
const deposit = computed(() => props.account.deposit_balance ?? 0)
const options = computed(() => {
  const list: Record<string, string> = {}
  const b = bill.value
  if (b && b.status !== 'CANCELLED') {
    if (props.collect && b.balance > 0) {
      if (!b.notified_date) list['notify-record'] = '登记已通知'
      list['follow-up'] = '催租跟进'
    }
    if (props.owner) {
      if (b.balance && deposit.value > 0) list.OFFSET = '押金抵账'
      if (b.credit && targets.value.length) list.TRANSFER = '转抵其他欠款'
      if (b.items?.length) list.adjustments = '调整费用'
    }
    if (
      props.manage &&
      !b.settled_amount &&
      !props.account.payments.some((p) => p.allocations.some((a) => a.bill_id === b.id))
    )
      list.cancel = '取消账单'
  } else if (b && props.manage) list.reissue = '重新开单'
  if (props.owner && deposit.value > 0) {
    list.DEPOSIT_RETURN = '登记退押'
    list.DEDUCTION = '其他押金扣款'
  }
  return list
})
watch(
  options,
  () => {
    mode.value = Object.keys(options.value)[0] ?? ''
  },
  { immediate: true },
)
watch(
  [mode, selected],
  () => {
    reissueQuote.value = undefined
    draft.note = ''
    draft.item = bill.value?.items?.[0]?.id ?? 0
    draft.target = targets.value[0]?.id ?? 0
    draft.kind = 'reduce'
    draft.amount =
      mode.value === 'OFFSET' ? String(Math.min(deposit.value, bill.value?.balance ?? 0) / 100) : ''
    draft.date = shanghaiDate()
    draft.due = mode.value === 'follow-up' ? '' : shanghaiDate()
    problem.value = ''
  },
  { immediate: true },
)
const needsAmount = computed(
  () =>
    ['OFFSET', 'TRANSFER', 'DEPOSIT_RETURN', 'DEDUCTION'].includes(mode.value) ||
    (mode.value === 'adjustments' && draft.kind !== 'waive'),
)
const copying = shallowRef(false)
const copied = shallowRef(false)
const text = computed(() => {
  const b = bill.value
  if (!b) return ''
  return `您好，${b.room_no ? b.room_no + ' 房' : ''}${b.scheduled_date} 的账单还有 ${formatMoney(b.balance)} 未结清。方便时请核对处理，谢谢！`
})
async function copy() {
  try {
    await navigator.clipboard.writeText(text.value)
    copied.value = true
  } catch {
    copying.value = true
  }
}
const preparing = shallowRef(false)
async function submit() {
  if (props.saving || preparing.value) return
  problem.value = ''
  const action = mode.value
  const b = bill.value
  const reason = draft.note.trim()
  const amount = parseCents(draft.amount) ?? 0
  if (needsAmount.value && !amount) {
    problem.value = '请填写有效的正数金额'
    return
  }
  if (['DEDUCTION', 'DEPOSIT_RETURN', 'TRANSFER', 'OFFSET'].includes(action)) {
    emit('payment', {
      action: action as MoneyInput['action'],
      amount,
      reason,
      channel: draft.channel,
      source_bill_id: b?.id,
      target_bill_id: action === 'OFFSET' ? b?.id : draft.target,
    })
    return
  }
  if (!b) return
  if (action === 'reissue') {
    if (reissueQuote.value) {
      emit('change', b.id, 'reissue', { preview_hash: reissueQuote.value.preview_hash, reason })
      return
    }
    preparing.value = true
    try {
      const preview = await previewBills(props.unitId, {
        tenant_id: props.account.tenant_id,
        from_date: b.scheduled_date,
        to_date: b.scheduled_date,
      })
      const replacement = preview.find((row) => row.scheduled_date === b.scheduled_date)
      if (!replacement || !replacement.lines.length || replacement.missing || replacement.review) {
        problem.value = '没有可直接重开的项目，请检查抄表和已出账单。'
        return
      }
      if (bill.value?.id === b.id && mode.value === action) reissueQuote.value = replacement
    } catch (e) {
      problem.value = errorMessage(e)
    } finally {
      preparing.value = false
    }
    return
  }
  emit('change', b.id, action as BillAction, {
    reason,
    notified_date: draft.date,
    due_date: draft.due,
    follow_up_date: draft.due,
    item_id: draft.item,
    delta: draft.kind === 'reduce' ? -amount : amount,
    waive: draft.kind === 'waive',
  })
}
</script>

<template>
  <form class="stack" @submit.prevent="submit">
    <label class="field" v-if="account.bills.length">
      <span>选择账单</span>
      <select v-model="selected">
        <option v-for="b in account.bills" :key="b.id" :value="b.id">
          {{ b.scheduled_date }} · #{{ b.id }} · {{ billStatus(b) }} ·
          {{ formatMoney(b.total_amount) }}
        </option>
      </select>
    </label>
    <div v-if="bill" class="between">
      <b v-if="bill.balance">待收 {{ formatMoney(bill.balance) }}</b>
      <b v-else-if="bill.credit">多收 {{ formatMoney(bill.credit) }}</b>
      <span v-if="bill.notified_date" class="hint">已通知 · {{ bill.due_date }} 前支付</span>
      <button v-if="bill.balance && collect" class="text-link" type="button" @click="copy">
        {{ copied ? '已复制' : '复制催租文案' }}
      </button>
    </div>
    <textarea v-if="copying" readonly :value="text" aria-label="催租文案" />
    <label v-if="mode" class="field">
      <span>办理事项</span>
      <select v-model="mode">
        <option v-for="(label, value) in options" :key="value" :value="value">{{ label }}</option>
      </select>
    </label>
    <p v-else class="hint">当前没有可以办理的事项。</p>
    <template v-if="mode === 'notify-record'">
      <div class="form-grid">
        <label class="field"
          ><span>已通知日期</span
          ><input type="date" v-model="draft.date" required :max="shanghaiDate()"
        /></label>
        <label class="field"
          ><span>付款截止日</span><input type="date" v-model="draft.due" required :min="draft.date"
        /></label>
      </div>
      <p class="hint">记录已通过其他渠道通知的日期，截止日次日开始计算逾期。不会发送消息。</p>
    </template>
    <template v-if="mode === 'follow-up'">
      <p v-if="bill?.follow_up" class="hint">
        上次跟进 · {{ bill.follow_up }} {{ bill.follow_up_date }}
      </p>
      <label class="field"><span>下次跟进日</span><input v-model="draft.due" type="date" /></label>
    </template>
    <template v-if="mode === 'adjustments'">
      <label class="field"
        ><span>费用项目</span>
        <select v-model="draft.item">
          <option v-for="line in bill?.items" :key="line.id" :value="line.id">
            {{ line.original.label }} · {{ line.original.start_date }} ·
            {{ formatMoney(line.amount) }}
          </option>
        </select>
      </label>
      <label class="field"
        ><span>调整方式</span>
        <select v-model="draft.kind">
          <option value="reduce">减收</option>
          <option value="add">补收</option>
          <option value="waive">本项免收</option>
        </select>
      </label>
      <p class="hint">保留原单及流水。调整产生多收时，请再登记真实退款或抵扣。</p>
    </template>
    <label v-if="mode === 'TRANSFER'" class="field"
      ><span>转入账单</span>
      <select v-model="draft.target">
        <option v-for="v in targets" :key="v.id" :value="v.id">
          #{{ v.id }} · 待收 {{ formatMoney(v.balance) }}
        </option>
      </select>
    </label>
    <p v-if="mode === 'cancel'" class="form-error">
      取消后保留原单，可重新开单。已有资金记录的账单禁止取消。
    </p>
    <p v-if="mode === 'reissue'" class="hint">
      {{
        reissueQuote
          ? '重开金额 ' + formatMoney(reissueQuote.amount) + '，原单继续保留。'
          : '先预览尚未覆盖的费用，已开项目不会重复生成。'
      }}
    </p>
    <label class="field" v-if="needsAmount"
      ><span>金额（元）</span><input v-model="draft.amount" inputmode="decimal" required
    /></label>
    <label class="field" v-if="mode === 'DEPOSIT_RETURN'"
      ><span>退押渠道</span>
      <select v-model="draft.channel">
        <option v-for="(label, id) in channels" :key="id" :value="id">{{ label }}</option>
      </select>
    </label>
    <label
      v-if="mode && !['notify-record', 'reissue', 'OFFSET', 'TRANSFER'].includes(mode)"
      class="field"
    >
      <span>{{ mode === 'follow-up' ? '跟进记录' : '原因' }}</span
      ><input v-model="draft.note" maxlength="255" required />
    </label>
    <p v-if="problem" role="alert" class="form-error">{{ problem }}</p>
    <div v-if="mode" class="dialog-actions">
      <el-button
        :type="mode === 'cancel' ? 'danger' : 'primary'"
        :loading="preparing || saving"
        native-type="submit"
        >{{
          mode === 'reissue' && !reissueQuote ? '预览重开金额' : '确认' + options[mode]
        }}</el-button
      >
    </div>
  </form>
</template>

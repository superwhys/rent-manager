<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import type { BillAction, Payment, RentBillDetail } from '@/types/bills'
import { correctionChoices, currentLine } from '@/utils/billing'
import { formatMoney } from '@/utils/format'
import { parseCents } from '@/utils/tenants'
import PaymentCorrectionForm from './PaymentCorrectionForm.vue'

const props = defineProps<{
  bill: RentBillDetail
  payments: Payment[]
  owner: boolean
  regeneration?: RentBillDetail['regeneration']
  saving: boolean
}>()
const emit = defineEmits<{
  change: [id: number, action: BillAction, data: Record<string, unknown>]
  cancel: []
  correct: [
    id: number,
    action: 'refund' | 'reverse',
    reason: string,
    amount?: number,
    billId?: number,
  ]
}>()
const mode = shallowRef<BillAction | 'reverse' | 'refund'>()
const reversible = computed(() =>
  props.owner ? correctionChoices(props.payments, props.bill.id, 'reverse') : [],
)
const refundable = computed(() =>
  props.owner ? correctionChoices(props.payments, props.bill.id, 'refund') : [],
)
const adjustable = computed(() => props.bill.items?.filter((row) => !row.waived) ?? [])
const itemId = shallowRef(adjustable.value[0]?.id)
const kind = shallowRef('reduce')
const reason = shallowRef('')
const money = shallowRef('')
const item = computed(() => adjustable.value.find((row) => row.id === itemId.value))
const amount = computed(() => parseCents(money.value))
const valid = computed(
  () =>
    item.value &&
    reason.value.trim() &&
    (kind.value === 'waive'
      ? item.value.amount > 0
      : !!amount.value && (kind.value !== 'reduce' || amount.value <= item.value.amount)),
)
function adjust() {
  if (!valid.value || props.saving) return
  emit('change', props.bill.id, 'adjustments', {
    item_id: itemId.value,
    reason: reason.value.trim(),
    waive: kind.value === 'waive',
    delta: kind.value === 'waive' ? 0 : (kind.value === 'reduce' ? -1 : 1) * (amount.value ?? 0),
  })
}
</script>
<template>
  <div class="stack">
    <div class="between">
      <strong>{{ bill.room_no || '房间 #' + bill.room_id }} · {{ bill.scheduled_date }}</strong>
      <b>{{ formatMoney(bill.total_amount) }}</b>
    </div>
    <div v-if="!mode" class="stack">
      <el-button v-if="owner && adjustable.length" @click="mode = 'adjustments'"
        >调整费用</el-button
      >
      <el-button v-if="regeneration" @click="mode = 'regenerate'">重新生成账单</el-button>
      <el-button v-if="reversible.length" @click="mode = 'reverse'">更正收款</el-button>
      <el-button v-if="refundable.length" @click="mode = 'refund'">登记退款</el-button>
      <button type="button" class="text-link" @click="emit('cancel')">返回详情</button>
    </div>
    <form v-else-if="mode === 'adjustments'" class="stack" @submit.prevent="adjust">
      <label class="field">
        <span>费用项目</span>
        <el-select v-model="itemId" aria-label="费用项目">
          <el-option
            v-for="row in adjustable"
            :key="row.id"
            :value="row.id"
            :label="
              [currentLine(row).label, currentLine(row).start_date, formatMoney(row.amount)].join(
                ' · ',
              )
            "
          />
        </el-select>
      </label>
      <label class="field">
        <span>调整方式</span>
        <el-select v-model="kind" aria-label="调整方式">
          <el-option value="reduce" label="减收" />
          <el-option value="add" label="补收" />
          <el-option value="waive" label="本项免收" />
        </el-select>
      </label>
      <label v-if="kind !== 'waive'" class="field">
        <span>调整金额（元）</span><input v-model="money" inputmode="decimal" required />
        <small v-if="kind === 'reduce' && item">最多减收 {{ formatMoney(item.amount) }}</small>
      </label>
      <label class="field"
        ><span>调整原因</span><input v-model="reason" maxlength="255" required
      /></label>
      <p class="hint">调整会保留原始明细。出现多收后，可在本单登记实际退款。</p>
      <div class="dialog-actions">
        <el-button :disabled="saving" @click="mode = undefined">返回</el-button>
        <el-button type="primary" native-type="submit" :loading="saving" :disabled="!valid"
          >确认调整</el-button
        >
      </div>
    </form>
    <template v-else-if="mode === 'regenerate' && regeneration">
      <div class="between">
        <span>新账单预览</span><strong>{{ formatMoney(regeneration.amount) }}</strong>
      </div>
      <p class="hint">将按原收费项目重新计算，原单保留并标为已取消，手动调整不会带入新单。</p>
      <div class="dialog-actions">
        <el-button :disabled="saving" @click="mode = undefined">返回</el-button>
        <el-button
          type="primary"
          :loading="saving"
          @click="
            emit('change', bill.id, 'regenerate', { preview_hash: regeneration.preview_hash })
          "
          >确认重新生成</el-button
        >
      </div>
    </template>
    <PaymentCorrectionForm
      v-else-if="mode === 'refund' || mode === 'reverse'"
      :bill-id="bill.id"
      :payments="payments"
      :action="mode"
      :choices="mode === 'refund' ? refundable : reversible"
      :saving="saving"
      @cancel="mode = undefined"
      @correct="
        (id, action, why, amount, billId) => emit('correct', id, action, why, amount, billId)
      "
    />
  </div>
</template>

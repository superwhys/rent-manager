<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { updateBill } from '@/api/bills'
import { previewReading, saveRoomReadings } from '@/api/readings'
import { useLeaseAccount } from '@/composables/useLeaseAccount'
import type { BillAction, RentBillDetail } from '@/types/bills'
import type { ReadingPreview } from '@/types/readings'
import { errorMessage, formatMoney } from '@/utils/format'
import { billStatus } from '@/utils/billing'
import { useUnits } from '@/stores/units'
import BillItems from './BillItems.vue'
import PaymentForm from './PaymentForm.vue'
import BillOperations from './BillOperations.vue'
import SharedHandover from '@/components/readings/SharedHandover.vue'
import ReadingChanges from '@/components/readings/ReadingChanges.vue'

const props = defineProps<{
  unitId: number
  tenantId: number
  billId?: number
  billVersion?: number
  regeneration?: RentBillDetail['regeneration']
  mode?: 'collect' | 'more'
}>()
const emit = defineEmits<{ changed: []; cancel: []; refreshBill: []; busy: [saving: boolean] }>()
const { units, can } = useUnits()
const unit = computed(() => units.value.find((u) => u.id === props.unitId))
const owner = computed(() => !!unit.value?.is_owner)
const manage = computed(() => !!unit.value && can('rent_bill.manage', unit.value))
const collect = computed(
  () => manage.value || (!!unit.value && can('rent_bill.collect', unit.value)),
)
const { account, loading, saving, error, reload, save, pay, correct } = useLeaseAccount(
  () => props.unitId,
  () => props.tenantId,
  () => emit('changed'),
)
const bill = computed(() => account.value?.bills.find((row) => row.id === props.billId))
const review = shallowRef<{ id: number; draft: ReadingPreview }>()
const offsetCredit = shallowRef(false)
const shared = shallowRef(false)
const reason = shallowRef('')
watch(saving, (value) => emit('busy', value), { flush: 'sync' })
watch(account, () => {
  review.value = undefined
  shared.value = offsetCredit.value = false
  reason.value = ''
})
function mutate(id: number, action: BillAction, data: Record<string, unknown>) {
  const bill = account.value?.bills.find((b) => b.id === id)
  if (bill) void save([id, action, data], (request) => updateBill(bill, action, request, data))
}
async function inspect(id: number) {
  const a = account.value
  if (!a) return
  error.value = ''
  try {
    const draft = await previewReading(a.room_id, {
      tenant_id: a.tenant_id,
      revision: a.revision,
      review_id: id,
    })
    if (a === account.value) review.value = { id, draft }
  } catch (e) {
    error.value = errorMessage(e)
  }
}
function resolve(id: number, reject = false) {
  const a = account.value
  if (!a) return
  const body = {
    tenant_id: a.tenant_id,
    revision: a.revision,
    review_id: id,
    reject,
    preview_hash: review.value?.draft.preview_hash,
    confirm_changes: true,
    confirm_handover: shared.value,
    transfer_credit: offsetCredit.value,
  }
  void save(body, (request_id) => saveRoomReadings(a.room_id, { ...body, request_id }))
}
</script>
<template>
  <div class="stack">
    <p v-if="loading" class="hint">正在核对租约账目…</p>
    <template v-if="account">
      <div v-if="!mode" class="balances">
        <span
          >本租约待收<b>{{ formatMoney(account.outstanding) }}</b></span
        >
        <span v-if="account.credit"
          >多收待退<b>{{ formatMoney(account.credit) }}</b></span
        >
        <span v-if="account.deposit_balance !== undefined"
          >押金余额<b>{{ formatMoney(account.deposit_balance) }}</b></span
        >
      </div>
      <template v-if="account.review_required">
        <b>费用待核对</b>
        <p v-if="!owner" class="hint">这份租约有待核对的费用，等待房东确认后再收款。</p>
        <div v-else class="stack">
          <section v-for="request in account.reviews" :key="request.id" class="stack">
            <strong>抄表更正申请 #{{ request.id }}</strong>
            <p v-for="p in request.points" :key="p.meter_item_id" class="hint">
              {{ p.scheduled_date }} · 表项 #{{ p.meter_item_id }} · 新读数 {{ p.current_reading }}
            </p>
            <template v-if="review?.id === request.id">
              <ReadingChanges :changes="review.draft.changes ?? []" :extra="review.draft.extra" />
              <SharedHandover
                v-if="review.draft.handover"
                v-model="shared"
                :data="review.draft.handover"
              />
              <el-checkbox v-else-if="review.draft.transferable > 0" v-model="offsetCredit"
                >转抵本次应补水电 {{ formatMoney(review.draft.transferable) }}</el-checkbox
              >
            </template>
            <div class="dialog-actions">
              <button class="btn" :disabled="saving" @click="resolve(request.id, true)">
                驳回
              </button>
              <button
                v-if="review?.id === request.id"
                class="btn btn-primary"
                :disabled="saving || (!!review.draft.handover && !shared)"
                @click="resolve(request.id)"
              >
                确认更正
              </button>
              <button v-else class="btn btn-primary" @click="inspect(request.id)">查看差额</button>
            </div>
          </section>
          <template v-if="account.changes?.length && !account.reviews?.length">
            <ReadingChanges :changes="account.changes" />
            <label class="field"
              ><span>调整原因</span><input v-model="reason" maxlength="255"
            /></label>
            <div class="dialog-actions">
              <button
                class="btn btn-primary"
                :disabled="!reason.trim() || saving"
                @click="
                  mutate(account.changes[0]!.bill_id, 'adjustments', {
                    reason,
                    preview_hash: account.revision,
                  })
                "
              >
                确认全部差额
              </button>
            </div>
          </template>
        </div>
      </template>
      <p
        v-else-if="mode && (!bill || bill.version !== billVersion || bill.status === 'CANCELLED')"
        class="hint between"
      >
        账单已变化，请核对最新金额。
        <button class="text-link" @click="emit('refreshBill')">刷新账单</button>
      </p>
      <PaymentForm
        v-else-if="mode === 'collect' && bill?.balance && collect"
        :bill="bill"
        :saving="saving"
        @submit="pay"
        @cancel="emit('cancel')"
      />
      <BillOperations
        v-else-if="mode === 'more' && bill && manage"
        :bill="bill"
        :payments="account.payments"
        :owner="owner"
        :regeneration="regeneration"
        :saving="saving"
        @change="mutate"
        @cancel="emit('cancel')"
        @correct="correct"
      />
      <p v-else-if="mode" class="hint">当前无法办理，请刷新账单或检查权限。</p>
      <section v-if="!mode" class="stack">
        <p v-if="!account.bills.length" class="hint">本次租约尚未开单。</p>
        <details v-for="row in account.bills" :key="row.id">
          <summary>
            {{ row.scheduled_date }} · {{ billStatus(row) }} · {{ formatMoney(row.total_amount) }}
          </summary>
          <BillItems v-if="row.items" :items="row.items" :cancelled="row.status === 'CANCELLED'" />
          <template v-for="item in row.items" :key="item.id">
            <p v-for="(change, i) in item.adjustments" :key="i" class="hint">
              {{ item.original.label }} · {{ change.at.slice(0, 10) }} · {{ change.reason }}
              {{ formatMoney(change.delta) }}
            </p>
          </template>
        </details>
      </section>
    </template>
    <div v-if="error" role="alert" class="between form-error">
      {{ error }}<button class="text-link" @click="reload">刷新账目</button>
    </div>
  </div>
</template>
<style scoped>
.balances {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr));
  gap: 1rem;
  padding: 1rem;
  background: var(--surface-secondary);
  border-radius: 1rem;
}
.balances span {
  color: var(--text-secondary);
  font-size: 0.8rem;
}
.balances b {
  font-size: 1.13rem;
  display: block;
  margin-top: 0.35rem;
  color: var(--text-primary);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
</style>

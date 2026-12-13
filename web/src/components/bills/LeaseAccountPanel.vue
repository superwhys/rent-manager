<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { getLeaseAccount, registerPayment, updateBill, correctPayment } from '@/api/bills'
import { previewReading, saveRoomReadings } from '@/api/readings'
import type { LeaseAccount, BillAction, MoneyInput } from '@/types/bills'
import type { ReadingPreview } from '@/types/readings'
import { errorMessage, formatMoney } from '@/utils/format'
import { requestKey } from '@/utils/billing'
import { useUnits } from '@/stores/units'
import SettlementHistory from './SettlementHistory.vue'
import BillItems from './BillItems.vue'
import PaymentForm from './PaymentForm.vue'
import PaymentHistory from './PaymentHistory.vue'
import BillOperations from './BillOperations.vue'
import SharedHandover from '@/components/readings/SharedHandover.vue'
import ReadingChanges from '@/components/readings/ReadingChanges.vue'

const props = defineProps<{
  unitId: number
  tenantId: number
  billId?: number
  initial?: 'collect' | 'history' | 'actions' | 'review'
}>()
const emit = defineEmits<{ changed: [] }>()
const { units, can, accessVersion, loadUnits } = useUnits()
const unit = computed(() => units.value.find((u) => u.id === props.unitId))
const owner = computed(() => !!unit.value?.is_owner)
const manage = computed(() => !!unit.value && can('rent_bill.manage', unit.value))
const collect = computed(
  () => manage.value || (!!unit.value && can('rent_bill.collect', unit.value)),
)
const tab = shallowRef<'history' | 'charges' | 'review' | 'actions' | 'collect'>(
  props.initial ?? 'history',
)
const account = shallowRef<LeaseAccount>()
const review = shallowRef<{ id: number; draft: ReadingPreview }>()
const offsetCredit = shallowRef(false)
const shared = shallowRef(false)
const loading = shallowRef(false)
const error = shallowRef('')
const saving = shallowRef(false)
const refresh = shallowRef(0)
const reason = shallowRef('')
const key = requestKey()
const blocked = computed(() => !!account.value?.review_required)
const canPay = computed(
  () =>
    collect.value &&
    !!account.value &&
    (account.value.outstanding > 0 ||
      (owner.value &&
        (account.value.deposit_received ?? 0) < (account.value.deposit_amount ?? 0) &&
        !account.value.settlements?.length)),
)
watch(
  [() => props.unitId, () => props.tenantId, refresh, accessVersion],
  async (_, __, onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    loading.value = true
    account.value = undefined
    review.value = undefined
    offsetCredit.value = shared.value = false
    error.value = ''
    try {
      const result = await getLeaseAccount(props.unitId, props.tenantId, controller.signal)
      if (controller.signal.aborted) return
      account.value = result
      if (blocked.value) tab.value = 'review'
      else if (
        tab.value === 'review' ||
        (tab.value === 'collect' && !canPay.value) ||
        (tab.value === 'actions' && !manage.value)
      )
        tab.value = 'history'
    } catch (err) {
      if (!controller.signal.aborted) error.value = errorMessage(err)
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)
async function save(input: unknown, run: (request: string) => Promise<unknown>) {
  const current = account.value
  if (!current || saving.value) return
  saving.value = true
  error.value = ''
  try {
    await run(key([current.revision, input]))
    if (current !== account.value) return
    ElMessage.success('已登记，账款和余额已更新')
    tab.value = 'history'
    refresh.value++
    emit('changed')
    void loadUnits()
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    saving.value = false
  }
}
function pay(fields: MoneyInput) {
  const a = account.value
  if (a) void save(fields, (id) => registerPayment(props.unitId, a, id, fields))
}
function mutate(id: number, action: BillAction, data: Record<string, unknown>) {
  const bill = account.value?.bills.find((b) => b.id === id)
  if (bill) void save([id, action, data], (request) => updateBill(bill, action, request, data))
}
function correct(id: number, action: 'refund' | 'reverse', why: string, amount?: number) {
  const a = account.value
  if (a)
    void save([id, action, why, amount], (request) =>
      correctPayment(id, action, request, a.revision, why, amount),
    )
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
      <div class="balances">
        <span
          >本租约待收<b>{{ formatMoney(account.outstanding) }}</b></span
        >
        <span
          >多收待退<b>{{ formatMoney(account.credit) }}</b></span
        >
        <span v-if="account.deposit_balance !== undefined"
          >押金余额<b>{{ formatMoney(account.deposit_balance) }}</b></span
        >
      </div>
      <div class="segmented tabs">
        <button
          v-if="canPay && !blocked"
          :aria-pressed="tab === 'collect'"
          @click="tab = 'collect'"
        >
          收款
        </button>
        <button :aria-pressed="tab === 'history'" @click="tab = 'history'">资金流水</button>
        <button :aria-pressed="tab === 'charges'" @click="tab = 'charges'">费用明细</button>
        <button
          v-if="manage && !blocked"
          :aria-pressed="tab === 'actions'"
          @click="tab = 'actions'"
        >
          账单操作
        </button>
        <button v-if="blocked" :aria-pressed="tab === 'review'" @click="tab = 'review'">
          待核对
        </button>
      </div>
      <PaymentForm
        v-if="tab === 'collect' && canPay && !blocked"
        :account="account"
        :owner="owner"
        :bill-id="billId"
        :saving="saving"
        @submit="pay"
      />
      <PaymentHistory
        v-else-if="tab === 'history'"
        :payments="account.payments"
        :bills="account.bills"
        :owner="owner"
        :saving="saving"
        @correct="correct"
      />
      <section v-else-if="tab === 'charges'" class="stack">
        <p class="hint">按每笔账单展开各月租金、已抄水电和调整记录。未出账项目在应出未出中查看。</p>
        <p v-if="!account.bills.length" class="hint">本次租约尚未开单。</p>
        <details v-for="bill in account.bills" :key="bill.id" :open="bill.id === billId">
          <summary>
            #{{ bill.id }} · {{ bill.scheduled_date }} ·
            {{ bill.status === 'CANCELLED' ? '已取消' : formatMoney(bill.total_amount) }}
          </summary>
          <BillItems v-if="bill.items" :items="bill.items" />
          <template v-for="item in bill.items" :key="item.id">
            <p v-for="(change, i) in item.adjustments" :key="i" class="hint">
              {{ item.original.label }} · {{ change.at.slice(0, 10) }} · {{ change.reason }}
              {{ formatMoney(change.delta) }}
            </p>
          </template>
        </details>
      </section>
      <p v-else-if="tab === 'review' && !owner" class="hint">
        这份租约有待核对的费用，等待房东确认后再收款。
      </p>
      <BillOperations
        v-else-if="tab === 'actions' && manage && !blocked"
        :account="account"
        :unit-id="unitId"
        :owner="owner"
        :manage="manage"
        :collect="collect"
        :bill-id="billId"
        :saving="saving"
        @change="mutate"
        @payment="pay"
      />
      <div v-else-if="tab === 'review' && owner" class="stack">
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
            <button class="btn" :disabled="saving" @click="resolve(request.id, true)">驳回</button>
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
      <SettlementHistory
        v-if="tab === 'history' && owner && account.settlements?.length"
        :unit-id="unitId"
        :account="account"
      />
    </template>
    <div v-if="error" role="alert" class="between form-error">
      {{ error }}<button class="text-link" @click="refresh++">刷新账目</button>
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
.tabs {
  flex-wrap: wrap;
  gap: 0.5rem;
  justify-self: start;
}
</style>

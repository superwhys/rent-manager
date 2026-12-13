<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useLeaseAccount } from '@/composables/useLeaseAccount'
import { billStatus, correctionChoices, depositDue, firstBill } from '@/utils/billing'
import PaymentForm from '@/components/bills/PaymentForm.vue'
import PaymentCorrectionForm from '@/components/bills/PaymentCorrectionForm.vue'
import SettlementHistory from '@/components/bills/SettlementHistory.vue'
import type { Tenant } from '@/types/tenants'
import { formatReadingPrice } from '@/utils/readings'
import { formatMoney } from '@/utils/format'
import { leaseTitle, paymentLabel } from '@/utils/tenants'
import AppIcon from '@/components/common/AppIcon.vue'

const props = defineProps<{
  tenant: Tenant
  manage: boolean
  allowPrice: boolean
  viewBills: boolean
  owner: boolean
}>()
const emit = defineEmits<{
  action: [action: 'edit' | 'terms' | 'renew' | 'checkout' | 'account']
  changed: []
  busy: [value: boolean]
}>()
const depositAction = shallowRef<'pay' | 'correct'>()
const { account, loading, error, saving, reload, pay, correct } = useLeaseAccount(
  () => props.tenant.unit_id,
  () => (props.viewBills ? props.tenant.id : undefined),
  () => emit('changed'),
)
watch(saving, (value) => emit('busy', value), { flush: 'sync' })
watch(account, () => {
  depositAction.value = undefined
})
const first = computed(() => firstBill(account.value?.bills ?? [], props.tenant))
const due = computed(() => (account.value ? depositDue(account.value) : 0))
const corrections = computed(() =>
  correctionChoices(account.value?.payments ?? [], 0, 'reverse').filter((p) =>
    p.allocations.every((part) => part.bill_id === 0),
  ),
)
</script>

<template>
  <div class="stack">
    <div class="profile">
      <span class="symbol tone-blue">
        <template v-if="tenant.name">{{ Array.from(tenant.name)[0] }}</template>
        <AppIcon v-else name="door" />
      </span>
      <div>
        <h2>{{ leaseTitle(tenant) }}</h2>
        <a v-if="tenant.phone" :href="'tel:' + tenant.phone" class="text-link">{{
          tenant.phone
        }}</a>
      </div>
    </div>
    <dl>
      <div>
        <dt>租期</dt>
        <dd>{{ tenant.start_date }} 至 {{ tenant.end_date }}</dd>
      </div>
      <div>
        <dt>月租金</dt>
        <dd>{{ formatMoney(tenant.monthly_rent) }}</dd>
      </div>
      <div>
        <dt>支付方式</dt>
        <dd>{{ paymentLabel(tenant.rent_payment_months) }} · 水电月结</dd>
      </div>
      <div v-if="tenant.next_rent_date">
        <dt>下次预收房租</dt>
        <dd>{{ tenant.next_rent_date }}</dd>
      </div>
      <div v-if="tenant.next_reading_date">
        <dt>下次抄表</dt>
        <dd>{{ tenant.next_reading_date }}</dd>
      </div>
      <div>
        <dt>约定押金</dt>
        <dd>{{ formatMoney(tenant.deposit_amount) }}</dd>
      </div>
      <div v-if="account?.deposit_received !== undefined">
        <dt>已收押金</dt>
        <dd>{{ formatMoney(account.deposit_received) }}</dd>
      </div>
      <div v-if="account?.deposit_balance !== undefined">
        <dt>押金余额</dt>
        <dd>{{ formatMoney(account.deposit_balance) }}</dd>
      </div>
      <div v-if="first">
        <dt>首期账单</dt>
        <dd>{{ formatMoney(first.total_amount) }} · {{ billStatus(first) }}</dd>
      </div>
      <div v-if="tenant.remark">
        <dt>备注</dt>
        <dd>{{ tenant.remark }}</dd>
      </div>
      <template v-if="tenant.checkout_date">
        <div>
          <dt>退租日期</dt>
          <dd>{{ tenant.checkout_date }}</dd>
        </div>
        <div>
          <dt>已退押金</dt>
          <dd>{{ formatMoney(tenant.refund ?? 0) }}</dd>
        </div>
        <div v-if="tenant.last_rent_date">
          <dt>最后计租日</dt>
          <dd>
            {{
              tenant.last_rent_date < tenant.start_date
                ? '当日交接，未计房租'
                : tenant.last_rent_date
            }}
          </dd>
        </div>
        <div v-if="tenant.checkout_remark">
          <dt>结算备注</dt>
          <dd>{{ tenant.checkout_remark }}</dd>
        </div>
      </template>
    </dl>
    <p v-if="loading" class="hint">正在核对租约账目…</p>
    <p v-if="error" class="between form-error" role="alert">
      {{ error }}<button class="text-link" :disabled="saving" @click="reload">刷新账目</button>
    </p>
    <template v-if="account && owner && !tenant.checkout_date && !account.review_required">
      <PaymentForm
        v-if="depositAction === 'pay' && due"
        :deposit-due="due"
        :saving="saving"
        @submit="pay"
        @cancel="depositAction = undefined"
      />
      <PaymentCorrectionForm
        v-else-if="depositAction === 'correct'"
        action="reverse"
        :choices="corrections"
        :payments="account.payments"
        :bill-id="0"
        :saving="saving"
        @correct="correct"
        @cancel="depositAction = undefined"
      />
      <div v-else-if="due || corrections.length" class="actions compact">
        <el-button v-if="due" type="primary" plain @click="depositAction = 'pay'"
          >补收押金 {{ formatMoney(due) }}</el-button
        >
        <button v-if="corrections.length" class="text-link" @click="depositAction = 'correct'">
          更正收押记录
        </button>
      </div>
    </template>
    <SettlementHistory
      v-if="owner && account?.settlements?.length"
      :unit-id="tenant.unit_id"
      :account="account"
    />
    <section v-if="tenant.terms.length > 1">
      <h3>租金与收费变更</h3>
      <article v-for="term in tenant.terms" :key="term.effective_from">
        <strong>{{ term.effective_from }} 起 · {{ formatMoney(term.monthly_rent) }} / 月</strong>
        <p class="hint">{{ term.reason }} · {{ paymentLabel(term.rent_payment_months) }}</p>
        <p v-for="item in term.items" :key="item.id" class="hint">
          {{ item.code }} {{ formatReadingPrice(item.unit_price) }} / {{ item.unit }}
        </p>
      </article>
    </section>
    <section v-if="tenant.renewals.length">
      <h3>续租记录</h3>
      <article v-for="(item, i) in tenant.renewals" :key="i">
        <strong>{{ item.date }} 续租至 {{ item.end_date }}</strong>
        <p class="hint">
          原到期日 {{ item.previous_end_date }} · 月租 {{ formatMoney(item.previous_rent) }} →
          {{ formatMoney(item.monthly_rent) }} · {{ item.effective_from }} 起生效
        </p>
      </article>
    </section>
    <div class="actions compact" v-if="viewBills && !saving">
      <button class="text-link" @click="$emit('action', 'account')">
        租约账目{{ account?.review_required ? ' · 待核对' : '' }}
      </button>
      <RouterLink
        v-if="first"
        class="text-link"
        :to="{
          path: '/bills',
          query: {
            unit_id: tenant.unit_id,
            tenant_id: tenant.id,
            room_id: tenant.room_id,
            month: tenant.start_date.slice(0, 7),
            bill_id: first.id,
          },
        }"
      >
        查看首期账单
      </RouterLink>
      <RouterLink
        class="text-link"
        :to="{
          path: '/bills',
          query: {
            unit_id: tenant.unit_id,
            room_id: tenant.room_id,
            tenant_id: tenant.id,
            all: '1',
          },
        }"
      >
        查看本次租约账单
      </RouterLink>
    </div>
    <button class="btn" v-if="tenant.checkout_date && owner" @click="$emit('action', 'checkout')">
      继续处理退租结算
    </button>
    <div v-if="manage && !tenant.checkout_date && !depositAction" class="dialog-actions">
      <button class="btn btn-danger" @click="$emit('action', 'checkout')">办理退租</button>
      <button class="btn" @click="$emit('action', 'edit')">编辑资料</button>
      <button v-if="allowPrice" class="btn" @click="$emit('action', 'terms')">调价与付租</button>
      <button class="btn btn-primary" @click="$emit('action', 'renew')">续租</button>
    </div>
  </div>
</template>

<style scoped>
.profile {
  display: flex;
  gap: 0.8rem;
  align-items: center;
}
.profile .symbol {
  font-size: 1.3rem;
  font-weight: 600;
  width: 3.25rem;
  height: 3.25rem;
  border-radius: 50%;
}
dl > div {
  display: flex;
  gap: 0.8rem;
  justify-content: space-between;
  padding: 0.7rem 0;
  border-bottom: 1px solid var(--border);
}
dt {
  white-space: nowrap;
  color: var(--text-secondary);
}
dd {
  text-align: right;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
article {
  padding-top: 0.75rem;
}
.dialog-actions {
  flex-wrap: wrap;
  gap: 0.6rem;
}
.btn-danger {
  margin-right: auto;
}
</style>

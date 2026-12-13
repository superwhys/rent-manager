<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { checkout } from '@/api/tenants'
import type { CheckoutInput, CheckoutPreview, Tenant } from '@/types/tenants'
import { leaseDate, leaseTitle, parseCents } from '@/utils/tenants'
import { channels, requestKey, currentLine } from '@/utils/billing'
import { formatMoney, shanghaiDate, errorMessage } from '@/utils/format'
import ReadingChanges from '@/components/readings/ReadingChanges.vue'

const props = defineProps<{ tenant: Tenant; owner: boolean; allowReadings: boolean }>()
const emit = defineEmits<{ saved: []; cancel: [] }>()
const t = props.tenant
const today = shanghaiDate()
const date = shallowRef(t.checkout_date ?? today)
const last = shallowRef(t.last_rent_date)
if (!t.checkout_date)
  watch(
    date,
    (day) => {
      last.value = day === t.end_date ? day : ([leaseDate(day, 0, 1), t.end_date].sort()[0] ?? day)
    },
    { immediate: true },
  )
const meters = computed(
  () =>
    t.terms
      .slice()
      .reverse()
      .find((term) => term.effective_from < date.value || term.effective_from === t.start_date)
      ?.items.filter((m) => m.calc_type !== 'FIXED') ?? [],
)
const deferred = shallowRef(!props.owner)
watch(date, () => {
  for (const id of Object.keys(readings)) delete readings[Number(id)]
  paid.combine = false
})
const readings = reactive<Record<number, string>>({})
const paid = reactive({
  received: '',
  rentRefund: '',
  depositRefund: '',
  deduction: '',
  cause: '',
  channel: 'WECHAT',
  transfer: false,
  combine: false,
})
const offsets = reactive<Record<number, string>>({})
const note = shallowRef('')
const followUp = shallowRef('')
const initial = shallowRef<CheckoutPreview>()
const final = shallowRef<CheckoutPreview>()
const busy = shallowRef(false)
const error = shallowRef('')
const key = requestKey()
const state = computed(() => final.value ?? initial.value)
const appliedCredit = computed(() =>
  paid.transfer && initial.value ? Math.min(initial.value.credit, initial.value.outstanding) : 0,
)
const remainingDeposit = computed(
  () =>
    (initial.value?.deposit_before ?? 0) -
    Object.values(offsets).reduce((n, amount) => n + (parseCents(amount) ?? 0), 0) -
    (parseCents(paid.deduction) ?? 0),
)
const input = shallowRef<CheckoutInput>()
const hasCharges = computed(() => props.owner && !deferred.value)
function cents(text: string | undefined) {
  if (!text) return 0
  const amount = parseCents(text)
  if (amount === undefined) throw new Error('请核对各项金额，最多两位小数')
  return amount
}
function draft(): CheckoutInput {
  const paying = !!initial.value && hasCharges.value
  const values = meters.value.flatMap((m) => {
    const value = readings[m.id]
    if (!value || !props.allowReadings) return []
    const n = Number(value)
    if (!Number.isFinite(n) || n < 0) throw new Error('请核对交接读数')
    return [{ meter_item_id: m.id, current_reading: n, combine_gap: paid.combine }]
  })
  return {
    version: t.version,
    checkout_date: date.value,
    last_rent_date: last.value,
    readings: values,
    transfer_credit: paying && paid.transfer,
    offsets: paying
      ? Object.entries(offsets)
          .map(([id, value]) => ({ bill_id: Number(id), amount: cents(value) }))
          .filter((row) => row.amount > 0)
      : [],
    deduction: paying ? cents(paid.deduction) : 0,
    deduction_reason: paying ? paid.cause : '',
    received: paying ? cents(paid.received) : 0,
    rent_refund: paying ? cents(paid.rentRefund) : 0,
    deposit_refund: paying ? cents(paid.depositRefund) : 0,
    channel: paid.channel,
    checkout_remark: note.value.trim(),
    follow_up_date: followUp.value,
    deferred: deferred.value,
  }
}
async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (final.value && input.value) {
      await checkout(t.unit_id, t.id, {
        ...input.value,
        preview_hash: final.value.preview_hash,
        request_id: key([input.value, final.value.preview_hash]),
      })
      emit('saved')
      return
    }
    const body = draft()
    const preview = await checkout(t.unit_id, t.id, body)
    if (!initial.value && !deferred.value) {
      initial.value = preview
      return
    }
    if (preview.pending && (!body.checkout_remark || !body.follow_up_date)) {
      error.value = '核对后仍有未结项目，请填写跟进日期和备注。'
      return
    }
    final.value = preview
    input.value = body
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
function back() {
  error.value = ''
  if (final.value) {
    final.value = undefined
    return
  }
  if (!initial.value) {
    emit('cancel')
    return
  }
  initial.value = undefined
  for (const id of Object.keys(offsets)) delete offsets[Number(id)]
  Object.assign(paid, {
    received: '',
    rentRefund: '',
    depositRefund: '',
    deduction: '',
    cause: '',
    transfer: false,
  })
}
</script>
<template>
  <form class="stack" @submit.prevent="submit">
    <div class="between">
      <strong>{{ leaseTitle(t) }}</strong
      ><span class="hint">{{ t.start_date }} 至 {{ t.end_date }}</span>
    </div>
    <template v-if="!state">
      <div class="form-grid">
        <label class="field"
          ><span>实际交房日</span
          ><input
            type="date"
            v-model="date"
            :min="t.start_date"
            :max="today"
            :disabled="!!t.checkout_date"
            required
        /></label>
        <label class="field"
          ><span>最后计租日（含当天）</span
          ><input type="date" v-model="last" :max="date" :disabled="!!t.checkout_date" required
        /></label>
      </div>
      <p class="hint">同日换租请把交接当天留给新租客。核算退租当月租金时，按最后计租日计算。</p>
      <el-alert
        v-if="!t.checkout_date && date > leaseDate(t.end_date, 0, -1)"
        type="warning"
        :closable="false"
        title="交房日超过合同期限。如需计收超期房租，请先用续租功能补录临时租期，确认价格后再退租。"
      />
      <label v-if="!t.checkout_date && owner" class="check"
        ><input type="checkbox" v-model="deferred" />先办理交房，稍后结算</label
      >
      <section v-if="meters.length && allowReadings" class="stack">
        <strong>交接抄表</strong>
        <div class="form-grid">
          <label v-for="m in meters" :key="m.id" class="field">
            <span
              >{{ m.code }} · {{ m.calc_type === 'DIRECT' ? '用量' : '末次读数' }}（{{
                m.unit
              }}）</span
            >
            <input v-model="readings[m.id]" inputmode="decimal" placeholder="已抄过可留空" />
          </label>
        </div>
        <label class="check"
          ><input
            type="checkbox"
            v-model="paid.combine"
          />确认同一表具、同一费率的漏抄区间合并计量</label
        >
      </section>
    </template>
    <template v-if="state">
      <div class="between">
        <b>{{
          state.rent_days === 0
            ? '当日交接，0 天租金'
            : '计租至 ' + state.last_rent_date + ' · 共 ' + state.rent_days + ' 天'
        }}</b
        ><span class="hint">{{ state.checkout_date }} 交房</span>
      </div>
      <p v-if="state.missing_count" class="form-error">
        有 {{ state.missing_count }} 项待补 ·
        {{ state.missing_items?.join('、') || '需补交接记录' }}。请补录，或先交房后结算。
      </p>
      <template v-if="owner">
        <p v-if="state.billed_through" class="hint">
          本次重算前，租金已开至 {{ state.billed_through }}。{{
            state.prepaid_through
              ? '从入住起连续结清至 ' + state.prepaid_through + '。'
              : '仍有未结月份，逐月金额见下方。'
          }}
        </p>
        <div v-for="line in state.closing" :key="line.meter_item.id" class="hint">
          {{ line.meter_item.code }} ·
          <template v-if="line.previous_reading != null"
            >{{ line.previous_date }} 读数 {{ line.previous_reading }} →
          </template>
          {{ line.current_reading ?? '待抄' }}
          <template v-if="line.usage_amount != null">
            · {{ line.usage_amount }} {{ line.meter_item.unit }} ·
            {{ formatMoney(line.fee) }}</template
          >
        </div>
        <div class="summary">
          <div class="between">
            <span>租客仍需补交</span><strong>{{ formatMoney(state.outstanding) }}</strong>
          </div>
          <div class="between">
            <span>多收待退</span><strong>{{ formatMoney(state.credit) }}</strong>
          </div>
          <div class="between">
            <span>押金余额</span><strong>{{ formatMoney(state.deposit_balance) }}</strong>
          </div>
          <div v-if="state.transferred" class="between">
            <span>多收转抵</span><b>{{ formatMoney(state.transferred) }}</b>
          </div>
        </div>
        <ReadingChanges v-if="state.changes?.length" :changes="state.changes" />
        <details
          v-for="b in state.bills"
          :key="b.bill_id"
          class="charge"
          :open="!final && (b.outstanding > 0 || b.credit > 0)"
        >
          <summary>
            {{ b.scheduled_date }} · {{ b.bill_id > 0 ? '#' + b.bill_id : '本次新增' }} ·
            {{
              b.credit
                ? '待退 ' + formatMoney(b.credit)
                : b.outstanding
                  ? '待收 ' + formatMoney(b.outstanding)
                  : '已结清'
            }}
          </summary>
          <div class="stack">
            <div v-for="item in b.items" :key="item.id" class="between">
              <span
                >{{ currentLine(item).label }} · {{ currentLine(item).start_date }} 至
                {{ currentLine(item).end_date }}
                <small v-for="rate in currentLine(item).rates" :key="rate.from" class="hint">
                  {{ rate.days }} / {{ rate.full_days }} 天</small
                >
              </span>
              <b
                >{{ formatMoney(item.amount) }}
                <small class="hint">已结 {{ formatMoney(item.settled) }}</small></b
              >
            </div>
            <label v-if="!final && b.outstanding && state.deposit_before" class="field"
              ><span>本单用押金抵扣（元）</span
              ><input v-model="offsets[b.bill_id]" inputmode="decimal" placeholder="0"
            /></label>
          </div>
        </details>
      </template>
    </template>
    <template v-if="initial && !final && !initial.missing_count">
      <label v-if="initial.credit && initial.outstanding" class="check"
        ><input type="checkbox" v-model="paid.transfer" />先使用本租约多收款抵扣欠款</label
      >
      <p class="hint">
        预计转抵 {{ formatMoney(appliedCredit) }}，转抵后多收款余额
        {{ formatMoney(initial.credit - appliedCredit) }}，押金可退
        {{ formatMoney(Math.max(0, remainingDeposit)) }}。实际退回金额需手动填写。
      </p>
      <div class="form-grid">
        <label v-if="initial.outstanding" class="field"
          ><span>本次实际补交（元）</span
          ><input v-model="paid.received" inputmode="decimal" placeholder="0"
        /></label>
        <label v-if="initial.credit" class="field"
          ><span>实际退回多收款（元）</span
          ><input v-model="paid.rentRefund" inputmode="decimal" placeholder="0"
        /></label>
        <label v-if="initial.deposit_before" class="field"
          ><span>其他押金扣款（元）</span
          ><input v-model="paid.deduction" inputmode="decimal" placeholder="0"
        /></label>
        <label v-if="initial.deposit_before" class="field"
          ><span>本次实退押金（元）</span
          ><input v-model="paid.depositRefund" inputmode="decimal" placeholder="0"
        /></label>
        <label class="field"
          ><span>补交或退押渠道</span
          ><select v-model="paid.channel">
            <option v-for="(name, id) in channels" :key="id" :value="id">{{ name }}</option>
          </select></label
        >
        <label v-if="Number(paid.deduction)" class="field"
          ><span>扣款原因</span><input v-model="paid.cause" maxlength="255" required
        /></label>
      </div>
      <p class="hint">仅登记实际发生的收退。留空按 0 元处理，不自动退还或抵扣押金。</p>
    </template>
    <template v-if="!final && (initial || deferred)">
      <p v-if="deferred" class="hint">释放房间并保留原租约的未结项目，后续由房东结算。</p>
      <div class="form-grid">
        <label class="field"
          ><span>下次跟进日（未结必填）</span
          ><input v-model="followUp" type="date" :min="today" :required="deferred"
        /></label>
        <label class="field"
          ><span>结算备注（未结必填）</span
          ><input v-model="note" :required="deferred" maxlength="500"
        /></label>
      </div>
    </template>
    <template v-if="final && input">
      <div v-if="!deferred" class="stack totals">
        <strong>本次确认</strong>
        <span
          >押金抵账 {{ formatMoney(input.offsets.reduce((s, o) => s + o.amount, 0)) }} · 扣款
          {{ formatMoney(input.deduction) }}</span
        >
        <span
          >实收 {{ formatMoney(input.received) }} · 退租金 {{ formatMoney(input.rent_refund) }} ·
          退押金 {{ formatMoney(input.deposit_refund) }}</span
        >
      </div>
      <el-alert
        :type="final.pending ? 'warning' : 'success'"
        :closable="false"
        :title="final.pending ? '仍有未结项目，保留到 ' + followUp + ' 跟进' : '费用和押金均已结清'"
      />
      <p class="hint">
        确认后保存结算记录。{{
          t.checkout_date ? '当前房间状态不变。' : '本次租约归档，房间转为空置。'
        }}不会发起实际转账。
      </p>
    </template>
    <p v-if="error" role="alert" class="form-error">{{ error }}</p>
    <div class="dialog-actions">
      <button type="button" class="btn" :disabled="busy" @click="back">返回</button>
      <el-button
        native-type="submit"
        :type="final ? 'danger' : 'primary'"
        :loading="busy"
        :disabled="!!initial?.missing_count && !deferred"
      >
        {{
          final
            ? t.checkout_date
              ? '确认结算'
              : '确认退租'
            : initial || deferred
              ? '复核结算'
              : '核算费用'
        }}
      </el-button>
    </div>
  </form>
</template>
<style scoped>
.summary,
.totals {
  display: grid;
  gap: 0.7rem;
  padding: 1rem;
  background: var(--surface-secondary);
  border-radius: 0.85rem;
  font-size: 0.88rem;
}
.summary strong {
  font-size: 1.08rem;
  font-variant-numeric: tabular-nums;
}
.check {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  font-size: 0.86rem;
}
.check input {
  flex-shrink: 0;
}
.charge {
  font-size: 0.85rem;
  border-top: 1px solid var(--hairline);
  padding-top: 0.8rem;
}
.charge summary {
  cursor: pointer;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.charge .stack {
  padding-top: 0.8rem;
  gap: 0.6rem;
  color: var(--text-secondary);
}
</style>

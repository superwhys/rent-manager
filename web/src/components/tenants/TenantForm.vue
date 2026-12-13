<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { requestKey } from '@/utils/billing'
import { previewTenant } from '@/api/tenants'
import type { Room } from '@/types/rooms'
import type { LeaseInput, LeasePreview as Preview, Tenant, TenantAction } from '@/types/tenants'
import { errorMessage, formatMoney, shanghaiDate } from '@/utils/format'
import { leaseDate, leaseTitle, parseCents, paymentLabel, validPhone } from '@/utils/tenants'
import LeasePreview from './LeasePreview.vue'

const props = defineProps<{
  unitId: number
  action: TenantAction['type']
  tenant?: Tenant
  rooms: Room[]
  initialRoom?: number
  allowPrice: boolean
  allowReadings: boolean
  owner: boolean
  allowCollect: boolean
  saving: boolean
  error: string
}>()
const emit = defineEmits<{ save: [action: TenantAction]; cancel: [] }>()
const today = shanghaiDate()
const creating = props.action === 'create'
const renewing = props.action === 'renew'
const adjusting = props.action === 'terms'
const request = requestKey()
const latest = props.tenant?.terms[props.tenant.terms.length - 1]
const draft = reactive({
  room: props.initialRoom ?? (props.rooms.length === 1 ? props.rooms[0]?.id : undefined),
  name: props.tenant?.name ?? '',
  phone: props.tenant?.phone ?? '',
  start: props.tenant?.start_date ?? today,
  end: renewing ? '' : (props.tenant?.end_date ?? ''),
  effective: adjusting
    ? props.tenant?.next_rent_date || today
    : props.tenant
      ? leaseDate(props.tenant.end_date, 0, -1)
      : '',
  reason: '',
  rent: latest ? String(latest.monthly_rent / 100) : '',
  payment: latest?.rent_payment_months ?? 1,
  customDeposit: false,
  deposit: '1',
  remark: props.tenant?.remark ?? '',
  openings: {} as Record<number, string>,
  refreshItems: false,
})
const selected = computed(() => props.rooms.find((room) => room.id === draft.room))
watch(
  selected,
  (room) => {
    if (creating && room) {
      draft.rent = String(room.price / 100)
      draft.openings = {}
    }
  },
  { immediate: true },
)
const meters = computed(
  () => selected.value?.meter_items.filter((item) => item.calc_type === 'DIFFERENCE') ?? [],
)
const preview = shallowRef<Preview>()
const paymentRemark = shallowRef('')
const canCollect = computed(
  () =>
    creating &&
    preview.value &&
    preview.value.first_total > 0 &&
    props.allowCollect &&
    (props.owner || !preview.value.deposit_amount),
)
const checking = shallowRef(false)
const problem = shallowRef('')
const depositAmount = computed(() => {
  if (draft.customDeposit) return parseCents(draft.deposit)
  const price = parseCents(draft.rent)
  if (price === undefined || !/^\d+$/.test(draft.deposit)) return
  const value = price * Number(draft.deposit)
  return Number.isSafeInteger(value) ? value : undefined
})
const label = computed(() => {
  if (props.action === 'edit') return '保存资料'
  if (!preview.value) return '预览费用'
  return creating ? '确认入住' : adjusting ? '确认变更' : '确认续租'
})
function chooseDeposit(custom: boolean) {
  draft.customDeposit = custom
  draft.deposit = custom ? '' : '1'
}

function input(): LeaseInput {
  const rent = parseCents(draft.rent)
  if (rent === undefined) throw new Error('请填写有效月租金，最多两位小数')
  if (!Number.isSafeInteger(draft.payment) || draft.payment < 1)
    throw new Error('请填写每次预收的月数，须为正整数')
  const base = { monthly_rent: rent, rent_payment_months: draft.payment, end_date: draft.end }
  if (props.tenant) {
    return {
      ...base,
      room_id: props.tenant.room_id,
      tenant_id: props.tenant.id,
      version: props.tenant.version,
      effective_from: draft.effective,
      refresh_items: draft.refreshItems,
      adjust_terms: adjusting,
      reason: adjusting ? draft.reason.trim() : undefined,
    }
  }
  if (!selected.value) throw new Error('请选择入住房间')
  if (depositAmount.value === undefined) throw new Error('请核对押金金额或月数')
  const openings = Object.entries(draft.openings)
    .filter(([, text]) => text !== '')
    .map(([id, text]) => {
      const value = Number(text)
      if (!Number.isFinite(value) || value < 0) throw new Error('请填写非负的起始读数')
      return { meter_item_id: Number(id), reading: value }
    })
  return {
    ...base,
    room_id: selected.value.id,
    name: draft.name.trim(),
    phone: draft.phone.trim(),
    start_date: draft.start,
    remark: draft.remark.trim(),
    ...(draft.customDeposit
      ? { deposit_amount: depositAmount.value }
      : { deposit_months: Number(draft.deposit) }),
    openings,
  }
}
async function submit(collect?: boolean) {
  if (props.saving || checking.value) return
  if ((collect && !canCollect.value) || (canCollect.value && collect === undefined)) return
  problem.value = ''
  if (!validPhone(draft.phone)) {
    problem.value = '请填写有效联系电话'
    return
  }
  if (props.action === 'edit' && props.tenant) {
    emit('save', {
      type: 'edit',
      body: {
        version: props.tenant.version,
        name: draft.name.trim(),
        phone: draft.phone.trim(),
        remark: draft.remark.trim(),
      },
    })
    return
  }
  try {
    const body = input()
    if (preview.value) {
      if (creating) {
        body.collect_on_check_in = !!collect
        if (collect) body.payment_remark = paymentRemark.value.trim()
      }
      emit('save', {
        type: creating ? 'create' : adjusting ? 'terms' : 'renew',
        body: {
          ...body,
          preview_hash: preview.value.preview_hash,
          request_id: request([body, preview.value.preview_hash]),
        },
      })
      return
    }
    checking.value = true
    preview.value = await previewTenant(props.unitId, body)
  } catch (err) {
    problem.value = errorMessage(err)
  } finally {
    checking.value = false
  }
}
</script>

<template>
  <form
    class="stack"
    :class="{ 'check-in-confirm': creating && preview }"
    @submit.prevent="submit()"
  >
    <div v-if="tenant" class="lease-info">
      <strong>{{ leaseTitle(tenant) }}</strong>
      <span>{{ tenant.start_date }} 至 {{ tenant.end_date }}</span>
      <span v-if="renewing || adjusting"
        >当前月租 {{ formatMoney(tenant.monthly_rent) }} ·
        {{ paymentLabel(tenant.rent_payment_months) }}</span
      >
    </div>
    <p v-if="renewing && draft.end && draft.end <= today" class="hint">
      补录临时续住至 {{ draft.end }}，只对补充期间计费。交房时请再办理退租。
    </p>
    <LeasePreview
      v-if="preview"
      :preview="preview"
      :previous-end="tenant?.end_date"
      :adjusting="adjusting"
      :room-no="selected?.room_no"
    />
    <fieldset v-else class="stack lease-fields" :disabled="checking || saving">
      <div v-if="creating" class="field">
        <span>入住房间</span>
        <el-select
          v-model="draft.room"
          aria-label="入住房间"
          filterable
          :disabled="checking"
          placeholder="请选择房间"
        >
          <el-option v-for="room in rooms" :key="room.id" :value="room.id" :label="room.room_no" />
        </el-select>
      </div>
      <div v-if="!renewing && !adjusting" class="form-grid">
        <label class="field"
          ><span>租客姓名（选填）</span
          ><input v-model="draft.name" maxlength="64" placeholder="租客姓名"
        /></label>
        <label class="field"
          ><span>联系电话（选填）</span
          ><input v-model="draft.phone" type="tel" maxlength="32" placeholder="手机号或座机"
        /></label>
      </div>
      <template v-if="creating || renewing || adjusting">
        <div class="form-grid">
          <label v-if="creating" class="field"
            ><span>入住日期</span><input v-model="draft.start" type="date" :max="today" required
          /></label>
          <label v-else class="field"
            ><span>变更生效日</span
            ><input
              v-model="draft.effective"
              type="date"
              required
              :min="latest && leaseDate(latest.effective_from, 0, -1)"
              :max="adjusting ? draft.end : undefined"
          /></label>
          <div v-if="!adjusting" class="field">
            <div class="between">
              <label for="lease-end">{{ renewing ? '新到期日' : '到期日' }}</label>
              <button
                type="button"
                class="text-link"
                @click="draft.end = leaseDate(renewing ? draft.effective : draft.start, 12, 1)"
              >
                租一年
              </button>
            </div>
            <input
              id="lease-end"
              v-model="draft.end"
              type="date"
              :min="renewing && tenant ? leaseDate(tenant.end_date, 0, -1) : draft.start"
              required
            />
          </div>
          <label class="field"
            ><span>月租金（元）</span
            ><input v-model="draft.rent" inputmode="decimal" :disabled="!allowPrice" required
          /></label>
          <label class="field"
            ><span>付几 · 每次预收月数</span
            ><input
              v-model.number="draft.payment"
              type="number"
              min="1"
              step="1"
              inputmode="numeric"
              required
          /></label>
        </div>
        <div class="actions compact presets">
          <button
            v-for="n in [1, 3, 6, 12]"
            :key="n"
            type="button"
            class="btn"
            :class="{ 'btn-primary': draft.payment === n }"
            :aria-pressed="draft.payment === n"
            @click="draft.payment = n"
          >
            {{ paymentLabel(n) }}
          </button>
        </div>
        <div v-if="creating" class="stack compact-block">
          <div class="between">
            <label for="deposit">押金</label>
            <div class="segmented">
              <button
                type="button"
                :aria-pressed="!draft.customDeposit"
                @click="chooseDeposit(false)"
              >
                按月租
              </button>
              <button
                type="button"
                :aria-pressed="draft.customDeposit"
                @click="chooseDeposit(true)"
              >
                固定金额
              </button>
            </div>
          </div>
          <label class="field">
            <span>{{
              draft.customDeposit ? '约定押金（元）' : '押几 · 押金月数（0 为免押）'
            }}</span>
            <input
              id="deposit"
              v-model="draft.deposit"
              :inputmode="draft.customDeposit ? 'decimal' : 'numeric'"
              required
            />
            <small v-if="depositAmount !== undefined"
              >约定押金 {{ formatMoney(depositAmount) }}</small
            >
          </label>
        </div>
        <section v-if="creating && meters.length && allowReadings" class="stack compact-block">
          <strong>入住表底</strong>
          <div class="form-grid">
            <label v-for="meter in meters" :key="meter.id" class="field">
              <span>{{ meter.code }}（{{ meter.unit }}）</span>
              <input
                v-model="draft.openings[meter.id]"
                type="number"
                step="any"
                min="0"
                placeholder="可稍后补录"
              />
            </label>
          </div>
        </section>
        <label v-if="adjusting" class="field">
          <span>变更原因</span>
          <input
            v-model="draft.reason"
            maxlength="255"
            required
            placeholder="例如双方约定自下期调整月租"
          />
        </label>
        <label v-if="(renewing || adjusting) && allowPrice" class="check"
          ><input
            v-model="draft.refreshItems"
            type="checkbox"
          />从生效日起采用房间最新收费项目与单价</label
        >
        <p class="hint">
          房租按入住日对月预收，水电每月按实结算。{{
            !creating
              ? '更改付款间隔从下一完整预收周期开始。租约押金保持不变。'
              : '入住时只记表底，首笔不收水电。'
          }}
        </p>
      </template>
      <label v-if="!renewing && !adjusting" class="field"
        ><span>备注（选填）</span><textarea v-model="draft.remark" rows="2" maxlength="500" />
      </label>
    </fieldset>
    <template v-if="creating && preview && preview.first_total">
      <label v-if="canCollect" class="field">
        <span>收款备注（选填）</span>
        <input v-model="paymentRemark" :disabled="saving" maxlength="255" />
      </label>
      <p class="hint">
        {{
          canCollect
            ? '两种方式都会入住并开单。款项未收齐时选「暂未收款」，稍后分次登记。'
            : '确认后自动生成首期账单，本次不登记收款。'
        }}
      </p>
    </template>
    <p v-if="problem || error" role="alert" class="form-error">{{ problem || error }}</p>
    <div class="dialog-actions">
      <button
        type="button"
        class="btn"
        :disabled="checking || saving"
        @click="preview ? (preview = undefined) : emit('cancel')"
      >
        {{ preview ? '返回修改' : '取消' }}
      </button>
      <template v-if="canCollect">
        <el-button :disabled="saving" @click="submit(false)">暂未收款</el-button>
        <el-button type="primary" :disabled="saving" @click="submit(true)"
          >确认入住并收款</el-button
        >
      </template>
      <el-button v-else native-type="submit" type="primary" :loading="saving || checking">{{
        label
      }}</el-button>
    </div>
  </form>
</template>

<style scoped>
.check-in-confirm {
  gap: 0.8rem;
}
@media (max-width: 480px) {
  .check-in-confirm .dialog-actions > * {
    flex: 1 1 auto;
  }
  .check-in-confirm .dialog-actions > :nth-child(3) {
    flex-basis: 100%;
  }
}
.lease-fields {
  border: 0;
  padding: 0;
  margin: 0;
  min-width: 0;
}
.lease-info,
.compact-block {
  padding: 1rem;
  border-radius: 0.9rem;
  background: var(--surface-secondary);
}
.lease-info {
  display: grid;
  gap: 0.3rem;
  overflow-wrap: anywhere;
}
.lease-info span {
  color: var(--text-secondary);
  font-size: 0.85rem;
}
.presets {
  justify-content: flex-start;
  margin-top: -0.5rem;
}
.presets .btn {
  flex: 1;
  min-height: 2.3rem;
  padding-inline: 0.65rem;
}
.compact-block {
  gap: 0.75rem;
}
.check {
  display: flex;
  gap: 0.5rem;
  align-items: center;
  font-size: 0.85rem;
}
.check input {
  width: 1rem;
  height: 1rem;
}
input:disabled {
  opacity: 0.75;
  background: var(--surface-muted);
}
</style>

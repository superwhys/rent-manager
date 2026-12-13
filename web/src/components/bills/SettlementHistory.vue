<script setup lang="ts">
import { shallowRef } from 'vue'
import type { LeaseAccount } from '@/types/bills'
import { getLeaseAccount } from '@/api/bills'
import { formatMoney, errorMessage, formatDate } from '@/utils/format'
import { downloadCSV, settlementCSV } from '@/utils/reports'
const props = defineProps<{ unitId: number; account: LeaseAccount }>()
const exporting = shallowRef(false)
const error = shallowRef('')
async function download(version: number) {
  if (exporting.value) return
  const { tenant_id, revision } = props.account
  error.value = ''
  exporting.value = true
  try {
    const latest = await getLeaseAccount(props.unitId, tenant_id)
    const record = latest.settlements?.find((s) => s.version === version)
    if (!record || latest.revision !== revision || props.account.revision !== revision)
      throw new Error('结算信息或权限已变化，请重新打开账目')
    downloadCSV(
      '退租结算-租约' + tenant_id + '-第' + version + '次.csv',
      settlementCSV(tenant_id, record),
    )
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    exporting.value = false
  }
}
</script>
<template>
  <section class="stack">
    <strong>退租结算记录</strong>
    <p v-if="error" role="alert" class="form-error">{{ error }}</p>
    <details v-for="s in account.settlements?.slice().reverse()" :key="s.version">
      <summary>
        第 {{ s.version }} 次 · {{ s.checkout_date }} 交房 ·
        {{
          s.deferred
            ? '交房待结算'
            : s.credit || s.outstanding || s.deposit_balance || s.missing_count
              ? '有未结项'
              : '当时已结清'
        }}
      </summary>
      <p class="hint">
        {{ formatDate(s.created_at) }} · 计租至 {{ s.last_rent_date }}。{{ s.reason }}
      </p>
      <p v-if="s.follow_up_date" class="hint">约定跟进 {{ s.follow_up_date }}</p>
      <p v-if="s.missing_count" class="hint">
        待补 {{ s.missing_count }} 项 {{ s.missing_items?.join('、') }}
      </p>
      <template v-if="!s.deferred">
        <p>
          本次收款 {{ formatMoney(s.received) }} · 退款 {{ formatMoney(s.rent_refund) }} · 退押
          {{ formatMoney(s.deposit_refund) }}
        </p>
        <p>
          押金抵扣 {{ formatMoney(s.offset) }} · 其他扣款 {{ formatMoney(s.deducted) }}
          {{ s.deduction_reason }}
        </p>
      </template>
      <p>
        当时待收 {{ formatMoney(s.outstanding) }} · 待退 {{ formatMoney(s.credit) }} · 押金余额
        {{ formatMoney(s.deposit_balance) }}
      </p>
      <div v-for="(line, i) in s.lines" :key="i" class="between">
        <small
          >#{{ line.bill_id }} · {{ line.label }} · {{ line.start_date }} 至
          {{ line.end_date }}</small
        ><b>{{ formatMoney(line.amount) }}</b>
      </div>
      <button class="text-link" type="button" :disabled="exporting" @click="download(s.version)">
        导出本次结算凭据 CSV
      </button>
    </details>
  </section>
</template>
<style scoped>
details {
  border: 1px solid var(--hairline);
  border-radius: 0.8rem;
  padding: 0.9rem;
  line-height: 1.6;
  font-size: 0.88rem;
  overflow-wrap: anywhere;
}
details > * + * {
  margin-top: 0.65rem;
}
summary {
  cursor: pointer;
  font-weight: 600;
}
</style>

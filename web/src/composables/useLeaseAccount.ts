import { shallowRef, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { correctPayment, getLeaseAccount, registerPayment } from '@/api/bills'
import { useUnits } from '@/stores/units'
import type { LeaseAccount, MoneyInput } from '@/types/bills'
import { requestKey } from '@/utils/billing'
import { errorMessage } from '@/utils/format'

export function useLeaseAccount(
  unitId: () => number,
  tenantId: () => number | undefined,
  onSaved: () => void,
) {
  const { accessVersion, loadUnits } = useUnits()
  const account = shallowRef<LeaseAccount>()
  const loading = shallowRef(false)
  const saving = shallowRef(false)
  const error = shallowRef('')
  const refresh = shallowRef(0)
  const key = requestKey()
  function reload() {
    refresh.value++
  }
  watch(
    [unitId, tenantId, accessVersion, refresh],
    async ([unit, tenant], _, onCleanup) => {
      account.value = undefined
      error.value = ''
      loading.value = !!tenant
      if (!tenant) return
      const controller = new AbortController()
      onCleanup(() => {
        controller.abort()
        account.value = undefined
      })
      try {
        const result = await getLeaseAccount(unit, tenant, controller.signal)
        if (!controller.signal.aborted) account.value = result
      } catch (cause) {
        if (!controller.signal.aborted) error.value = errorMessage(cause)
      } finally {
        if (!controller.signal.aborted) loading.value = false
      }
    },
    { immediate: true },
  )

  async function save(
    input: unknown,
    run: (request: string, current: LeaseAccount) => Promise<unknown>,
  ) {
    const current = account.value
    if (!current || saving.value) return
    saving.value = true
    error.value = ''
    try {
      await run(key([current.revision, input]), current)
      if (current !== account.value) return
      ElMessage.success('已保存，账款和余额已更新')
      onSaved()
      reload()
      void loadUnits()
    } catch (err) {
      if (current === account.value) error.value = errorMessage(err)
    } finally {
      saving.value = false
    }
  }

  function pay(input: MoneyInput) {
    void save(input, (id, a) => registerPayment(unitId(), a, id, input))
  }

  function correct(
    id: number,
    action: 'refund' | 'reverse',
    reason: string,
    amount?: number,
    billId?: number,
  ) {
    void save([id, action, reason, amount, billId], (request, a) =>
      correctPayment(id, action, request, a.revision, reason, amount, billId),
    )
  }
  return { account, loading, saving, error, reload, save, pay, correct }
}

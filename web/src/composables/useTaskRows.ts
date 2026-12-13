import { shallowRef, watch, type Ref } from 'vue'
import { getTasks } from '@/api/home'
import { useUnits } from '@/stores/units'
import type { Task } from '@/types/home'

// An unavailable summary stays hidden. Never show a failed or unauthorized
// request as a zero balance.
export function useTaskRows(kind: string, scope: () => number | undefined, refresh?: Ref<number>) {
  const { accessVersion } = useUnits()
  const rows = shallowRef<Task[]>()
  watch(
    [scope, accessVersion, () => refresh?.value],
    async ([unit], _, cleanup) => {
      rows.value = undefined
      if (unit === undefined) return
      const controller = new AbortController()
      cleanup(() => controller.abort())
      try {
        const page = await getTasks({ kind, unit_id: unit || undefined }, controller.signal)
        if (!controller.signal.aborted) rows.value = page.rows
      } catch {
        if (!controller.signal.aborted) rows.value = undefined
      }
    },
    { immediate: true },
  )
  return rows
}

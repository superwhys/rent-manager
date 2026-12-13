import { computed, ref, watch } from 'vue'
import { getAccess } from '@/api/access'
import { listUnits } from '@/api/units'
import type { Unit } from '@/types/units'
import { errorMessage } from '@/utils/format'

const units = ref<Unit[]>([])
const selectedUnitId = ref<number>()
const loading = ref(false)
const error = ref('')
const selectionStoragePrefix = 'rent-manager.selected-unit.'
let accountId: string | undefined
let sequence = 0
let accessSequence = 0
const grants = ref<Record<number, string[]>>()
const accessVersion = ref(0)
const accessError = ref('')
const accessLoading = ref(false)
const selectedUnit = computed(() => units.value.find((unit) => unit.id === selectedUnitId.value))

function can(permission: string, unit = selectedUnit.value) {
  return !!unit && (unit.is_owner || !!grants.value?.[unit.id]?.includes(permission))
}

function replaceGrants(next: Record<number, string[]>) {
  // 接口按房源和权限编码排序。只在权限变化时刷新汇总，普通切回页面保留筛选。
  if (grants.value && JSON.stringify(grants.value) !== JSON.stringify(next)) accessVersion.value++
  grants.value = next
}

async function loadAccess() {
  const current = ++accessSequence
  accessLoading.value = true
  accessError.value = ''
  try {
    const result = await getAccess()
    if (current === accessSequence) replaceGrants(result.grants)
  } catch (cause) {
    if (current !== accessSequence) return
    replaceGrants({})
    accessError.value = errorMessage(cause)
  } finally {
    if (current === accessSequence) accessLoading.value = false
  }
}

function cachedUnitId(): number | undefined {
  if (!accountId) return
  try {
    const id = Number(sessionStorage.getItem(`${selectionStoragePrefix}${accountId}`))
    return Number.isSafeInteger(id) && id > 0 ? id : undefined
  } catch {
    return undefined
  }
}

function saveUnitSelection() {
  if (!accountId) return
  try {
    const key = `${selectionStoragePrefix}${accountId}`
    if (selectedUnitId.value === undefined) sessionStorage.removeItem(key)
    else sessionStorage.setItem(key, String(selectedUnitId.value))
  } catch {
    // 浏览器禁用存储时，仍保留当前页面内的选择。
  }
}

watch(selectedUnitId, saveUnitSelection, { flush: 'sync' })

async function loadUnits() {
  const current = ++sequence
  loading.value = true
  error.value = ''
  try {
    const result = await listUnits('all')
    if (current !== sequence) return
    units.value = result
    const preferredId = selectedUnitId.value ?? cachedUnitId()
    selectedUnitId.value = result.some((unit) => unit.id === preferredId)
      ? preferredId
      : result[0]?.id
    if (selectedUnitId.value === undefined) saveUnitSelection()
  } catch (cause) {
    if (current === sequence) error.value = errorMessage(cause)
  } finally {
    if (current === sequence) loading.value = false
  }
}

export function resetUnits(nextAccountId?: string) {
  sequence++
  accessSequence++
  grants.value = undefined
  accessVersion.value = 0
  accessError.value = ''
  accessLoading.value = false
  accountId = undefined
  units.value = []
  selectedUnitId.value = undefined
  loading.value = false
  error.value = ''
  accountId = nextAccountId
}

export function useUnits() {
  return {
    units,
    selectedUnitId,
    loading,
    error,
    loadUnits,
    selectedUnit,
    can,
    loadAccess,
    accessVersion,
    accessError,
    accessLoading,
    setSelectedUnit(id: number) {
      selectedUnitId.value = id
    },
  }
}

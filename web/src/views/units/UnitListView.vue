<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useTaskRows } from '@/composables/useTaskRows'
import { dueByUnit } from '@/utils/tasks'
import AppDialog from '@/components/common/AppDialog.vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { createUnit, deleteUnit, updateUnit } from '@/api/units'
import { listMeterItems } from '@/api/meterItems'
import { useUnits } from '@/stores/units'
import { errorMessage, formatMoney } from '@/utils/format'
import type { Unit, UnitInput, UnitMeterItem, UnitScope } from '@/types/units'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import UnitForm from '@/components/units/UnitForm.vue'

const router = useRouter()
const route = useRoute()
const { units, loading, error, loadUnits, setSelectedUnit, can } = useUnits()
const due = useTaskRows('today', () => (units.value.length ? 0 : undefined))
const counts = computed(() => due.value && dueByUnit(due.value))
const scope = ref<UnitScope>('all')
const search = ref('')
const visibleUnits = computed(() =>
  units.value.filter((unit) => {
    const matchesScope = scope.value === 'all' || unit.access_type === scope.value
    const text =
      `${unit.name} ${unit.province ?? ''} ${unit.city ?? ''} ${unit.address ?? ''}`.toLowerCase()
    return matchesScope && text.includes(search.value.trim().toLowerCase())
  }),
)
const scopeOptions = [
  { value: 'all', label: '全部' },
  { value: 'owned', label: '自有' },
  { value: 'granted', label: '受托' },
] as const
function unitActions(unit: Unit) {
  const options = [
    { permission: 'room.view', label: '房间', path: '/rooms' },
    { permission: 'tenant.view', label: '租客', path: '/tenants' },
    { permission: 'meter_reading.view', label: '抄表', path: '/utilities' },
    { permission: 'rent_bill.view', label: '账单', path: '/bills' },
  ]
  return options.filter((option) => can(option.permission, unit))
}
const formVisible = ref(false)
const editing = ref<Unit>()
const formKey = ref(0)
const saving = ref(false)
const formError = ref('')
const meterItems = ref<UnitMeterItem[]>([])
const meterError = ref('')
const meterLoading = ref(false)
const deleting = ref<number>()
let meterVersion = 0
onMounted(() => {
  if (!loading.value) void loadUnits()
  if (route.query.new === '1') {
    void openForm()
    void router.replace({ query: { ...route.query, new: undefined } })
  }
})
onUnmounted(() => {
  meterVersion += 1
})

async function openForm(unit?: Unit) {
  editing.value = unit
  formError.value = ''
  meterError.value = ''
  meterItems.value = []
  formKey.value += 1
  formVisible.value = true
  if (!unit || can('meter_item.view', unit)) await loadMeterOptions()
}

async function loadMeterOptions() {
  const version = ++meterVersion
  meterLoading.value = true
  meterError.value = ''
  try {
    const items = await listMeterItems({ unit_id: editing.value?.id })
    if (version !== meterVersion) return
    meterItems.value = items
  } catch (error) {
    if (version === meterVersion) meterError.value = `收费项目加载失败：${errorMessage(error)}`
  } finally {
    if (version === meterVersion) meterLoading.value = false
  }
}

async function saveUnit(input: UnitInput) {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  try {
    if (editing.value) await updateUnit(editing.value.id, input)
    else {
      const created = await createUnit(input)
      setSelectedUnit(created.id)
      scope.value = 'all'
      search.value = ''
    }
    formVisible.value = false
    ElMessage.success('房源已保存')
    await loadUnits()
    if (error.value) ElMessage.warning('房源已保存，列表刷新失败，请重试')
  } catch (error) {
    formError.value = errorMessage(error)
  } finally {
    saving.value = false
  }
}

async function removeUnit(unit: Unit) {
  if (!unit.is_owner || deleting.value !== undefined) return
  deleting.value = unit.id
  try {
    await ElMessageBox.confirm(
      `删除“${unit.name}”后无法恢复。请先确认楼栋内的房间已妥善处理。`,
      '删除房源',
      {
        confirmButtonText: '删除房源',
        cancelButtonText: '保留楼栋',
        type: 'warning',
      },
    )
  } catch {
    deleting.value = undefined
    return
  }
  try {
    await deleteUnit(unit.id)
    ElMessage.success('房源已删除')
    await loadUnits()
    if (error.value) ElMessage.warning('房源已删除，列表刷新失败，请重试')
  } catch (error) {
    ElMessage.error(errorMessage(error))
  } finally {
    deleting.value = undefined
  }
}
</script>

<template>
  <div class="unit-page">
    <PageHeader title="房源管理">
      <template #actions>
        <el-button type="primary" @click="openForm()"
          ><AppIcon name="plus" :size="18" />添加房源</el-button
        >
      </template>
    </PageHeader>

    <div class="toolbar">
      <div class="segmented" role="group" aria-label="房源范围">
        <button
          v-for="item in scopeOptions"
          :key="item.value"
          type="button"
          :aria-pressed="scope === item.value"
          @click="scope = item.value"
        >
          {{ item.label }}
          {{
            item.value === 'all'
              ? units.length
              : units.filter((u) => u.access_type === item.value).length
          }}
        </button>
      </div>
      <el-input
        v-model="search"
        class="unit-search"
        clearable
        placeholder="搜索房源或地址"
        aria-label="搜索房源或地址"
      >
        <template #prefix><AppIcon name="search" :size="18" /></template>
      </el-input>
      <button class="icon-button" aria-label="刷新房源" :disabled="loading" @click="loadUnits">
        <AppIcon name="refresh" :size="18" />
      </button>
    </div>
    <AsyncState
      :loading="loading"
      :error="error"
      :has-content="!!visibleUnits.length"
      loading-layout="cards"
      :empty="visibleUnits.length === 0"
      :empty-title="units.length ? '没有匹配的房源' : '添加第一处房源'"
      :empty-description="
        units.length ? '试试其他名称或切换房源范围。' : '一套公寓或一栋楼都可以作为一处房源。'
      "
      @retry="loadUnits"
    >
      <div class="unit-grid">
        <article v-for="(unit, i) in visibleUnits" :key="unit.id" class="unit-card panel">
          <div class="identity">
            <span class="symbol" :class="['tone-blue', 'tone-purple', 'tone-green'][i % 3]"
              ><AppIcon name="building" :size="24"
            /></span>
            <div class="name">
              <h2>{{ unit.name }}</h2>
              <p class="hint">
                {{
                  unit.address
                    ? [unit.province, unit.city, unit.address].filter(Boolean).join(' ')
                    : '未授权查看地址'
                }}
              </p>
            </div>
            <span class="badge" :class="unit.is_owner ? 'tone-blue' : 'tone-purple'">{{
              unit.is_owner ? '自有' : '受托'
            }}</span>
          </div>
          <div
            v-if="unit.room_count !== undefined && unit.rented_count !== undefined"
            class="occupancy"
          >
            <div class="between">
              <span
                >已出租 <b>{{ unit.rented_count }} / {{ unit.room_count }}</b> 间</span
              >
              <span class="muted">空置 {{ unit.room_count - unit.rented_count }} 间</span>
            </div>
            <div class="track">
              <span
                :style="{
                  width: (unit.room_count ? (100 * unit.rented_count) / unit.room_count : 0) + '%',
                }"
              />
            </div>
          </div>
          <div v-if="unit.default_meter_items" class="meta hint">
            <span><AppIcon name="calendar" :size="16" />按入住日每月抄表</span>
            <span>{{ unit.default_meter_items?.length ?? 0 }} 个默认收费项</span>
          </div>
          <dl v-if="unit.current_month_received_amount !== undefined">
            <div>
              <dt>在租月租金</dt>
              <dd class="amount">¥{{ unit.monthly_rent_amount }}</dd>
            </div>
            <div>
              <dt>本月净到账</dt>
              <dd class="amount">{{ formatMoney(unit.current_month_received_amount) }}</dd>
            </div>
          </dl>
          <div v-if="counts" class="actions compact">
            <RouterLink
              v-if="can('meter_reading.view', unit)"
              class="text-link"
              :to="{ path: '/utilities', query: { unit_id: unit.id } }"
              >今日待抄 {{ counts.get(unit.id)?.read ?? 0 }} 户</RouterLink
            >
            <RouterLink
              v-if="can('rent_bill.view', unit)"
              class="text-link"
              :to="{ path: '/bills', query: { unit_id: unit.id } }"
              >今日应收房租 {{ counts.get(unit.id)?.rent ?? 0 }} 户</RouterLink
            >
          </div>
          <div class="unit-actions">
            <RouterLink
              v-for="item in unitActions(unit)"
              :key="item.path"
              :to="{ path: item.path, query: { unit_id: unit.id } }"
              class="text-link"
            >
              {{ item.label }}
            </RouterLink>
            <span v-if="!unitActions(unit).length" class="hint">暂未分配业务权限</span>
            <div class="actions compact">
              <RouterLink
                v-if="unit.is_owner"
                :to="{ path: '/users', query: { grants: '1', unit_id: unit.id } }"
                class="icon-button"
                :aria-label="'授权管理 ' + unit.name"
                title="房源授权"
                ><AppIcon name="shield" :size="18"
              /></RouterLink>
              <button
                v-if="can('unit.view', unit) && can('unit.update', unit)"
                class="icon-button"
                :aria-label="'编辑' + unit.name"
                title="编辑房源"
                @click="openForm(unit)"
              >
                <AppIcon name="edit" :size="18" />
              </button>
              <button
                v-if="unit.is_owner"
                class="icon-button btn-danger"
                :aria-label="'删除' + unit.name"
                title="删除房源"
                :disabled="deleting !== undefined"
                @click="removeUnit(unit)"
              >
                <AppIcon name="trash" :size="18" />
              </button>
            </div>
          </div>
        </article>
      </div>
    </AsyncState>
    <AppDialog
      v-model="formVisible"
      :title="editing ? '编辑房源' : '添加房源'"
      width="560px"
      class="unit-editor"
      destroy-on-close
      :close-on-click-modal="false"
      :close-on-press-escape="!saving"
      :show-close="!saving"
    >
      <div v-if="meterError" class="catalog-error">
        <el-alert :title="meterError" type="warning" :closable="false" show-icon />
        <el-button text type="primary" :loading="meterLoading" @click="loadMeterOptions"
          >重新加载收费项目</el-button
        >
      </div>
      <UnitForm
        v-if="formVisible"
        :key="formKey"
        :initial="editing"
        :meter-items="meterItems"
        :saving="saving"
        :error="formError"
        @submit="saveUnit"
        @cancel="formVisible = false"
      />
    </AppDialog>
  </div>
</template>

<style scoped>
.unit-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 24rem), 1fr));
  gap: 1.2rem;
  align-items: start;
}
.unit-search {
  width: min(18rem, 100%);
  margin-left: auto;
}
.toolbar .icon-button {
  background: var(--surface);
}
.unit-card {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
  padding-bottom: 0.6rem;
}
.identity,
.meta,
.unit-actions {
  display: flex;
  align-items: center;
  gap: 0.85rem;
}
.identity .symbol {
  width: 3.1rem;
  height: 3.1rem;
  border-radius: 1rem;
}
.identity .name {
  flex: 1;
  min-width: 0;
}
.identity p {
  margin-top: 0.25rem;
}
.occupancy {
  font-size: 0.87rem;
}
.track {
  display: flex;
  height: 0.42rem;
  border-radius: 1rem;
  margin-top: 0.6rem;
  background: var(--surface-muted);
}
.track span {
  border-radius: inherit;
  background: linear-gradient(90deg, #38d0bb, #12ae86);
}
.meta {
  justify-content: space-between;
  flex-wrap: wrap;
}
.meta span {
  display: flex;
  align-items: center;
  gap: 0.4rem;
}
dl {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding: 0.95rem;
  border-radius: 1rem;
  gap: 0.75rem;
  background: var(--surface-subtle);
}
dt {
  color: var(--text-secondary);
  font-size: 0.79rem;
}
dd {
  font-size: clamp(1rem, 1.45vw, 1.22rem);
  font-weight: 610;
  overflow-wrap: anywhere;
  margin-top: 0.2rem;
}
.unit-actions {
  border-top: 1px solid var(--hairline);
  margin-top: auto;
  padding-top: 0.55rem;
  flex-wrap: wrap;
  gap: 0.75rem;
}
.unit-actions .actions {
  margin-left: auto;
}
.unit-actions .icon-button {
  width: 2.25rem;
}
.unit-actions .text-link {
  min-height: 2.65rem;
}
@media (max-width: 740px) {
  .toolbar .segmented {
    width: 100%;
  }
  .toolbar .segmented button {
    flex: 1;
  }
  .unit-search {
    flex: 1;
  }
  .unit-grid {
    gap: 1rem;
  }
  .unit-card {
    gap: 1rem;
  }
  .unit-actions {
    gap: 0.65rem;
  }
}
</style>

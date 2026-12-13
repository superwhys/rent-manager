<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useTaskRows } from '@/composables/useTaskRows'
import { debtByRoom } from '@/utils/tasks'
import { ElMessage, ElMessageBox } from 'element-plus'
import { createRoom, deleteRoom, listRooms, updateRoom } from '@/api/rooms'
import { listRoomTypes } from '@/api/roomTypes'
import { listMeterItems } from '@/api/meterItems'
import { useUnits } from '@/stores/units'
import { errorMessage, formatMoney } from '@/utils/format'
import type { Room, RoomUpdateInput } from '@/types/rooms'
import type { RoomType } from '@/types/roomTypes'
import type { Unit, UnitMeterItem } from '@/types/units'
import AppDialog from '@/components/common/AppDialog.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import RoomForm from '@/components/rooms/RoomForm.vue'

const props = defineProps<{ newRoom?: boolean; vacant?: boolean }>()
const {
  can,
  units,
  selectedUnitId,
  selectedUnit,
  loading: unitsLoading,
  error: unitsError,
  loadUnits,
} = useUnits()
const collectTasks = useTaskRows('collect', () =>
  can('rent_bill.view') ? selectedUnitId.value : undefined,
)
const balances = computed(() => collectTasks.value && debtByRoom(collectTasks.value))
const rooms = ref<Room[]>([])
const roomTypes = ref<RoomType[]>([])
const meterItems = ref<UnitMeterItem[]>([])
const loading = ref(false)
const error = ref('')
const dictionaryError = ref('')
const statusFilter = ref<'all' | 'vacant' | 'rented'>(props.vacant ? 'vacant' : 'all')
const filters = [
  { value: 'all', label: '全部' },
  { value: 'rented', label: '已出租' },
  { value: 'vacant', label: '空置' },
] as const
const search = ref('')
const appliedSearch = ref('')
const manage = computed(() => can('room.manage'))
const availableUnits = computed(() => units.value.filter((u) => can('room.manage', u)))
const counts = computed(() => {
  const { room_count: all, rented_count: rented } = selectedUnit.value ?? {}
  return {
    all,
    rented,
    vacant: all !== undefined && rented !== undefined ? all - rented : undefined,
  }
})
const typeFilter = ref<number>()
const page = ref(0)
const pageSize = 20
const hasNext = ref(false)
let requestVersion = 0
let dictionaryVersion = 0
let disposed = false
let roomsUnitId: number | undefined
const typeNames = computed(() => new Map(roomTypes.value.map((type) => [type.id, type.name])))
const formVisible = ref(false)
const editing = ref<Room>()
const formUnit = ref<Unit>()
const formKey = ref(0)
const saving = ref(false)
const formError = ref('')
const deleting = ref<number>()

async function loadRooms() {
  const version = ++requestVersion
  const unitId = selectedUnitId.value
  if (roomsUnitId !== unitId) {
    rooms.value = []
    hasNext.value = false
    roomsUnitId = unitId
  }
  if (!unitId) {
    rooms.value = []
    loading.value = false
    error.value = ''
    return
  }
  loading.value = true
  error.value = ''
  try {
    const result = await listRooms(unitId, {
      limit: pageSize + 1,
      room_no: appliedSearch.value || undefined,
      offset: page.value * pageSize,
      room_type_id: typeFilter.value,
      is_active: statusFilter.value === 'all' ? undefined : statusFilter.value === 'vacant',
    })
    if (version !== requestVersion || disposed) return
    rooms.value = result.slice(0, pageSize)
    hasNext.value = result.length > pageSize
  } catch (err) {
    if (version !== requestVersion || disposed) return
    error.value = errorMessage(err)
  } finally {
    if (version === requestVersion && !disposed) loading.value = false
  }
}

async function loadDictionaries() {
  const version = ++dictionaryVersion
  dictionaryError.value = ''
  roomTypes.value = []
  meterItems.value = []
  const unitId = selectedUnitId.value
  if (!unitId) return
  const results = await Promise.allSettled([
    can('room_type.view') ? listRoomTypes({ unit_id: unitId }) : Promise.resolve([]),
    can('meter_item.view') ? listMeterItems({ unit_id: unitId }) : Promise.resolve([]),
  ])
  if (disposed || version !== dictionaryVersion) return
  const [types, meters] = results
  if (types.status === 'fulfilled') roomTypes.value = types.value
  if (meters.status === 'fulfilled') {
    // 加载目录期间可能已在新增房间弹窗创建并选中收费项。
    const created = new Set(meterItems.value.map((item) => item.id))
    meterItems.value.push(...meters.value.filter((item) => !created.has(item.id)))
  }
  const failures = results.filter((result) => result.status === 'rejected')
  if (failures.length)
    dictionaryError.value = '房型或收费项目加载失败，已有房间仍可查看。请重试加载。'
}

watch(
  [selectedUnitId, statusFilter, typeFilter, appliedSearch],
  () => {
    page.value = 0
    void loadRooms()
  },
  { immediate: true },
)
watch(
  selectedUnitId,
  (_, previous) => {
    typeFilter.value = undefined
    search.value = appliedSearch.value = ''
    if (!previous && props.newRoom && manage.value) openForm()
    else if (!saving.value) formVisible.value = false
    void loadDictionaries()
  },
  { immediate: true },
)
onUnmounted(() => {
  disposed = true
  requestVersion += 1
})

function changePage(direction: number) {
  if (loading.value || page.value + direction < 0) return
  page.value += direction
  void loadRooms()
}

function openForm(room?: Room) {
  if (!selectedUnit.value) return
  editing.value = room
  formUnit.value = selectedUnit.value
  formError.value = ''
  formKey.value += 1
  formVisible.value = true
}

async function saveRoom(input: RoomUpdateInput) {
  if (saving.value || !formUnit.value) return
  saving.value = true
  formError.value = ''
  const roomId = editing.value?.id
  const unitId = formUnit.value.id
  try {
    if (roomId) await updateRoom(roomId, input)
    else {
      const { unit_id: _unitId, ...createInput } = input
      await createRoom(unitId, createInput)
    }
  } catch (err) {
    formError.value = errorMessage(err)
    return
  } finally {
    saving.value = false
  }
  if (disposed) return
  if (unitId !== selectedUnitId.value) {
    formVisible.value = false
    await loadUnits()
    return
  }
  formVisible.value = false
  ElMessage.success('房间已保存')
  await Promise.all([loadRooms(), loadUnits()])
  if (error.value || unitsError.value) ElMessage.warning('房间已保存，部分数据刷新失败，请重试')
}

async function removeRoom(room: Room) {
  if (deleting.value !== undefined) return
  deleting.value = room.id
  try {
    await ElMessageBox.confirm(`确认删除 ${room.room_no} 房间？删除后无法恢复。`, '删除房间', {
      confirmButtonText: '删除房间',
      cancelButtonText: '保留房间',
      type: 'warning',
    })
  } catch {
    deleting.value = undefined
    return
  }
  try {
    await deleteRoom(room.id)
  } catch (err) {
    ElMessage.error(errorMessage(err))
    return
  } finally {
    deleting.value = undefined
  }
  ElMessage.success('房间已删除')
  if (rooms.value.length === 1 && page.value > 0) page.value -= 1
  await Promise.all([loadRooms(), loadUnits()])
  if (error.value || unitsError.value) ElMessage.warning('房间已删除，部分数据刷新失败，请重试')
}
</script>

<template>
  <div>
    <PageHeader title="房间管理">
      <template v-if="manage" #actions>
        <el-button type="primary" :disabled="!selectedUnit" @click="openForm()"
          ><AppIcon name="plus" :size="18" />新增房间</el-button
        >
      </template>
    </PageHeader>
    <div class="toolbar room-toolbar">
      <div class="segmented" role="group" aria-label="出租状态筛选">
        <button
          v-for="item in filters"
          :key="item.value"
          :aria-pressed="statusFilter === item.value"
          @click="statusFilter = item.value"
        >
          {{ item.label }} {{ counts[item.value] }}
        </button>
      </div>
      <el-select
        v-if="can('room_type.view')"
        v-model="typeFilter"
        class="type-filter"
        clearable
        placeholder="全部房型"
        aria-label="按房型筛选"
      >
        <el-option v-for="type in roomTypes" :key="type.id" :label="type.name" :value="type.id" />
      </el-select>
      <form class="room-search" @submit.prevent="appliedSearch = search.trim()">
        <el-input
          v-model="search"
          aria-label="搜索房号"
          clearable
          placeholder="搜索房号"
          @clear="appliedSearch = ''"
        >
          <template #suffix
            ><button class="search-submit" type="submit" aria-label="确认搜索">
              <AppIcon name="search" :size="18" /></button
          ></template>
        </el-input>
      </form>
      <button class="icon-button" :disabled="loading" aria-label="刷新房间" @click="loadRooms">
        <AppIcon name="refresh" :size="18" />
      </button>
    </div>
    <div v-if="dictionaryError" class="dictionary-error">
      <el-alert :title="dictionaryError" type="warning" :closable="false" show-icon />
      <el-button text type="primary" @click="loadDictionaries">重新加载房型与收费项目</el-button>
    </div>

    <AsyncState
      :loading="loading || unitsLoading"
      :error="unitsError || error"
      :has-content="rooms.length > 0 && !!selectedUnit"
      loading-layout="cards"
      :empty="rooms.length === 0 || !selectedUnit"
      :empty-title="!selectedUnit ? '请先添加或选择楼栋' : '这里还没有匹配的房间'"
      :empty-description="
        !selectedUnit
          ? '在楼栋管理中添加第一栋房子，开始管理房间。'
          : '新增房间，或切换出租状态和房型筛选。'
      "
      @retry="unitsError ? loadUnits() : loadRooms()"
    >
      <div class="room-grid">
        <article v-for="room in rooms" :key="room.id" class="room-card panel">
          <div class="room-identity">
            <span class="symbol" :class="room.is_active ? 'tone-orange' : 'tone-green'"
              ><AppIcon name="door" :size="23"
            /></span>
            <div>
              <h2>{{ room.room_no }}</h2>
              <span class="hint">{{
                [typeNames.get(room.room_type_id), room.floor + ' 层', room.size + ' ㎡']
                  .filter(Boolean)
                  .join(' · ')
              }}</span>
            </div>
            <span class="badge" :class="room.is_active ? 'tone-orange' : 'tone-green'">{{
              room.is_active ? '空置' : '已出租'
            }}</span>
          </div>
          <div class="price">
            <strong class="amount">{{ formatMoney(room.current_rent ?? room.price) }}</strong> / 月
          </div>
          <p v-if="room.future_rent != null && can('tenant.view')" class="hint">
            {{ room.future_rent_date }} 起 {{ formatMoney(room.future_rent) }} / 月
          </p>
          <p v-if="room.has_tenant && can('tenant.view')" class="hint">
            <template v-if="room.deposit_months != null"
              >{{ room.deposit_months ? '押 ' + room.deposit_months + ' 个月' : '免押' }} ·
            </template>
            <template v-else-if="room.deposit_amount != null"
              >押金 {{ formatMoney(room.deposit_amount) }} ·
            </template>
            每 {{ room.rent_payment_months }} 个月付租
            <template v-if="room.next_rent_date"> · {{ room.next_rent_date }} 收房租</template>
            <template v-if="room.next_reading_date"> · {{ room.next_reading_date }} 抄表</template>
          </p>
          <p v-if="room.has_tenant && balances?.get(room.id)" class="hint">
            当前租约待收 {{ formatMoney(balances.get(room.id) ?? 0) }}
          </p>
          <div class="meter-tags">
            <span v-for="item in room.meter_items" :key="item.id" class="badge tone-neutral">{{
              item.code
            }}</span>
            <span v-if="!room.meter_items.length" class="hint">未绑定收费项</span>
          </div>
          <div v-if="manage || can('tenant.view') || can('rent_bill.view')" class="room-actions">
            <RouterLink
              v-if="room.has_tenant && can('tenant.view')"
              class="text-link"
              :to="{ path: '/tenants', query: { unit_id: room.unit_id, room_id: room.id } }"
              >查看租约</RouterLink
            >
            <RouterLink
              v-else-if="!room.has_tenant && can('tenant.manage') && can('tenant.view')"
              class="text-link"
              :to="{
                path: '/tenants',
                query: { unit_id: room.unit_id, room_id: room.id, new: '1' },
              }"
            >
              登记入住
            </RouterLink>
            <RouterLink
              v-if="can('rent_bill.view')"
              class="text-link"
              :to="{ path: '/bills', query: { unit_id: room.unit_id, room_id: room.id } }"
              >账单</RouterLink
            >
            <div v-if="manage" class="actions compact">
              <button
                class="icon-button"
                :aria-label="'编辑房间 ' + room.room_no"
                title="编辑房间"
                @click="openForm(room)"
              >
                <AppIcon name="edit" :size="18" />
              </button>
              <el-dropdown trigger="click" placement="bottom-end">
                <button class="icon-button" :aria-label="'更多操作 ' + room.room_no">
                  <AppIcon name="more" :size="20" />
                </button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item
                      v-if="!room.has_tenant"
                      :disabled="deleting !== undefined"
                      @click="removeRoom(room)"
                    >
                      <span class="form-error">删除房间</span>
                    </el-dropdown-item>
                    <el-dropdown-item v-if="room.has_tenant" disabled
                      >请在租约中办理退租</el-dropdown-item
                    >
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </div>
        </article>
      </div>
    </AsyncState>

    <div v-if="selectedUnit && !error && (hasNext || page > 0)" class="room-pagination">
      <span class="muted">第 {{ page + 1 }} 页 · 本页 {{ rooms.length }} 间</span>
      <div class="pagination-actions">
        <el-button :disabled="page === 0 || loading" @click="changePage(-1)"> 上一页 </el-button>
        <el-button :disabled="!hasNext || loading" @click="changePage(1)"> 下一页 </el-button>
      </div>
    </div>

    <AppDialog
      v-model="formVisible"
      :title="editing ? `编辑 ${editing.room_no} 房间` : '新增房间'"
      width="560px"
      destroy-on-close
      :close-on-click-modal="false"
      :show-close="!saving"
      :close-on-press-escape="!saving"
    >
      <RoomForm
        v-if="formVisible && formUnit"
        :key="formKey"
        :initial="editing"
        :unit="formUnit"
        :units="availableUnits"
        :room-types="roomTypes"
        @new-type="(type) => roomTypes.unshift(type)"
        :meter-items="meterItems"
        @new-meter-item="(item) => meterItems.unshift(item)"
        :saving="saving"
        :error="formError"
        @submit="saveRoom"
        @cancel="formVisible = false"
      />
    </AppDialog>
  </div>
</template>

<style scoped>
.type-filter {
  width: 9rem;
  margin-left: auto;
}
.room-search {
  width: min(14rem, 100%);
}
.search-submit {
  display: grid;
  place-items: center;
  padding: 0.45rem;
  color: var(--text-secondary);
}
.room-toolbar .icon-button {
  background: var(--surface);
}
.room-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr));
  gap: 1.15rem;
}
.room-card {
  display: flex;
  flex-direction: column;
  gap: 1.1rem;
  padding: 1.2rem 1.25rem 0.65rem;
}
.room-identity {
  display: flex;
  align-items: center;
  gap: 0.8rem;
}
.room-identity h2 {
  font-size: 1.22rem;
}
.room-identity div {
  min-width: 0;
  flex: 1;
}
.room-identity .badge {
  flex-shrink: 0;
}
.price {
  font-size: 0.85rem;
  color: var(--text-secondary);
  overflow-wrap: anywhere;
}
.price strong {
  font-size: 1.48rem;
  color: var(--text-primary);
}
.meter-tags,
.room-actions,
.room-pagination {
  display: flex;
  align-items: center;
  gap: 0.65rem;
  flex-wrap: wrap;
}
.meter-tags {
  gap: 0.5rem;
}
.meter-tags span {
  overflow-wrap: anywhere;
}
.room-actions {
  margin-top: auto;
  padding-top: 0.45rem;
  border-top: 1px solid var(--hairline);
  gap: 1rem;
}
.room-actions .text-link {
  min-height: 2.5rem;
}
.room-actions .actions {
  margin-left: auto;
}
.room-actions .icon-button {
  width: 2rem;
}
.room-pagination {
  margin-top: 1.35rem;
  justify-content: space-between;
}
.dictionary-error {
  margin-bottom: 1rem;
}
@media (max-width: 930px) {
  .room-search {
    flex: 1;
    min-width: 8rem;
  }
  .room-toolbar .segmented {
    width: 100%;
  }
  .room-toolbar .segmented button {
    flex: 1;
  }
}
@media (max-width: 480px) {
  .room-grid {
    gap: 0.95rem;
  }
  .room-card {
    gap: 0.8rem;
  }
  .type-filter {
    width: 7.5rem;
  }
  .room-toolbar {
    gap: 0.5rem;
  }
  .room-search {
    min-width: 6rem;
  }
}
</style>

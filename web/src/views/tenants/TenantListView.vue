<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useTaskRows } from '@/composables/useTaskRows'
import { listTenants, saveTenant } from '@/api/tenants'
import { listRooms } from '@/api/rooms'
import { useUnits } from '@/stores/units'
import { errorMessage, formatMoney, shanghaiDate } from '@/utils/format'
import { leaseTitle, rentStatus, paymentLabel } from '@/utils/tenants'
import type { Tenant, TenantAction } from '@/types/tenants'
import type { Room } from '@/types/rooms'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import TenantProfile from '@/components/tenants/TenantProfile.vue'
import CheckoutForm from '@/components/tenants/CheckoutForm.vue'
import LeaseAccountPanel from '@/components/bills/LeaseAccountPanel.vue'
import TenantForm from '@/components/tenants/TenantForm.vue'

const route = useRoute()
const router = useRouter()
const { selectedUnitId, selectedUnit, can, loadUnits } = useUnits()
const manage = computed(() => can('tenant.manage'))
const canRegister = computed(() => manage.value && can('room.view'))
const today = shanghaiDate()
const tenants = shallowRef<Tenant[]>([])
const rooms = shallowRef<Room[]>([])
const loading = shallowRef(false)
const loadError = shallowRef('')
const saving = shallowRef(false)
const saveError = shallowRef('')
const search = shallowRef('')
const filter = shallowRef(route.query.expiring === '1' ? 'expiring' : 'active')
const chosen = shallowRef<Tenant>()
const opened = shallowRef(false)
const action = shallowRef<TenantAction['type'] | 'profile' | 'checkout' | 'account'>('profile')
const titles = {
  profile: '租客详情',
  account: '租约账目',
  create: '登记入住',
  edit: '编辑租客资料',
  terms: '调整租金与收费',
  renew: '办理续租',
  checkout: '办理退租',
}
const reload = shallowRef(0)
const pending = useTaskRows(
  'checkout',
  () => (can('rent_bill.view') ? selectedUnitId.value : undefined),
  reload,
)
const pendingIDs = computed(() => new Set(pending.value?.map((t) => t.tenant_id)))
const records = computed(() =>
  tenants.value.map((tenant) => ({
    tenant,
    label: tenant.name || leaseTitle(tenant),
    status: rentStatus(tenant, today),
  })),
)
const active = computed(() => records.value.filter((row) => !row.tenant.checkout_date))
const expiring = computed(() => active.value.filter((row) => row.status.expiring))
const archived = computed(() => records.value.filter((row) => row.tenant.checkout_date).reverse())
const tabs = computed(() => [
  { key: 'active', label: '在住', list: active.value },
  { key: 'expiring', label: '到期提醒', list: expiring.value },
  { key: 'archived', label: '已退租', list: archived.value },
  ...(pending.value
    ? [
        {
          key: 'pending',
          label: '退租未结',
          list: archived.value.filter((row) => pendingIDs.value.has(row.tenant.id)),
        },
      ]
    : []),
])
const visible = computed(() => {
  const rows = tabs.value.find((t) => t.key === filter.value)?.list ?? []
  const term = search.value.trim().toLowerCase()
  return rows.filter(({ tenant: t }) =>
    [t.name, t.phone, t.room_no].some((v) => v.toLowerCase().includes(term)),
  )
})
const available = computed(() => {
  const occupied = new Set(active.value.map(({ tenant }) => tenant.room_id))
  return rooms.value.filter((room) => !occupied.has(room.id))
})
const initialRoom = shallowRef<number>()
const page = shallowRef(1)
const pageSize = 20
const rows = computed(() => visible.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const lastPage = computed(() => Math.max(1, Math.ceil(visible.value.length / pageSize)))
watch([search, filter], () => {
  page.value = 1
})

watch(
  [selectedUnitId, reload, canRegister],
  async ([id], [previous], onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    if (previous !== id) {
      tenants.value = []
      rooms.value = []
      opened.value = false
      search.value = ''
      page.value = 1
      initialRoom.value = undefined
    }
    if (!id) return
    loading.value = true
    loadError.value = ''
    try {
      const [list, options] = await Promise.all([
        listTenants(id, controller.signal),
        canRegister.value ? listRooms(id) : Promise.resolve([]),
      ])
      if (controller.signal.aborted) return
      tenants.value = list
      rooms.value = options
      page.value = Math.min(lastPage.value, page.value)
      if (route.query.tenant_id && Number(route.query.unit_id) === id) {
        const t = list.find((v) => v.id === Number(route.query.tenant_id))
        if (t) {
          filter.value = t.checkout_date ? 'archived' : 'active'
          open('profile', t)
        }
        void router.replace({ query: { ...route.query, tenant_id: undefined, room_id: undefined } })
      } else if (
        canRegister.value &&
        route.query.new === '1' &&
        (!route.query.unit_id || Number(route.query.unit_id) === id)
      ) {
        const target = available.value.find((room) => room.id === Number(route.query.room_id))
        if (route.query.room_id && !target) ElMessage.warning('该房间已登记租客或不在当前房源中')
        else open('create', undefined, target?.id)
        void router.replace({ query: { ...route.query, new: undefined, room_id: undefined } })
      } else if (
        route.query.room_id &&
        (!route.query.unit_id || Number(route.query.unit_id) === id)
      ) {
        const record = list.find(
          (t) => t.room_id === Number(route.query.room_id) && !t.checkout_date,
        )
        if (record) open('profile', record)
        else ElMessage.warning('该房间目前没有在住租约')
        void router.replace({ query: { ...route.query, room_id: undefined } })
      }
    } catch (cause) {
      if (!controller.signal.aborted) {
        loadError.value = errorMessage(cause)
        opened.value = false
      }
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)

function open(value: typeof action.value, tenant?: Tenant, room?: number) {
  initialRoom.value = room
  chosen.value = tenant
  saveError.value = ''
  action.value = value
  opened.value = true
}

async function submit(change: TenantAction) {
  const id = selectedUnitId.value
  if (saving.value || !id || !manage.value) return
  saving.value = true
  saveError.value = ''
  try {
    const saved = await saveTenant(id, chosen.value?.id, change)
    void loadUnits()
    if (id !== selectedUnitId.value) return
    ElMessage.success(
      change.type !== 'create'
        ? '租约已保存'
        : change.body.collect_on_check_in
          ? '已入住，首期账单已生成并登记收款'
          : '已入住，首期账单已生成',
    )
    filter.value = 'active'
    open('profile', saved)
    search.value = ''
    reload.value++
  } catch (cause) {
    if (id === selectedUnitId.value) saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
function onCheckout() {
  opened.value = false
  filter.value = 'archived'
  search.value = ''
  reload.value++
  void loadUnits()
  ElMessage.success('已保存退租结算记录')
}
</script>

<template>
  <PageHeader title="租客管理">
    <template #actions>
      <el-button
        v-if="canRegister"
        type="primary"
        :disabled="loading || !!loadError"
        @click="open('create')"
        ><AppIcon name="plus" :size="18" />登记入住</el-button
      >
    </template>
  </PageHeader>
  <div class="toolbar filters">
    <div class="segmented" role="group" aria-label="租约状态">
      <button
        v-for="tab in tabs"
        :key="tab.key"
        :aria-pressed="filter === tab.key"
        @click="filter = tab.key"
      >
        {{ tab.label }} {{ tab.list.length }}
      </button>
    </div>
    <el-input v-model="search" clearable placeholder="搜索姓名、电话或房号" aria-label="搜索租客">
      <template #prefix><AppIcon name="search" :size="18" /></template>
    </el-input>
    <button class="icon-button" :disabled="loading" aria-label="刷新租客" @click="reload++">
      <AppIcon name="refresh" :size="18" />
    </button>
  </div>
  <p v-if="filter === 'expiring'" class="hint note">
    显示已到期且未退租，以及未来 30 天内到期的租约。到期后需手动确认续租或退租。
  </p>
  <p v-if="manage && !canRegister" class="hint note">登记入住还需要房间查看权限。</p>
  <AsyncState
    :loading="loading"
    :has-content="!!rows.length"
    :error="loadError"
    :empty="!rows.length"
    :empty-title="
      search
        ? '没有匹配的租客'
        : filter === 'active'
          ? '还没有在住租约'
          : filter === 'expiring'
            ? '近期没有租约到期'
            : '没有退租记录'
    "
    :empty-description="
      search
        ? '试试房间号或电话尾号。'
        : filter === 'active'
          ? '登记入住时可以只填租约，姓名和电话可随时补录。'
          : '可切换到在住列表查看其他租约。'
    "
    @retry="reload++"
  >
    <template #empty>
      <button v-if="search" class="btn" @click="search = ''">清除搜索</button>
      <button
        v-else-if="filter === 'active' && canRegister"
        class="btn btn-primary"
        @click="open('create')"
      >
        登记第一份租约
      </button>
    </template>
    <section class="panel directory" aria-label="租约列表">
      <article v-for="{ tenant: t, label, status } in rows" :key="t.id" class="tenant-row">
        <button class="contact" @click="open('profile', t)">
          <span
            class="symbol"
            :class="['tone-blue', 'tone-green', 'tone-purple', 'tone-orange'][t.id % 4]"
          >
            <template v-if="t.name">{{ Array.from(t.name)[0] }}</template>
            <AppIcon v-else name="door" />
          </span>
          <span>
            <strong>{{ label }}</strong>
            <small v-if="t.phone">{{ t.phone }}</small>
          </span>
        </button>
        <div class="room">
          <b>{{ t.name ? t.room_no : '月租金' }}</b
          ><small
            >{{ formatMoney(t.monthly_rent) }} · {{ paymentLabel(t.rent_payment_months) }}</small
          >
        </div>
        <div class="term">
          <span v-if="pendingIDs.has(t.id)" class="badge tone-orange">退租未结</span>
          <span v-else class="badge" :class="'tone-' + status.tone">{{ status.label }}</span>
          <small>{{
            t.checkout_date ? t.checkout_date + ' 退租' : t.start_date + ' 至 ' + t.end_date
          }}</small>
        </div>
        <div class="actions compact">
          <button
            v-if="manage && !t.checkout_date && status.expiring"
            class="text-link"
            @click="open('renew', t)"
          >
            续租
          </button>
          <button
            class="text-link"
            :aria-label="'查看' + label + '的租约'"
            @click="open('profile', t)"
          >
            详情 <AppIcon name="chevron-right" :size="15" />
          </button>
        </div>
      </article>
    </section>
    <div v-if="lastPage > 1" class="pagination-actions">
      <button class="btn" :disabled="page <= 1" @click="page--">上一页</button>
      <span>{{ page }} / {{ lastPage }}</span>
      <button class="btn" :disabled="page >= lastPage" @click="page++">下一页</button>
    </div>
  </AsyncState>
  <AppDialog
    v-model="opened"
    :title="titles[action] + ' · ' + selectedUnit?.name"
    width="570px"
    :show-close="!saving"
    :close-on-press-escape="!saving"
  >
    <TenantProfile
      v-if="action === 'profile' && chosen"
      :tenant="chosen"
      :manage="manage"
      :allow-price="can('room.manage')"
      :view-bills="can('rent_bill.view')"
      :owner="!!selectedUnit?.is_owner"
      @action="open($event, chosen)"
      @busy="saving = $event"
      @changed="reload++"
    />
    <div v-else-if="action === 'create' && !available.length" class="stack">
      <p>
        {{
          rooms.length
            ? '每个房间都有在住租客。请先办理退租或新增房间。'
            : '请先在该房源下添加房间。'
        }}
      </p>
      <RouterLink v-if="can('room.manage')" class="btn btn-primary" to="/rooms?new=1"
        >新增房间</RouterLink
      >
    </div>
    <CheckoutForm
      v-else-if="action === 'checkout' && chosen && selectedUnit"
      :tenant="chosen"
      :owner="selectedUnit.is_owner"
      :allow-readings="can('meter_reading.manage')"
      @cancel="open('profile', chosen)"
      @saved="onCheckout"
    />
    <LeaseAccountPanel
      v-else-if="action === 'account' && chosen && selectedUnit"
      :unit-id="selectedUnit.id"
      :tenant-id="chosen.id"
      @busy="saving = $event"
      @changed="reload++"
    />
    <TenantForm
      v-else-if="
        opened &&
        (action === 'create' || action === 'edit' || action === 'renew' || action === 'terms')
      "
      :key="action"
      :action="action"
      :tenant="chosen"
      :rooms="available"
      :initial-room="initialRoom"
      :allow-price="can('room.manage')"
      :owner="!!selectedUnit?.is_owner"
      :allow-collect="
        can('rent_bill.view') && (can('rent_bill.collect') || can('rent_bill.manage'))
      "
      :unit-id="selectedUnitId ?? 0"
      :allow-readings="can('meter_reading.manage')"
      :saving="saving"
      :error="saveError"
      @save="submit"
      @cancel="opened = false"
    />
  </AppDialog>
</template>

<style scoped>
.filters .segmented {
  flex-wrap: wrap;
  gap: 0.3rem;
}
.filters .el-input {
  width: min(17rem, 100%);
  margin-left: auto;
}
.filters .icon-button {
  background: var(--surface);
}
.note {
  margin-bottom: 1rem;
}
.directory {
  padding-block: 0.25rem;
}
.tenant-row {
  display: grid;
  grid-template-columns: 1fr 0.8fr 1.15fr auto;
  gap: 1rem;
  align-items: center;
  padding: 1.16rem 0;
  min-width: 0;
}
.tenant-row + .tenant-row {
  border-top: 1px solid var(--hairline);
}
.contact {
  display: flex;
  align-items: center;
  text-align: left;
  gap: 0.8rem;
}
.contact:hover strong {
  color: var(--accent);
}
.contact,
.room,
.term {
  min-width: 0;
  overflow-wrap: anywhere;
}
.contact .symbol {
  border-radius: 50%;
  font-weight: 600;
}
.tenant-row small {
  display: block;
  margin-top: 0.25rem;
  color: var(--text-secondary);
  font-size: 0.83rem;
}
.tenant-row .text-link {
  min-height: 2.65rem;
}
.pagination-actions {
  margin-top: 1rem;
  justify-content: center;
}
@media (max-width: 940px) {
  .filters .segmented {
    flex-wrap: wrap;
    gap: 0.3rem;
  }
  .filters .el-input {
    flex: 1;
    min-width: 11rem;
  }
  .tenant-row {
    grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
    gap: 0.85rem;
  }
  .room {
    text-align: right;
  }
}
@media (max-width: 420px) {
  .tenant-row {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0.5rem;
  }
  .contact .symbol {
    display: none;
  }
  .room {
    max-width: 8rem;
  }
  .term small {
    font-size: 0.75rem;
  }
}
</style>

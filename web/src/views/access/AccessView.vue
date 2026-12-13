<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppDialog from '@/components/common/AppDialog.vue'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import RolesPanel from '@/components/access/RolesPanel.vue'
import PermissionCatalog from '@/components/access/PermissionCatalog.vue'
import UnitGrantsPanel from '@/components/access/UnitGrantsPanel.vue'
import * as accessApi from '@/api/access'
import { useUnits } from '@/stores/units'
import { useSession } from '@/stores/session'
import { errorMessage } from '@/utils/format'
import { isAccountId } from '@/utils/accessValidation'
import type {
  BindingAction,
  Permission,
  PermissionGroup,
  PermissionGroupInput,
  Role,
  RoleInput,
  UnitGrant,
} from '@/types/access'

const { units, selectedUnitId, selectedUnit, error: unitsError, loadUnits } = useUnits()
const { isSuperAdmin, session } = useSession()
const route = useRoute()
const router = useRouter()
function chooseUnit(id?: number) {
  selectedUnitId.value = id
  if (route.query.unit_id) void router.replace({ query: { ...route.query, unit_id: id } })
}
const activeTab = ref(route.query.grants === '1' ? 'grants' : 'roles')
const assignRole = ref<Role>()
const animateTabs = ref(false)
const roles = ref<Role[]>([])
const groups = ref<PermissionGroup[]>([])
const permissions = ref<Permission[]>([])
const grants = ref<UnitGrant[]>([])
const rolesLoading = ref(false)
const groupsLoading = ref(false)
const permissionsLoading = ref(false)
const grantsLoading = ref(false)
const rolesError = ref('')
const groupsError = ref('')
const permissionsError = ref('')
const grantsError = ref('')
const actionError = ref('')
const busy = ref(false)
const roleVersion = ref(0)
const catalogVersion = ref(0)
const grantVersion = ref(0)
const grantOffset = ref(0)
const grantHasNext = ref(false)
const grantAccountFilter = ref('')
const grantStatusFilter = ref('active')
const deletingRole = ref<Role | null>(null)
const revokingGrant = ref<UnitGrant | null>(null)
let rolesRequest = 0
let groupsRequest = 0
let permissionsRequest = 0
let grantsRequest = 0
let disposed = false

async function loadRoles() {
  const sequence = ++rolesRequest
  rolesLoading.value = true
  rolesError.value = ''
  try {
    const result = await accessApi.listRoles()
    if (sequence === rolesRequest && !disposed) roles.value = result
  } catch (error) {
    if (sequence === rolesRequest && !disposed) rolesError.value = errorMessage(error)
  } finally {
    if (sequence === rolesRequest && !disposed) rolesLoading.value = false
  }
}
async function loadGroups() {
  const sequence = ++groupsRequest
  groupsLoading.value = true
  groupsError.value = ''
  try {
    const result = await accessApi.listPermissionGroups()
    if (sequence === groupsRequest && !disposed) groups.value = result
  } catch (error) {
    if (sequence === groupsRequest && !disposed) groupsError.value = errorMessage(error)
  } finally {
    if (sequence === groupsRequest && !disposed) groupsLoading.value = false
  }
}
async function loadPermissions() {
  const sequence = ++permissionsRequest
  permissionsLoading.value = true
  permissionsError.value = ''
  try {
    const result = await accessApi.listPermissions()
    if (sequence === permissionsRequest && !disposed) permissions.value = result
  } catch (error) {
    if (sequence === permissionsRequest && !disposed)
      permissionsError.value = errorMessage(error)
  } finally {
    if (sequence === permissionsRequest && !disposed) permissionsLoading.value = false
  }
}
async function loadGrants() {
  const sequence = ++grantsRequest
  const unitId = selectedUnitId.value
  grants.value = []
  grantsError.value = ''
  grantHasNext.value = false
  if (!unitId || !selectedUnit.value?.is_owner) {
    grantsLoading.value = false
    return
  }
  grantsLoading.value = true
  try {
    const result = await accessApi.listUnitGrants(unitId, {
      account_id: grantAccountFilter.value || undefined,
      status: grantStatusFilter.value || undefined,
      limit: 21,
      offset: grantOffset.value,
    })
    if (sequence === grantsRequest && !disposed) {
      grants.value = result.slice(0, 20)
      grantHasNext.value = result.length > 20
    }
  } catch (error) {
    if (sequence === grantsRequest && !disposed) grantsError.value = errorMessage(error)
  } finally {
    if (sequence === grantsRequest && !disposed) grantsLoading.value = false
  }
}
async function initializeUnits() {
  try {
    await loadUnits()
    if (!disposed) {
      if (unitsError.value) grantsError.value = unitsError.value
      else await loadGrants()
    }
  } catch (error) {
    if (!disposed) grantsError.value = errorMessage(error)
  }
}
async function saveRole(id: number | null, value: RoleInput) {
  if (busy.value || !value.name.trim()) return
  busy.value = true
  actionError.value = ''
  try {
    if (id) await accessApi.updateRole(id, value)
    else await accessApi.createRole(value)
    roleVersion.value++
    ElMessage.success('角色已保存')
    await Promise.all([loadRoles(), loadGrants()])
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    busy.value = false
  }
}
async function removeRole() {
  if (busy.value || !deletingRole.value) return
  busy.value = true
  actionError.value = ''
  try {
    await accessApi.deleteRole(deletingRole.value.id)
    deletingRole.value = null
    ElMessage.success('角色已删除')
    await loadRoles()
    await loadGrants()
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    busy.value = false
  }
}
function startGrant(role: Role) {
  if (!units.value.some((unit) => unit.is_owner)) {
    ElMessage.info('请先添加自己的房源，再分配角色')
    return
  }
  activeTab.value = 'grants'
  assignRole.value = role
}

async function createGroup(value: PermissionGroupInput) {
  if (busy.value || !value.code.trim() || !value.name.trim()) return
  busy.value = true
  actionError.value = ''
  try {
    await accessApi.createPermissionGroup(value)
    catalogVersion.value++
    ElMessage.success('权限组已创建')
    await loadGroups()
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    busy.value = false
  }
}
async function bindGroupPermissions(id: number, codes: string[], action: BindingAction) {
  if (busy.value || !codes.length) return
  busy.value = true
  actionError.value = ''
  try {
    await accessApi.changeGroupPermissions(id, codes, action)
    catalogVersion.value++
    ElMessage.success(action === 'add' ? '所选权限已添加' : '所选权限已移除')
    await loadGroups()
    if (groupsError.value) ElMessage.warning('权限已调整，权限组列表刷新失败，请重试')
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    busy.value = false
  }
}
async function grant(unitId: number, accountId: string, roleIds: number[]) {
  if (
    busy.value ||
    !unitId ||
    !units.value.some((unit) => unit.id === unitId && unit.is_owner) ||
    !isAccountId(accountId) ||
    !roleIds.length
  )
    return
  busy.value = true
  actionError.value = ''
  try {
    await accessApi.grantUnitRoles(unitId, accountId, roleIds)
    grantVersion.value++
    ElMessage.success('协作授权已添加')
    grantOffset.value = 0
    grantStatusFilter.value = 'active'
    grantAccountFilter.value = ''
    if (unitId === selectedUnitId.value) await loadGrants()
    else chooseUnit(unitId)
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    busy.value = false
  }
}
async function revoke() {
  const target = revokingGrant.value
  if (
    busy.value ||
    !target ||
    !selectedUnit.value?.is_owner ||
    selectedUnitId.value !== target.unit_id
  )
    return
  busy.value = true
  actionError.value = ''
  try {
    await accessApi.revokeUnitRoles(target.unit_id, target.account_id, [target.role_id])
    revokingGrant.value = null
    ElMessage.success('协作授权已撤销')
    if (grants.value.length === 1) grantOffset.value = Math.max(0, grantOffset.value - 20)
    await loadGrants()
  } catch (error) {
    actionError.value = errorMessage(error)
  } finally {
    busy.value = false
  }
}
function filterGrants(accountId: string, status: string) {
  grantAccountFilter.value = accountId
  grantStatusFilter.value = status
  grantOffset.value = 0
  void loadGrants()
}
function changePage(offset: number) {
  grantOffset.value = offset
  void loadGrants()
}
function closeConfirmation() {
  deletingRole.value = null
  revokingGrant.value = null
}
function selectTab(tab: string, event: MouseEvent) {
  animateTabs.value = event.detail > 0
  activeTab.value = tab
}
function navigateTabs(event: KeyboardEvent) {
  if (busy.value || !['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  const tabs = ['roles', 'grants', 'catalog']
  const index = tabs.indexOf(activeTab.value)
  const next =
    event.key === 'Home'
      ? 0
      : event.key === 'End'
        ? 2
        : (index + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length
  event.preventDefault()
  animateTabs.value = false
  activeTab.value = tabs[next] ?? 'roles'
  const container = event.currentTarget
  if (container instanceof HTMLElement) {
    container.querySelectorAll<HTMLButtonElement>('[role="tab"]')[next]?.focus()
  }
}
watch(selectedUnitId, () => {
  grantOffset.value = 0
  grantAccountFilter.value = ''
  grantStatusFilter.value = 'active'
  revokingGrant.value = null
  void loadGrants()
})
watch(activeTab, () => {
  actionError.value = ''
})
function reloadRoleOptions() {
  void loadRoles()
  void loadGroups()
}

onMounted(() => {
  reloadRoleOptions()
  void loadPermissions()
  void loadGrants()
})
onUnmounted(() => {
  disposed = true
})
</script>

<template>
  <div class="access-view">
    <PageHeader title="角色与授权">
      <template v-if="isSuperAdmin" #actions>
        <span class="badge" title="当前账号可管理全局权限目录">
          <AppIcon name="shield" :size="15" />
          超级管理员
        </span>
      </template>
    </PageHeader>
    <div class="segmented" role="tablist" aria-label="权限管理区域" @keydown="navigateTabs">
      <button
        id="roles-tab"
        role="tab"
        :aria-selected="activeTab === 'roles'"
        :tabindex="activeTab === 'roles' ? 0 : -1"
        aria-controls="roles-panel"
        :class="{ active: activeTab === 'roles' }"
        :disabled="busy"
        @click="selectTab('roles', $event)"
      >
        我的角色
      </button>
      <button
        id="grants-tab"
        role="tab"
        :aria-selected="activeTab === 'grants'"
        :tabindex="activeTab === 'grants' ? 0 : -1"
        aria-controls="grants-panel"
        :class="{ active: activeTab === 'grants' }"
        :disabled="busy"
        @click="selectTab('grants', $event)"
      >
        房源授权
      </button>
      <button
        id="catalog-tab"
        role="tab"
        :aria-selected="activeTab === 'catalog'"
        :tabindex="activeTab === 'catalog' ? 0 : -1"
        aria-controls="catalog-panel"
        :class="{ active: activeTab === 'catalog' }"
        :disabled="busy"
        @click="selectTab('catalog', $event)"
      >
        权限目录
      </button>
    </div>
    <div
      v-show="activeTab === 'roles'"
      id="roles-panel"
      class="access-panel"
      :class="{ 'access-panel-animated': animateTabs }"
      :inert="activeTab !== 'roles'"
      :aria-hidden="activeTab !== 'roles'"
      role="tabpanel"
      aria-labelledby="roles-tab"
    >
      <RolesPanel
        :roles="roles"
        :groups="groups"
        :loading="rolesLoading || groupsLoading"
        :error="rolesError || groupsError"
        :busy="busy"
        :action-error="actionError"
        :saved-version="roleVersion"
        @retry="reloadRoleOptions"
        @save="saveRole"
        @assign="startGrant"
        @remove="
          (role) => {
            actionError = ''
            deletingRole = role
          }
        "
        @clear-error="actionError = ''"
      />
    </div>
    <div
      v-show="activeTab === 'grants'"
      id="grants-panel"
      class="access-panel"
      :class="{ 'access-panel-animated': animateTabs }"
      :inert="activeTab !== 'grants'"
      :aria-hidden="activeTab !== 'grants'"
      role="tabpanel"
      aria-labelledby="grants-tab"
    >
      <UnitGrantsPanel
        :assign-role="assignRole"
        :groups="groups"
        :owner-id="session?.account.ID"
        @assigned="assignRole = undefined"
        :units="units"
        :unit-id="selectedUnitId"
        :roles="roles"
        :grants="grants"
        :loading="grantsLoading"
        :error="grantsError"
        :busy="busy"
        :action-error="actionError"
        :saved-version="grantVersion"
        :offset="grantOffset"
        :has-next="grantHasNext"
        @select-unit="chooseUnit"
        @retry="initializeUnits"
        @filter="filterGrants"
        @page="changePage"
        @grant="grant"
        @revoke="
          (item) => {
            actionError = ''
            revokingGrant = item
          }
        "
        @clear-error="actionError = ''"
      />
    </div>
    <div
      v-show="activeTab === 'catalog'"
      id="catalog-panel"
      class="access-panel"
      :class="{ 'access-panel-animated': animateTabs }"
      :inert="activeTab !== 'catalog'"
      :aria-hidden="activeTab !== 'catalog'"
      role="tabpanel"
      aria-labelledby="catalog-tab"
    >
      <PermissionCatalog
        :admin="isSuperAdmin"
        :groups="groups.filter((group) => !group.builtin)"
        :permissions="permissions"
        :groups-loading="groupsLoading"
        :groups-error="groupsError"
        :permissions-loading="permissionsLoading"
        :permissions-error="permissionsError"
        :busy="busy"
        :action-error="actionError"
        :saved-version="catalogVersion"
        @retry-groups="loadGroups"
        @retry-permissions="loadPermissions"
        @create-group="createGroup"
        @bind="bindGroupPermissions"
        @clear-error="actionError = ''"
      />
    </div>

    <AppDialog
      :model-value="!!deletingRole || !!revokingGrant"
      :title="deletingRole ? '删除角色' : '撤销协作授权'"
      width="460px"
      :close-on-click-modal="false"
      :show-close="!busy"
      :close-on-press-escape="!busy"
      @update:model-value="
        (value) => {
          if (!value) {
            deletingRole = null
            revokingGrant = null
          }
        }
      "
    >
      <p v-if="deletingRole">
        确认删除“{{ deletingRole.name }}”？使用此角色的协作者将失去对应权限。
      </p>
      <p v-else-if="revokingGrant">
        撤销后，账号 {{ revokingGrant?.account_id }} 将失去“{{
          revokingGrant?.role?.name ?? `角色 #${revokingGrant?.role_id}`
        }}”在此房源的访问权限。
      </p>
      <p v-if="actionError" class="form-error" role="alert">
        {{ actionError }}
      </p>
      <template #footer>
        <button class="btn btn-secondary" :disabled="busy" @click="closeConfirmation">
          取消
        </button>
        <button
          class="btn btn-danger"
          :disabled="busy"
          @click="deletingRole ? removeRole() : revoke()"
        >
          {{ busy ? '正在处理…' : '确认' }}
        </button>
      </template>
    </AppDialog>
  </div>
</template>

<style scoped>
.access-view {
  min-width: 0;
}
.segmented {
  margin-bottom: 1.4rem;
}
.access-panel {
  min-width: 0;
}
.access-panel-animated {
  transition: opacity var(--motion-fast) var(--ease-out);
}
@starting-style {
  .access-panel-animated {
    opacity: 0;
  }
}
p {
  overflow-wrap: anywhere;
}
</style>

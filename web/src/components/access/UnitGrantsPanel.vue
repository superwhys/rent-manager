<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import AppDialog from '@/components/common/AppDialog.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import type { Role, UnitGrant, PermissionGroup } from '@/types/access'
import type { Unit } from '@/types/units'
import { isAccountId, rolePermissions } from '@/utils/accessValidation'

const props = defineProps<{
  assignRole?: Role
  ownerId?: string
  groups: PermissionGroup[]
  units: Unit[]
  unitId?: number
  grants: UnitGrant[]
  roles: Role[]
  loading: boolean
  error: string
  busy: boolean
  actionError: string
  savedVersion: number
  offset: number
  hasNext: boolean
}>()
const emit = defineEmits<{
  selectUnit: [id: number | undefined]
  filter: [accountId: string, status: string]
  page: [offset: number]
  assigned: []
  grant: [unitId: number, accountId: string, roleIds: number[]]
  revoke: [grant: UnitGrant]
  retry: []
  clearError: []
}>()
const showGrant = ref(false)
const accountId = ref('')
const roleIds = ref<number[]>([])
const filters = reactive({ accountId: '', status: 'active' })
const filterError = ref('')
const selectedUnit = computed(() => props.units.find((unit) => unit.id === props.unitId))
const ownerUnits = computed(() => props.units.filter((unit) => unit.is_owner))
const targetUnit = ref<number>()
const validAccount = computed(
  () => isAccountId(accountId.value.trim()) && accountId.value.trim() !== props.ownerId,
)
const preview = computed(() =>
  rolePermissions(
    props.roles.filter((role) => roleIds.value.includes(role.id)),
    props.groups,
  ),
)
const activeRoles = computed(() => props.roles.filter((role) => role.is_active))

function filter() {
  const id = filters.accountId.trim()
  if (id && !isAccountId(id)) {
    filterError.value = '请输入 64 位小写十六进制账号 ID。'
    return
  }
  filterError.value = ''
  emit('filter', id, filters.status)
}
function openGrant(role?: Role) {
  targetUnit.value = selectedUnit.value?.is_owner ? props.unitId : ownerUnits.value[0]?.id
  emit('clearError')
  accountId.value = ''
  roleIds.value = role ? [role.id] : []
  showGrant.value = true
}
function grant() {
  if (!validAccount.value || !roleIds.value.length || props.busy || !targetUnit.value) return
  emit('grant', targetUnit.value, accountId.value.trim(), [...roleIds.value])
}
watch(
  () => props.assignRole,
  (role) => {
    if (!role) return
    openGrant(role)
    emit('assigned')
  },
)
watch(
  () => props.savedVersion,
  () => {
    showGrant.value = false
    filters.accountId = ''
    filters.status = 'active'
  },
)
watch(
  () => props.unitId,
  () => {
    showGrant.value = false
    filters.accountId = ''
    filters.status = 'active'
    filterError.value = ''
  },
)
</script>

<template>
  <section class="panel grants-panel">
    <div class="toolbar grants-heading">
      <div>
        <h2>房源授权</h2>
        <p class="muted">同一个人在不同房源可以有不同角色，撤销一个角色不会移除其他角色。</p>
      </div>
      <button
        class="btn btn-primary"
        :disabled="busy || !ownerUnits.length"
        @click="openGrant()"
      >
        <AppIcon name="plus" :size="18" />添加授权
      </button>
    </div>
    <form class="grant-filters" @submit.prevent="filter">
      <label class="field">
        <span>管理房源</span>
        <el-select
          :model-value="unitId"
          size="large"
          placeholder="选择一个房源"
          :disabled="busy"
          @update:model-value="(value) => emit('selectUnit', value)"
        >
          <el-option v-for="unit in units" :key="unit.id" :value="unit.id" :label="unit.name" />
        </el-select>
      </label>
      <label class="field account-filter">
        <span>账号 ID</span>
        <input v-model="filters.accountId" placeholder="全部协作者" :disabled="busy" />
      </label>
      <label class="field">
        <span>授权状态</span>
        <el-select
          v-model="filters.status"
          :disabled="busy"
          :empty-values="[null, undefined]"
          aria-label="授权状态"
        >
          <el-option value="active" label="有效" />
          <el-option value="disabled" label="已停用" />
          <el-option value="" label="全部状态" />
        </el-select>
      </label>
      <button
        class="btn btn-secondary"
        type="submit"
        :disabled="busy || loading || !selectedUnit?.is_owner"
      >
        筛选
      </button>
    </form>
    <p v-if="filterError" class="form-error" role="alert">{{ filterError }}</p>
    <div v-if="selectedUnit && !selectedUnit.is_owner" class="ownership-note">
      仅房源所有者可以查看和管理协作授权。
    </div>
    <AsyncState
      v-else
      :loading="loading"
      :error="error"
      :empty="!grants.length"
      :empty-title="unitId ? '暂无协作授权' : '先选择一个房源'"
      :empty-description="
        unitId
          ? '你拥有自己的房源；需要协作时，再为其他账号添加授权。'
          : '创建房源后，就可以在这里管理协作权限。'
      "
      @retry="emit('retry')"
    >
      <div class="grant-list">
        <article v-for="item in grants" :key="item.id" class="grant-row">
          <div class="grant-info">
            <h3>{{ item.role?.name ?? `角色 #${item.role_id}` }}</h3>
            <code>{{ item.account_id }}</code>
            <p v-if="item.role && item.status === 'active'" class="hint">
              {{ rolePermissions([item.role], groups).join('、') || '当前没有生效的业务权限' }}
            </p>
          </div>
          <span class="badge">{{
            item.status === 'active'
              ? item.role?.is_active
                ? '有效授权'
                : '角色停用'
              : '已撤销'
          }}</span>
          <button
            class="btn btn-danger"
            :disabled="busy || item.status !== 'active'"
            @click="emit('revoke', item)"
          >
            撤销授权
          </button>
        </article>
      </div>
    </AsyncState>
    <div v-if="offset || hasNext" class="pagination">
      <button
        class="btn btn-secondary"
        :disabled="loading || busy || !offset"
        @click="emit('page', Math.max(0, offset - 20))"
      >
        上一页
      </button>
      <span class="muted">第 {{ Math.floor(offset / 20) + 1 }} 页</span>
      <button
        class="btn btn-secondary"
        :disabled="loading || busy || !hasNext"
        @click="emit('page', offset + 20)"
      >
        下一页
      </button>
    </div>
    <p v-if="actionError && !showGrant" class="form-error" role="alert">
      {{ actionError }}
    </p>
  </section>

  <AppDialog
    v-model="showGrant"
    title="添加协作授权"
    width="540px"
    :close-on-click-modal="false"
    :show-close="!busy"
    :close-on-press-escape="!busy"
  >
    <form class="grant-form" @submit.prevent="grant">
      <div class="field">
        <span>授权房源</span>
        <el-select v-model="targetUnit" aria-label="授权房源" :disabled="busy">
          <el-option
            v-for="unit in ownerUnits"
            :key="unit.id"
            :value="unit.id"
            :label="unit.name"
          />
        </el-select>
      </div>
      <label class="field">
        <span>协作者账号 ID</span>
        <input
          v-model="accountId"
          required
          autocomplete="off"
          placeholder="粘贴协作者的账号 ID"
          :disabled="busy"
        />
        <small :class="accountId && !validAccount ? 'form-error' : 'muted'">{{
          accountId.trim() === ownerId
            ? '无法给自己授权。'
            : '请协作者在「账号设置」复制 64 位账号 ID。'
        }}</small>
      </label>
      <div class="field">
        <span>授予角色</span>
        <div class="role-options">
          <label v-for="role in activeRoles" :key="role.id">
            <input v-model="roleIds" type="checkbox" :value="role.id" :disabled="busy" />{{
              role.name
            }}
          </label>
        </div>
      </div>
      <div v-if="roleIds.length" class="preview">
        <strong>本次授予 {{ preview.length }} 项权限</strong>
        <p class="hint">{{ preview.join('、') || '仅能看到房源名称' }}</p>
      </div>
      <p v-if="!activeRoles.length" class="muted">请先在“我的角色”中新建并启用角色。</p>
      <p v-if="actionError" class="form-error" role="alert">
        {{ actionError }}
      </p>
      <div class="dialog-actions">
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="busy"
          @click="showGrant = false"
        >
          取消
        </button>
        <button
          type="submit"
          class="btn btn-primary"
          :disabled="busy || !validAccount || !targetUnit || !roleIds.length"
        >
          {{ busy ? '正在授权…' : '确认授权' }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>

<style scoped>
.grants-heading {
  justify-content: space-between;
}
.grants-heading p {
  font-size: 0.88rem;
  margin-top: 0.4rem;
}
.grant-filters {
  display: flex;
  align-items: flex-end;
  gap: 0.75rem;
  flex-wrap: wrap;
  margin: 1.4rem 0;
}
.grant-filters .field {
  flex: 1 1 10rem;
}
.grant-filters .account-filter {
  flex: 1.5 1 15rem;
}
.grant-row {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding: 1.2rem 0;
  border-top: 1px solid var(--border);
}
.grant-info {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.grant-info code {
  display: block;
  word-break: break-all;
  font-size: 0.79rem;
  color: var(--text-secondary);
  margin: 0.38rem 0;
  user-select: all;
}
.grant-form {
  display: grid;
  gap: 1.1rem;
}
.ownership-note,
.preview {
  padding: 1rem;
  border-radius: 0.9rem;
  background: var(--accent-soft);
}
.preview p {
  margin-top: 0.3rem;
}
.role-options {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.55rem;
}
.role-options label {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  cursor: pointer;
  overflow-wrap: anywhere;
  background: var(--surface-secondary);
  border-radius: 0.8rem;
  padding: 0.65rem;
}
.role-options input {
  flex-shrink: 0;
}
.pagination {
  display: flex;
  gap: 0.75rem;
  flex-wrap: wrap;
  justify-content: center;
  align-items: center;
}
@media (max-width: 680px) {
  .grant-row {
    flex-wrap: wrap;
    justify-content: space-between;
  }
  .grant-info {
    flex: 1 1 100%;
  }
  .grant-filters .field {
    flex: 1 1 12rem;
  }
}
</style>

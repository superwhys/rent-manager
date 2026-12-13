<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import AsyncState from '@/components/common/AsyncState.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import type { PermissionGroup, Role, RoleInput } from '@/types/access'
import { effectiveCodes, togglePermission } from '@/utils/accessValidation'

const props = defineProps<{
  roles: Role[]
  groups: PermissionGroup[]
  loading: boolean
  error: string
  busy: boolean
  actionError: string
  savedVersion: number
}>()
const emit = defineEmits<{
  retry: []
  save: [id: number | null, value: RoleInput]
  remove: [role: Role]
  assign: [role: Role]
  clearError: []
}>()
const editing = shallowRef(false)
const selected = shallowRef<Role>()
const draft = reactive({
  name: '',
  active: true,
  codes: [] as string[],
  groupIDs: [] as number[],
})
const builtin = computed(() => props.groups.filter((group) => group.builtin && group.is_active))
const custom = computed(() => props.groups.filter((group) => !group.builtin))
const fromGroups = computed(() => effectiveCodes(custom.value, draft.groupIDs))
const presets = [
  { label: '抄表员', codes: ['meter_reading.manage'] },
  { label: '代收员', codes: ['room.view', 'rent_bill.collect'] },
  { label: '财务', codes: ['room.view', 'rent_bill.manage'] },
  {
    label: '租赁管家',
    codes: ['unit.view', 'room.manage', 'tenant.manage', 'meter_reading.manage'],
  },
  { label: '只读', codes: ['unit.view', 'room.view', 'room_type.view', 'meter_item.view'] },
]
const rows = [
  { name: '房源资料', view: 'unit.view', manage: 'unit.update' },
  { name: '房间', view: 'room.view', manage: 'room.manage' },
  { name: '租客与租约', view: 'tenant.view', manage: 'tenant.manage' },
  { name: '月度抄表', view: 'meter_reading.view', manage: 'meter_reading.manage' },
  { name: '租金账单', view: 'rent_bill.view', manage: 'rent_bill.manage' },
  { name: '房型目录', view: 'room_type.view' },
  { name: '收费项目录', view: 'meter_item.view' },
]
const allCodes = computed(() => new Set([...draft.codes, ...fromGroups.value]))
const canSave = computed(
  () => !props.loading && !props.busy && !props.error && builtin.value.length && draft.name.trim(),
)
const roleList = computed(() =>
  props.roles.map((role) => {
    const codes = effectiveCodes(props.groups, role.permission_group_ids)
    const scope = rows
      .filter((row) => codes.includes(row.view) || (row.manage && codes.includes(row.manage)))
      .map((row) => row.name + (row.manage && codes.includes(row.manage) ? ' · 管理' : ' · 查看'))
    if (codes.includes('rent_bill.collect') && !codes.includes('rent_bill.manage'))
      scope.push('代收账款')
    return { role, scope }
  }),
)

function edit(role?: Role) {
  emit('clearError')
  selected.value = role
  draft.name = role?.name ?? ''
  draft.active = role?.is_active ?? true
  const ids = role?.permission_group_ids ?? []
  draft.codes = effectiveCodes(builtin.value, ids)
  draft.groupIDs = ids.filter((id) => !builtin.value.some((g) => g.id === id))
  editing.value = true
}
function preset(item: (typeof presets)[number]) {
  draft.codes = item.codes.reduce<string[]>(
    (codes, code) => (codes.includes(code) ? codes : togglePermission(codes, code)),
    [],
  )
  if (!draft.name || presets.some((p) => p.label === draft.name)) draft.name = item.label
}
function save() {
  if (!canSave.value) return
  const ids = builtin.value
    .filter((g) => draft.codes.includes(g.permission_codes[0]))
    .map((g) => g.id)
  emit('save', selected.value?.id ?? null, {
    name: draft.name.trim(),
    is_default_owner: selected.value?.is_default_owner ?? false,
    is_active: draft.active,
    permission_group_ids: [...ids, ...draft.groupIDs],
  })
}
watch(
  () => props.savedVersion,
  () => {
    editing.value = false
  },
)
</script>

<template>
  <section>
    <div class="section-heading">
      <p class="muted">先设置角色的权限，再选择房源和协作者。</p>
      <button
        class="btn btn-primary"
        :disabled="busy || loading || !builtin.length"
        @click="edit()"
      >
        <AppIcon name="plus" :size="18" />新建角色
      </button>
    </div>
    <AsyncState
      :loading="loading"
      :error="error"
      :has-content="!!roles.length"
      :empty="!roles.length"
      empty-title="还没有协作角色"
      empty-description="可从抄表员、财务等常用角色开始，按需调整查看和管理权限。"
      @retry="emit('retry')"
    >
      <div class="role-list">
        <article v-for="{ role, scope } in roleList" :key="role.id" class="panel role-card">
          <div class="role-name">
            <span class="symbol" :class="role.is_active ? 'tone-blue' : 'tone-neutral'"
              ><AppIcon name="shield"
            /></span>
            <h2>{{ role.name }}</h2>
            <span v-if="!role.is_active" class="badge tone-neutral">停用</span>
          </div>
          <div class="scope">
            <span v-for="label in scope" :key="label" class="badge tone-neutral">{{ label }}</span>
            <span v-if="!scope.length" class="hint">仅可看到房源名称，尚未分配业务权限。</span>
          </div>
          <div class="actions">
            <button
              class="icon-button remove"
              :aria-label="'删除角色 ' + role.name"
              :disabled="busy"
              @click="emit('remove', role)"
            >
              <AppIcon name="trash" :size="18" />
            </button>
            <button class="btn" :disabled="busy || loading || !!error" @click="edit(role)">
              编辑权限
            </button>
            <button
              v-if="role.is_active"
              class="btn grant"
              :disabled="busy"
              @click="emit('assign', role)"
            >
              分配角色
            </button>
          </div>
        </article>
      </div>
    </AsyncState>

    <AppDialog
      v-model="editing"
      :title="selected ? '编辑角色权限' : '新建角色'"
      width="600px"
      :show-close="!busy"
      :close-on-press-escape="!busy"
    >
      <form class="stack" @submit.prevent="save">
        <label class="field"
          ><span>角色名称</span
          ><input
            v-model="draft.name"
            required
            maxlength="85"
            placeholder="例如抄表员"
            :disabled="busy"
        /></label>
        <div v-if="!selected" class="presets">
          <button
            v-for="item in presets"
            :key="item.label"
            type="button"
            class="badge"
            @click="preset(item)"
          >
            {{ item.label }}
          </button>
        </div>
        <div class="permissions">
          <div class="permission-row header">
            <span>权限范围</span><span>查看</span><span>管理</span>
          </div>
          <div v-for="row in rows" :key="row.view" class="permission-row">
            <span>{{ row.name }}</span>
            <label v-for="code in [row.view, row.manage]" :key="code || 'none'">
              <input
                v-if="code"
                type="checkbox"
                :aria-label="row.name + (code === row.view ? '查看' : '管理')"
                :checked="allCodes.has(code)"
                :disabled="busy || fromGroups.includes(code)"
                @change="draft.codes = togglePermission(draft.codes, code)"
              />
              <span v-else class="muted">—</span>
            </label>
          </div>
        </div>
        <el-checkbox
          :model-value="allCodes.has('rent_bill.collect') || allCodes.has('rent_bill.manage')"
          :disabled="
            busy || fromGroups.includes('rent_bill.collect') || allCodes.has('rent_bill.manage')
          "
          @change="draft.codes = togglePermission(draft.codes, 'rent_bill.collect')"
          >允许登记收款</el-checkbox
        >
        <p class="hint">
          勾选管理时会同时选中使用该功能所需的查看权限。房型和收费项由房东维护，租客资料包含联系电话，账单管理包含开单、收款和取消。代收员不能退款或处置押金。
        </p>
        <div v-if="custom.length" class="field">
          <span>附加权限组（选填）</span>
          <el-select
            v-model="draft.groupIDs"
            aria-label="附加权限组"
            multiple
            clearable
            placeholder="使用管理员预设的权限组"
          >
            <el-option
              v-for="group in custom"
              :key="group.id"
              :value="group.id"
              :label="group.name"
              :disabled="!group.is_active"
            />
          </el-select>
          <small v-if="draft.groupIDs.length"
            >权限组提供的权限已勾选。移除对应权限组后可单独调整。</small
          >
        </div>
        <div v-if="selected" class="between">
          <label class="switch"
            ><el-switch v-model="draft.active" aria-label="启用角色" />启用角色</label
          >
          <span class="hint">保存后，所有使用该角色的授权都会更新。</span>
        </div>
        <p v-if="actionError" class="form-error" role="alert">{{ actionError }}</p>
        <div class="dialog-actions">
          <span class="hint selected">{{ allCodes.size }} 项权限</span>
          <button type="button" class="btn" :disabled="busy" @click="editing = false">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="!canSave">
            {{ busy ? '正在保存…' : '保存角色' }}
          </button>
        </div>
      </form>
    </AppDialog>
  </section>
</template>

<style scoped>
.role-list {
  display: grid;
  gap: 1.1rem;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
}
.role-card {
  display: flex;
  flex-direction: column;
  gap: 1.15rem;
}
.role-name,
.scope,
.presets,
.switch {
  display: flex;
  align-items: center;
  gap: 0.65rem;
}
.role-name h2 {
  min-width: 0;
  flex: 1;
}
.scope,
.presets {
  flex-wrap: wrap;
  gap: 0.5rem;
}
.scope .badge {
  font-size: 0.78rem;
  font-weight: 460;
}
.role-card .actions {
  margin-top: auto;
  padding-top: 0.8rem;
  border-top: 1px solid var(--hairline);
}
.remove,
.selected {
  margin-right: auto;
}
.remove:hover {
  color: var(--danger);
  background: var(--red-soft);
}
.grant {
  background: var(--accent-soft);
  color: var(--accent);
  border-color: transparent;
}
.presets button {
  min-height: 2.25rem;
  padding-inline: 0.9rem;
}
.permissions {
  border: 1px solid var(--border);
  border-radius: 1rem;
  overflow: clip;
}
.permission-row {
  display: grid;
  grid-template-columns: 1fr 23% 23%;
  padding: 0 1rem;
  align-items: center;
  gap: 0.5rem;
  min-height: 2.65rem;
  font-size: 0.9rem;
}
.permission-row + .permission-row {
  border-top: 1px solid var(--hairline);
}
.permission-row label {
  display: grid;
  place-items: center;
  cursor: pointer;
  min-height: 2.65rem;
}
.header {
  background: var(--surface-secondary);
  font-weight: 550;
}
.header span:not(:first-child) {
  text-align: center;
}
@media (max-width: 460px) {
  .role-card .btn,
  .dialog-actions .btn {
    padding-inline: 0.75rem;
    font-size: 0.86rem;
  }
  .dialog-actions .selected {
    font-size: 0.77rem;
  }
}
</style>

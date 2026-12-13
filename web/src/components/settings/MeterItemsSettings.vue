<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import AppIcon from '@/components/common/AppIcon.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import { yuanToUnitPrice } from '@/utils/meterItemValidation'
import type { CalculationType, MeterItem, MeterItemInput } from '@/types/meterItems'

const props = defineProps<{
  items: MeterItem[]
  loading: boolean
  error: string
  busy: boolean
  actionError: string
  savedVersion: number
  offset: number
  hasNext: boolean
}>()
const emit = defineEmits<{
  retry: []
  page: [offset: number]
  save: [id: number | null, value: MeterItemInput]
  remove: [item: MeterItem]
  clearError: []
}>()
const opened = ref(false)
const editingId = ref<number | null>(null)
const draft = reactive({
  code: '',
  unit: '',
  unit_price: 0,
  calc_type: 'DIFFERENCE' as CalculationType,
  remark: '',
})
const calcTypeLabels: Record<CalculationType, string> = {
  DIFFERENCE: '差值计费',
  DIRECT: '直接计费',
  FIXED: '固定计费',
}
const isFixed = computed(() => draft.calc_type === 'FIXED')
const unitPrice = computed(() => yuanToUnitPrice(draft.unit_price, draft.calc_type))
const canSave = computed(
  () =>
    !props.busy &&
    !!draft.code.trim() &&
    (isFixed.value || !!draft.unit.trim()) &&
    unitPrice.value !== undefined &&
    [...draft.code.trim()].length <= 255 &&
    [...draft.unit.trim()].length <= 255,
)
const priceFormatter = new Intl.NumberFormat('zh-CN', {
  maximumFractionDigits: 6,
})
function edit(item?: MeterItem) {
  emit('clearError')
  editingId.value = item?.id ?? null
  Object.assign(draft, {
    code: item?.code ?? '',
    unit: item?.unit ?? '',
    unit_price: item ? item.unit_price / 100 : 0,
    calc_type: item?.calc_type ?? 'DIFFERENCE',
    remark: item?.remark ?? '',
  })
  opened.value = true
}
function save() {
  if (!canSave.value || unitPrice.value === undefined) return
  emit('save', editingId.value, {
    code: draft.code.trim(),
    unit: isFixed.value ? '月' : draft.unit.trim(),
    unit_price: unitPrice.value,
    calc_type: draft.calc_type,
    remark: draft.remark.trim(),
  })
}
watch(
  () => props.savedVersion,
  () => {
    opened.value = false
  },
)
</script>

<template>
  <PageHeader title="收费项">
    <template #actions>
      <button class="btn btn-primary" :disabled="busy" @click="edit()">
        <AppIcon name="plus" :size="18" />新增收费项
      </button>
    </template>
  </PageHeader>
  <section class="panel meter-items-panel">
    <div class="section-heading">
      <h2>我的收费项目</h2>
      <p class="hint">在房源或房间中选择使用。调整单价不会改变已保存的账单。</p>
    </div>
    <AsyncState
      :loading="loading"
      :error="error"
      :has-content="items.length > 0"
      :empty="!items.length"
      empty-title="暂无收费项"
      empty-description="添加水费、电费或物业费等收费项，为抄表和账单做好准备。"
      @retry="emit('retry')"
    >
      <div class="meter-list">
        <article v-for="item in items" :key="item.id" class="meter-row">
          <span
            class="symbol"
            :class="
              item.calc_type === 'FIXED'
                ? 'tone-purple'
                : item.calc_type === 'DIFFERENCE'
                  ? 'tone-blue'
                  : 'tone-green'
            "
          >
            <AppIcon
              :name="
                item.calc_type === 'FIXED'
                  ? 'calendar'
                  : item.calc_type === 'DIFFERENCE'
                    ? 'meter'
                    : 'receipt'
              "
            />
          </span>
          <div class="meter-info">
            <h3>
              {{ item.code }}
              <span v-if="item.is_system" class="badge">系统项</span>
            </h3>
            <p class="muted">
              {{ calcTypeLabels[item.calc_type] }}
              <span v-if="item.calc_type === 'FIXED'"> · 每月自动计入账单</span>
              <span v-if="item.remark"> · {{ item.remark }}</span>
            </p>
          </div>
          <p class="meter-price">
            <strong>¥{{ priceFormatter.format(item.unit_price / 100) }}</strong
            ><span class="muted"> / {{ item.calc_type === 'FIXED' ? '月' : item.unit }}</span>
          </p>
          <div class="actions compact">
            <button
              class="icon-button"
              :aria-label="'编辑' + item.code"
              :disabled="busy"
              @click="edit(item)"
            >
              <AppIcon name="edit" :size="18" />
            </button>
            <button
              v-if="!item.is_system"
              class="icon-button btn-danger"
              :aria-label="'删除' + item.code"
              :disabled="busy"
              @click="emit('remove', item)"
            >
              <AppIcon name="trash" :size="18" />
            </button>
          </div>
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
  </section>
  <AppDialog
    v-model="opened"
    class="meter-item-dialog"
    :title="editingId ? '编辑收费项' : '新增收费项'"
    width="540px"
    :close-on-click-modal="false"
    :show-close="!busy"
    :close-on-press-escape="!busy"
  >
    <form class="meter-form" @submit.prevent="save">
      <label class="field">
        <span>名称 / 编码</span>
        <input
          v-model="draft.code"
          maxlength="255"
          required
          placeholder="例如：水费、物业费"
          :disabled="busy"
        />
      </label>
      <label class="field">
        <span>计费方式</span>
        <el-select v-model="draft.calc_type" :disabled="busy" aria-label="计费方式">
          <el-option value="DIFFERENCE" label="差值计费" />
          <el-option value="DIRECT" label="直接计费" />
          <el-option value="FIXED" label="固定计费" />
        </el-select>
        <small class="muted">{{
          isFixed
            ? '房间选用后，每月生成账单时自动加入此金额，无需抄表。'
            : draft.calc_type === 'DIFFERENCE'
              ? '本次读数减去上次读数，计算实际用量。'
              : '以本次录入的数值作为用量。'
        }}</small>
      </label>
      <div :class="{ 'form-grid': !isFixed }">
        <label v-if="!isFixed" class="field">
          <span>计量单位</span>
          <input
            v-model="draft.unit"
            maxlength="255"
            required
            placeholder="例如：吨、度"
            :disabled="busy"
          />
        </label>
        <label class="field">
          <span>{{ isFixed ? '固定金额（元/月）' : '单价（元）' }}</span>
          <input
            v-model.number="draft.unit_price"
            inputmode="decimal"
            type="number"
            min="0"
            :step="isFixed ? '0.01' : 'any'"
            required
            :disabled="busy"
          />
        </label>
      </div>
      <label class="field">
        <span>备注（选填）</span>
        <textarea v-model="draft.remark" maxlength="255" rows="2" :disabled="busy" />
      </label>
      <p v-if="unitPrice === undefined" class="form-error" role="alert">
        {{
          isFixed ? '请输入有效的非负固定金额，最多保留两位小数。' : '请输入有效的非负单价。'
        }}
      </p>
      <p v-if="actionError" class="form-error" role="alert">
        {{ actionError }}
      </p>
      <div class="dialog-actions">
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="busy"
          @click="opened = false"
        >
          取消
        </button>
        <button type="submit" class="btn btn-primary" :disabled="!canSave">
          {{ busy ? '正在保存…' : '保存收费项' }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>

<style scoped>
.meter-row {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding: 1.1rem 0;
  border-top: 1px solid var(--border, #e8e9ed);
}
.meter-info {
  flex: 1;
  min-width: 0;
}
.meter-info h3 {
  margin: 0;
  font-size: 0.95rem;
  overflow-wrap: anywhere;
}
.meter-info p {
  margin: 0.35rem 0 0;
  font-size: 0.82rem;
  overflow-wrap: anywhere;
}
.meter-price {
  flex: 0 1 auto;
  font-size: 0.9rem;
  overflow-wrap: anywhere;
  text-align: right;
}
.meter-price strong {
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}
.meter-form {
  padding-right: 0.5rem;
  display: grid;
  gap: 1.2rem;
}
.dialog-actions,
.pagination {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.75rem;
  flex-wrap: wrap;
}
.pagination {
  margin-top: 1.25rem;
}
.form-error {
  color: var(--danger);
  font-size: 0.875rem;
}
@media (max-width: 640px) {
  .meter-items-panel {
    padding: 1rem;
  }
  .meter-row {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 0.65rem;
  }
  .meter-info {
    grid-column: 2 / -1;
  }
  .meter-price {
    grid-column: 1 / 3;
    text-align: left;
  }
  .meter-row .actions {
    flex-wrap: nowrap;
  }
}
</style>
